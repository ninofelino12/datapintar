package main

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
}

type ChatResponse struct {
	Reply string `json:"reply"`
}

type SchemasResponse struct {
	Schemas []string `json:"schemas"`
}

func HandleChat(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: "GEMINI_API_KEY not configured",
		})
		return
	}

	client, err := genai.NewClient(r.Context(), &genai.ClientConfig{APIKey: apiKey})
	if err != nil {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: fmt.Sprintf("Gemini initialization error: %v", err),
		})
		return
	}
	defer client.Close()

	model := client.Model("gemini-2.0-flash")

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
