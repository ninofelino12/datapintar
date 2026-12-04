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
	"time"

	_ "github.com/lib/pq"
)

func main() {
	http.HandleFunc("/api/", Handler)
	if err := http.ListenAndServe(":8080", nil); err != nil {
		panic(err)
	}
}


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
	Schemas  []string `json:"schemas,omitempty"`
	Error    string   `json:"error,omitempty"`
	Message  string   `json:"message,omitempty"`
	Detail   string   `json:"detail,omitempty"`
}

type ModelsResponse struct {
	Models  []string `json:"models,omitempty"`
	Error   string   `json:"error,omitempty"`
	Message string   `json:"message,omitempty"`
	Detail  string   `json:"detail,omitempty"`
}

type TableInfo struct {
	Name    string            `json:"name"`
	Columns []string          `json:"columns"`
	Rows    []map[string]any  `json:"rows"`
}

type TablesResponse struct {
	Tables []TableInfo `json:"tables,omitempty"`
	Error  string      `json:"error,omitempty"`
	Detail string      `json:"detail,omitempty"`
}

type ChatRowRequest struct {
	Role    string            `json:"role"`
	Content string            `json:"content"`
}

type ChatRowsResponse struct {
	Rows   []ChatRow           `json:"rows,omitempty"`
	Error  string              `json:"error,omitempty"`
	Detail string              `json:"detail,omitempty"`
}

type ChatRow struct {
	ID        int               `json:"id"`
	Role      string            `json:"role"`
	Content   string            `json:"content"`
	CreatedAt time.Time         `json:"created_at"`
}

type apiDoc struct {
	Method  string `json:"method"`
	Address string `json:"address"`
	Query   string `json:"query,omitempty"`
	Desc    string `json:"desc"`
	Body    string `json:"body,omitempty"`
	Example string `json:"example,omitempty"`
}

func quoteIdentifier(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return "", false
		}
	}
	return fmt.Sprintf("\"%s\"", s), true
}

func apiKeyForRequest(r *http.Request) string {
	if key := r.Header.Get("X-Gemini-Key"); key != "" {
		return key
	}
	if key := r.URL.Query().Get("apiKey"); key != "" {
		return key
	}
	if key := os.Getenv("GEMINI_API_KEY"); key != "" {
		return key
	}
	return os.Getenv("GEMINI")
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

func handlerHelp(w http.ResponseWriter, r *http.Request) {
	help := []apiDoc{
		{
			Method:  "GET",
			Address: "/api/help",
			Desc:    "Daftar API ini (bisa dicopy alamat dan contoh request)",
			Example: "fetch('/api/help')",
		},
		{
			Method:  "GET",
			Address: "/api/schemas",
			Desc:    "Daftar schema di database Neon",
			Example: "fetch('/api/schemas')",
		},
		{
			Method:  "GET",
			Address: "/api/tables",
			Query:   "?schema=public",
			Desc:    "Daftar tabel dan kolom di schema, hingga 10 baris per tabel",
			Example: "fetch('/api/tables?schema=public')",
		},
		{
			Method:  "GET",
			Address: "/api/tables",
			Query:   "?schema=public&table=nama_tabel",
			Desc:    "Contoh baca tabel tertentu (opsional, bisa juga pakai ?schema dan filter sendiri)",
			Example: "fetch('/api/tables?schema=public&table=nama_tabel')",
		},
		{
			Method:  "POST",
			Address: "/api/chat/rows",
			Desc:    "Simpan baris chat ke public.chat",
			Body:    `{"role":"user","content":"Halo"}`,
			Example: "fetch('/api/chat/rows', { method: 'POST', headers: {...}, body: JSON.stringify({role:'user',content:'Halo'}) })",
		},
		{
			Method:  "GET",
			Address: "/api/chat/rows",
			Query:   "?schema=public",
			Desc:    "Baca baris chat dari public.chat",
			Example: "fetch('/api/chat/rows?schema=public')",
		},
		{
			Method:  "DELETE",
			Address: "/api/chat/rows",
			Desc:    "Hapus baris chat paling baru dari public.chat",
			Example: "fetch('/api/chat/rows', { method: 'DELETE' })",
		},
		{
			Method:  "GET",
			Address: "/api/models",
			Desc:    "Daftar model Gemini yang bisa dipakai",
			Example: "fetch('/api/models')",
		},
		{
			Method:  "POST",
			Address: "/api/chat",
			Desc:    "Chat dengan Gemini. Kirim messages, schema, dan model",
			Body:    `{"messages":[{"role":"user","content":"Halo"}],"schema":"public","model":"gemini-3.6-flash"}`,
			Example: "fetch('/api/chat', { method: 'POST', headers: {...}, body: JSON.stringify({...}) })",
		},
	}

	json.NewEncoder(w).Encode(help)
}

func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, X-Gemini-Key, Authorization")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	path := r.URL.Path
	if !strings.HasPrefix(path, "/api/") {
		http.NotFound(w, r)
		return
	}

	switch {
	case path == "/api/help":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		handlerHelp(w, r)
	case path == "/api/schemas":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		schemasHandler(w, r)
	case path == "/api/chat":
		if r.Method != http.MethodPost {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		chatHandler(w, r)
	case path == "/api/chat/rows":
		if r.Method != http.MethodPost && r.Method != http.MethodGet && r.Method != http.MethodDelete {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		chatRowsHandler(w, r)
	case path == "/api/models":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		modelsHandler(w, r)
	case path == "/api/tables":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		tablesHandler(w, r)
	default:
		http.NotFound(w, r)
	}
}

func chatHandler(w http.ResponseWriter, r *http.Request) {
	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	apiKey := apiKeyForRequest(r)
	if apiKey == "" {
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: "Gemini API key not configured (Gemini atau GEMINI_API_KEY di Vercel Environment Variables)",
		})
		return
	}

	modelName := req.Model
	if modelName == "" {
		modelName = "gemini-3.6-flash"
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

func schemasHandler(w http.ResponseWriter, r *http.Request) {
	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		json.NewEncoder(w).Encode(SchemasResponse{
			Error:    "NEON_DATABASE_URL not configured",
			Message:  "Tidak ada konfigurasi Database Neon",
			Detail:   "Set NEON_DATABASE_URL di Vercel Environment Variables",
		})
		return
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		json.NewEncoder(w).Encode(SchemasResponse{
			Error:  "Failed to connect to database",
			Detail: fmt.Sprintf("koneksi gagal: %v", err),
		})
		return
	}
	defer db.Close()

	rows, err := db.Query("SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('information_schema', 'pg_catalog', 'pg_toast', 'pg_temp_1', 'pg_toast_temp_1') ORDER BY schema_name")
	if err != nil {
		json.NewEncoder(w).Encode(SchemasResponse{
			Error:  "Failed to query schemas",
			Detail: fmt.Sprintf("query gagal: %v", err),
		})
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

	if len(schemas) == 0 {
		json.NewEncoder(w).Encode(SchemasResponse{
			Message: "Tidak ditemukan schema",
			Detail:  "Database terhubung, tapi tidak ada schema selain yang dipakai sistem",
		})
		return
	}

	json.NewEncoder(w).Encode(SchemasResponse{
		Schemas: schemas,
	})
}

func modelsHandler(w http.ResponseWriter, r *http.Request) {
	apiKey := apiKeyForRequest(r)
	if apiKey == "" {
		json.NewEncoder(w).Encode(ModelsResponse{
			Error:  "Gemini API key not configured",
			Detail: "Set GEMINI_API_KEY (atau GEMINI) di Vercel Environment Variables",
		})
		return
	}

	models, err := geminiListModels(apiKey)
	if err != nil {
		json.NewEncoder(w).Encode(ModelsResponse{
			Error:  fmt.Sprintf("Failed to list models: %v", err),
			Detail: "Gemini API key mungkin tidak valid atau tidak ada akses ke model",
		})
		return
	}

	if len(models) == 0 {
		json.NewEncoder(w).Encode(ModelsResponse{
			Message: "Tidak ada model yang tersedia",
			Detail:  "Gemini API menyatakan tidak ada model yang bisa diakses",
		})
		return
	}

	json.NewEncoder(w).Encode(ModelsResponse{
		Models: models,
	})
}

func ensureChatTable(db *sql.DB) error {
	qSchema, ok := quoteIdentifier("public")
	if !ok {
		return fmt.Errorf("nama schema tidak valid")
	}

	_, err := db.Exec(fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s.chat ("+
			"id SERIAL PRIMARY KEY, "+
			"role TEXT NOT NULL, "+
			"content TEXT NOT NULL, "+
			"created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()"+
		")",
		qSchema,
	))
	return err
}

func chatRowsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		json.NewEncoder(w).Encode(ChatRowsResponse{
			Error:  "NEON_DATABASE_URL not configured",
			Detail: "Set NEON_DATABASE_URL di Vercel Environment Variables",
		})
		return
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		json.NewEncoder(w).Encode(ChatRowsResponse{
			Error:  "Failed to connect to database",
			Detail: fmt.Sprintf("koneksi gagal: %v", err),
		})
		return
	}
	defer db.Close()

	if err := ensureChatTable(db); err != nil {
		json.NewEncoder(w).Encode(ChatRowsResponse{
			Error:  "Failed to prepare table",
			Detail: fmt.Sprintf("prepare tabel gagal: %v", err),
		})
		return
	}

	switch r.Method {
	case http.MethodPost:
		var req ChatRowRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "invalid request",
				Detail: "body JSON tidak valid",
			})
			return
		}

		if req.Role == "" || req.Content == "" {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "invalid request",
				Detail: "role dan content wajib diisi",
			})
			return
		}

		qSchema, okSchema := quoteIdentifier("public")
		qTable, okTable := quoteIdentifier("chat")
		if !okSchema || !okTable {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "invalid table name",
				Detail: "nama tabel tidak valid",
			})
			return
		}

		res, err := db.Exec(fmt.Sprintf("INSERT INTO %s.%s (role, content) VALUES ($1, $2) RETURNING id, role, content, created_at", qSchema, qTable), req.Role, req.Content)
		if err != nil {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "Failed to insert row",
				Detail: fmt.Sprintf("insert gagal: %v", err),
			})
			return
		}

		row := ChatRow{}
		var createdAt time.Time
		var lastID int
		res.LastInsertId()
		err = db.QueryRow(fmt.Sprintf("SELECT id, role, content, created_at FROM %s.%s WHERE id = currval(pg_get_serial_sequence('%s.%s','id'))", qSchema, qTable, qSchema, qTable)).Scan(&lastID, &row.Role, &row.Content, &createdAt)
		if err != nil {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "Failed to read inserted row",
				Detail: fmt.Sprintf("baca baris gagal: %v", err),
			})
			return
		}
		row.ID = lastID
		row.CreatedAt = createdAt

		json.NewEncoder(w).Encode(ChatRowsResponse{
			Rows: []ChatRow{row},
		})
		return

	case http.MethodGet:
		schema := r.URL.Query().Get("schema")
		if schema == "" {
			schema = "public"
		}
		qSchema, okSchema := quoteIdentifier(schema)
		if !okSchema {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "invalid schema",
				Detail: "nama schema tidak valid",
			})
			return
		}

		qTable, okTable := quoteIdentifier("chat")
		if !okTable {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "invalid table name",
				Detail: "nama tabel tidak valid",
			})
			return
		}

		orderBy := "ORDER BY created_at DESC"
		query := fmt.Sprintf("SELECT id, role, content, created_at FROM %s.%s %s", qSchema, qTable, orderBy)

		rows, err := db.Query(query)
		if err != nil {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Error:  "Failed to query rows",
				Detail: fmt.Sprintf("query gagal: %v", err),
			})
			return
		}
		defer rows.Close()

		out := []ChatRow{}
		for rows.Next() {
			var row ChatRow
			if err := rows.Scan(&row.ID, &row.Role, &row.Content, &row.CreatedAt); err != nil {
				continue
			}
			out = append(out, row)
		}

		if len(out) == 0 {
			json.NewEncoder(w).Encode(ChatRowsResponse{
				Detail: "Tidak ada baris di tabel chat",
			})
			return
		}

		json.NewEncoder(w).Encode(ChatRowsResponse{
			Rows: out,
		})
		return

			case http.MethodDelete:
			qSchemaDel, okSchemaDel := quoteIdentifier("public")
			qTableDel, okTableDel := quoteIdentifier("chat")
			if !okSchemaDel || !okTableDel {
				json.NewEncoder(w).Encode(ChatRowsResponse{
					Error:  "invalid table name",
					Detail: "nama tabel tidak valid",
				})
				return
			}

			rowsDel, err := db.Query(fmt.Sprintf("SELECT id FROM %s.%s ORDER BY id DESC LIMIT 1", qSchemaDel, qTableDel))
			if err != nil {
				json.NewEncoder(w).Encode(ChatRowsResponse{
					Error:  "Failed to find row to delete",
					Detail: fmt.Sprintf("query gagal: %v", err),
				})
				return
			}
			defer rowsDel.Close()

			var lastID int
			if rowsDel.Next() {
				if err := rowsDel.Scan(&lastID); err != nil {
					json.NewEncoder(w).Encode(ChatRowsResponse{
						Error:  "Failed to read row id",
						Detail: fmt.Sprintf("baca id gagal: %v", err),
					})
					return
				}
			}

			if lastID == 0 {
				json.NewEncoder(w).Encode(ChatRowsResponse{
					Detail: "Tidak ada baris untuk dihapus",
				})
				return
			}

			resDel, err := db.Exec(fmt.Sprintf("DELETE FROM %s.%s WHERE id = $1", qSchemaDel, qTableDel), lastID)
			if err != nil {
				json.NewEncoder(w).Encode(ChatRowsResponse{
					Error:  "Failed to delete row",
					Detail: fmt.Sprintf("hapus gagal: %v", err),
				})
				return
			}
			n, _ := resDel.RowsAffected()
			if n == 0 {
				json.NewEncoder(w).Encode(ChatRowsResponse{
					Detail: "Tidak ada baris yang dihapus",
				})
				return
			}

			json.NewEncoder(w).Encode(ChatRowsResponse{
				Detail: fmt.Sprintf("Baris dengan id %d dihapus", lastID),
			})
			return

	default:
		http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
		return
	}
}

func tablesHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		json.NewEncoder(w).Encode(TablesResponse{
			Error:    "NEON_DATABASE_URL not configured",
			Detail:   "Set NEON_DATABASE_URL di Vercel Environment Variables",
		})
		return
	}

	schema := r.URL.Query().Get("schema")
	if schema == "" {
		schema = "public"
	}

			db, err := sql.Open("postgres", dbURL)
		if err != nil {
			json.NewEncoder(w).Encode(TablesResponse{
				Error:  "Failed to connect to database",
				Detail: fmt.Sprintf("koneksi gagal: %v", err),
			})
			return
		}
		defer db.Close()

		// Get list of tables in schema
		tableRows, err := db.Query("SELECT table_name FROM information_schema.tables WHERE table_schema = $1 AND table_type = 'BASE TABLE' ORDER BY table_name", schema)
				if err != nil {
			json.NewEncoder(w).Encode(TablesResponse{
				Error:  "Failed to query tables",
				Detail: fmt.Sprintf("query gagal: %v", err),
			})
			return
		}

	defer tableRows.Close()

	var tables []TableInfo
	for tableRows.Next() {
		var tableName string
		if err := tableRows.Scan(&tableName); err != nil {
			continue
		}

		// Get columns
		cols, err := db.Query("SELECT column_name FROM information_schema.columns WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position", schema, tableName)
		if err != nil {
			continue
		}
		defer cols.Close()

		var columns []string
		for cols.Next() {
			var colName string
			if err := cols.Scan(&colName); err != nil {
				continue
			}
			columns = append(columns, colName)
		}

		// Get 10 rows
		qSchema, okSchema := quoteIdentifier(schema)
		qTable, okTable := quoteIdentifier(tableName)
		if !okSchema || !okTable {
			continue
		}
		rows, err := db.Query(fmt.Sprintf("SELECT * FROM %s.%s LIMIT 10", qSchema, qTable))
		if err != nil {
			continue
		}
		defer rows.Close()

		var tableRows []map[string]any
		colsNames, err := rows.Columns()
		if err != nil {
			continue
		}

		values := make([]interface{}, len(colsNames))
		ptrs := make([]interface{}, len(colsNames))
		for i := range values {
			ptrs[i] = &values[i]
		}

		for rows.Next() {
			if err := rows.Scan(ptrs...); err != nil {
				continue
			}
			row := make(map[string]any)
			for i, col := range colsNames {
				var v interface{}
				if values[i] != nil {
					v = values[i]
				}
				row[col] = v
			}
			tableRows = append(tableRows, row)
		}

		tables = append(tables, TableInfo{
			Name:    tableName,
			Columns: columns,
			Rows:    tableRows,
		})
	}

	json.NewEncoder(w).Encode(TablesResponse{
		Tables: tables,
	})
}
