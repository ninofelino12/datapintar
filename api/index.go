package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"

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
