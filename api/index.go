// datapintar api handler
package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	_ "github.com/lib/pq"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRequest struct {
	Messages []Message `json:"messages"`
	Schema   string    `json:"schema"`
	Model   string    `json:"model"`
}

type ChatResponse struct {
	Reply string `json:"reply"`
}

type SchemasResponse struct {
	Schemas []string `json:"schemas"`
}

type ModelsResponse struct {
	Models []string `json:"models"`
	Error  string    `json:"error,omitempty"`
}

func apiKeyForRequest(r *http.Request) string {
	if key := r.Header.Get("X-Gemini-Key"); key != "" {
		return key
	}
	if key := r.URL.Query().Get("apiKey"); key != "" {
		return key
	}
	return os.Getenv("GEMINI_API_KEY")
}

func geminiBaseURL() string {
	return "https://generativelanguage.googleapis.com/v1beta"
}

func geminiAuthURL(base string, apiKey string) string {
	u, _ := url.Parse(base)
	if apiKey != "" {
		q := u.Query()
		q.Set("key", apiKey)
		u.RawQuery = q.Encode()
	}
	return u.String()
}

func geminiGenerateContent(apiKey, model, prompt string) (string, error) {
	endpoint := fmt.Sprintf("%s/models/%s:generateContent", geminiBaseURL(), model)
	reqURL := geminiAuthURL(endpoint, apiKey)

	body := map[string]any{
		"contents": []map[string]any{
			{
				"parts": []map[string]any{
					{"text": prompt},
				},
			},
		},
	}
	jsonBody, err := json.Marshal(body)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequest("POST", reqURL, strings.NewReader(string(jsonBody)))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("Gemini HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}

	var text strings.Builder
	for _, cand := range result.Candidates {
		for _, part := range cand.Content.Parts {
			text.WriteString(part.Text)
		}
	}
	return text.String(), nil
}

func geminiListModels(apiKey string) ([]string, error) {
	endpoint := fmt.Sprintf("%s/models", geminiBaseURL())
	reqURL := geminiAuthURL(endpoint, apiKey)

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("Gemini HTTP %d: %s", resp.StatusCode, string(respBody))
	}

	var result struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, err
	}

	out := make([]string, 0, len(result.Models))
	for _, m := range result.Models {
		out = append(out, m.Name)
	}
	return out, nil
}

func HandleChat(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	apiKey := apiKeyForRequest(r)
	if apiKey == "" {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: "GEMINI_API_KEY not configured",
		})
		return
	}

	modelName := req.Model
	if modelName == "" {
		modelName = "gemini-2.0-flash"
	}

	prompt := ""
	for _, msg := range req.Messages {
		prompt += fmt.Sprintf("%s: %s\n", msg.Role, msg.Content)
	}

	text, err := geminiGenerateContent(apiKey, modelName, prompt)
	if err != nil {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: fmt.Sprintf("Gemini error: %v", err),
		})
		return
	}

	json.NewEncoder(w).Encode(ChatResponse{
		Reply: text,
	})
}

func HandleSchemas(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		http.Error(w, `{"error":"NEON_DATABASE_URL not configured"}`, http.StatusBadRequest)
		return
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		http.Error(w, `{"error":"Failed to connect to database"}`, http.StatusInternalServerError)
		return
	}
	defer db.Close()

	rows, err := db.Query("SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('information_schema', 'pg_catalog', 'pg_toast', 'pg_temp_1', 'pg_toast_temp_1') ORDER BY schema_name")
	if err != nil {
		http.Error(w, `{"error":"Failed to query schemas"}`, http.StatusInternalServerError)
		return
	}
	defer rows.Close()

	schemas := []string{}
	for rows.Next() {
		var schemaName string
		if err := rows.Scan(&schemaName); err != nil {
			continue
		}
		schemas = append(schemas, schemaName)
	}

	json.NewEncoder(w).Encode(SchemasResponse{
		Schemas: schemas,
	})
}

func HandleModels(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	apiKey := apiKeyForRequest(r)
	if apiKey == "" {
		json.NewEncoder(w).Encode(ModelsResponse{
			Error: "GEMINI_API_KEY not configured",
		})
		return
	}

	models, err := geminiListModels(apiKey)
	if err != nil {
		json.NewEncoder(w).Encode(ModelsResponse{
			Error: fmt.Sprintf("Failed to list models: %v", err),
		})
		return
	}

	json.NewEncoder(w).Encode(ModelsResponse{
		Models: models,
	})
}

func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") {
		http.NotFound(w, r)
		return
	}

	switch {
	case path == "/api/schemas":
		HandleSchemas(w, r)
	case path == "/api/chat":
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		HandleChat(w, r)
	case path == "/api/models":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		HandleModels(w, r)
	default:
		http.NotFound(w, r)
	}
}
