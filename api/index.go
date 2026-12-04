package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"os"

	_ "github.com/lib/pq"
	"github.com/google/generative-ai-go/genai"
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

func apiKeyFromRequest(r *http.Request) string {
	if key := r.Header.Get("X-Gemini-Key"); key != "" {
		return key
	}
	if key := r.URL.Query().Get("apiKey"); key != "" {
		return key
	}
	return ""
}

func geminiClientForRequest(r *http.Request) (*genai.Client, error) {
	if key := apiKeyFromRequest(r); key != "" {
		return genai.NewClient(r.Context(), &genai.ClientConfig{APIKey: key})
	}
	return genai.NewClient(r.Context(), &genai.ClientConfig{APIKey: os.Getenv("GEMINI_API_KEY")})
}

func HandleChat(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	client, err := geminiClientForRequest(r)
	if err != nil {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: fmt.Sprintf("Gemini initialization error: %v", err),
		})
		return
	}
	defer client.Close()

	modelName := req.Model
	if modelName == "" {
		modelName = "gemini-2.0-flash"
	}
	model := client.Model(modelName)

	prompt := ""
	for _, msg := range req.Messages {
		prompt += fmt.Sprintf("%s: %s\n", msg.Role, msg.Content)
	}

	resp, err := model.GenerateContent(r.Context(), genai.Text(prompt))
	if err != nil {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: fmt.Sprintf("Gemini error: %v", err),
		})
		return
	}

	var text string
	for _, cand := range resp.Candidates {
		if len(cand.Content.Parts) > 0 {
			text += cand.Content.Parts[0].Text
		}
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

	client, err := geminiClientForRequest(r)
	if err != nil {
		json.NewEncoder(w).Encode(ModelsResponse{
			Error: fmt.Sprintf("Gemini initialization error: %v", err),
		})
		return
	}
	defer client.Close()

	list, err := client.Models.List(r.Context())
	if err != nil {
		json.NewEncoder(w).Encode(ModelsResponse{
			Error: fmt.Sprintf("Failed to list models: %v", err),
		})
		return
	}

	models := []string{}
	for {
		m, err := list.Next()
		if err != nil || m == nil {
			break
		}
		models = append(models, m.Name)
	}

	json.NewEncoder(w).Encode(ModelsResponse{
		Models: models,
	})
}
