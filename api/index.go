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

// ---------- request/response structs ----------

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
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ChatRowsResponse struct {
	Rows   []ChatRow `json:"rows,omitempty"`
	Error  string    `json:"error,omitempty"`
	Detail string    `json:"detail,omitempty"`
}

type ChatRow struct {
	ID        int       `json:"id"`
	Role      string    `json:"role"`
	Content   string    `json:"content"`
	CreatedAt time.Time `json:"created_at"`
}

// ---------- command reply structs ----------

type CommandReply struct {
	Kind    string           `json:"kind"`
	Title   string           `json:"title,omitempty"`
	Text    string           `json:"text,omitempty"`
	Columns []CommandColumn  `json:"columns,omitempty"`
	Rows    []CommandRow     `json:"rows,omitempty"`
	Error   string           `json:"error,omitempty"`
	Detail  string           `json:"detail,omitempty"`
}

type CommandColumn struct {
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type CommandRow struct {
	Cells []CommandCell `json:"cells"`
}

type CommandCell struct {
	Value interface{} `json:"value"`
	Raw   string      `json:"raw,omitempty"`
}

// ---------- api doc ----------

type apiDoc struct {
	Method  string `json:"method"`
	Address string `json:"address"`
	Query   string `json:"query,omitempty"`
	Desc    string `json:"desc"`
	Body    string `json:"body,omitempty"`
	Example string `json:"example,omitempty"`
}

// ---------- helpers ----------

func quoteIdentifier(s string) (string, bool) {
	if s == "" {
		return "", false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_') {
			return "", false
		}
	}
	return fmt.Sprintf("%q", s), true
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

func truncatePlain(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// ---------- ai_logger helpers ----------

func ensureAiLoggerSchema(db *sql.DB, schema string) error {
	qSchema, ok := quoteIdentifier(schema)
	if !ok {
		return fmt.Errorf("nama schema tidak valid")
	}

	_, err := db.Exec(fmt.Sprintf(
		"CREATE SCHEMA IF NOT EXISTS %s",
		qSchema,
	))
	return err
}

func ensureAiLoggerTable(db *sql.DB, schema string) error {
	qSchema, ok := quoteIdentifier(schema)
	if !ok {
		return fmt.Errorf("nama schema tidak valid")
	}

	_, err := db.Exec(fmt.Sprintf(
		"CREATE TABLE IF NOT EXISTS %s.requests ("+
			"id SERIAL PRIMARY KEY, "+
			"occurred_at TIMESTAMPTZ NOT NULL DEFAULT NOW(), "+
			"schema_used TEXT NOT NULL, "+
			"model TEXT NOT NULL, "+
			"is_help BOOLEAN NOT NULL DEFAULT FALSE, "+
			"prompt_preview TEXT, "+
			"response_preview TEXT, "+
			"error_message TEXT"+
		")",
		qSchema,
	))
	return err
}

func initAiLogger(w http.ResponseWriter, r *http.Request) {
	schema := r.URL.Query().Get("schema")
	if schema == "" {
		schema = "ai_logger"
	}

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     false,
			"schema": schema,
			"error":  "NEON_DATABASE_URL not configured",
			"detail": "Set NEON_DATABASE_URL di Vercel Environment Variables",
		})
		return
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     false,
			"schema": schema,
			"error":  "Failed to connect to database",
			"detail": fmt.Sprintf("koneksi gagal: %v", err),
		})
		return
	}
	defer db.Close()

	if err := ensureAiLoggerSchema(db, schema); err != nil {
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     false,
			"schema": schema,
			"error":  "Failed to create schema",
			"detail": fmt.Sprintf("buat schema gagal: %v", err),
		})
		return
	}

	if err := ensureAiLoggerTable(db, schema); err != nil {
		json.NewEncoder(w).Encode(map[string]any{
			"ok":     false,
			"schema": schema,
			"error":  "Failed to create table",
			"detail": fmt.Sprintf("buat tabel gagal: %v", err),
		})
		return
	}

	json.NewEncoder(w).Encode(map[string]any{
		"ok":     true,
		"schema": schema,
		"message": fmt.Sprintf("ai_logger.%s.requests siap digunakan", schema),
	})
}

func logAiRequest(db *sql.DB, schema, model string, isHelp bool, promptPreview string, responsePreview string, errMsg string) {
	qSchema, ok := quoteIdentifier(schema)
	if !ok {
		return
	}

	now := time.Now()
	if err := db.QueryRow(
		fmt.Sprintf(
			"INSERT INTO %s.requests (schema_used, model, is_help, prompt_preview, response_preview, error_message, occurred_at) VALUES ($1, $2, $3, $4, $5, $6, $7)",
			qSchema,
		),
		schema, model, isHelp,
		truncatePlain(promptPreview, 400),
		truncatePlain(responsePreview, 400),
		truncatePlain(errMsg, 400),
		now,
	).Scan(&struct{}{}); err != nil {
		fmt.Fprintf(os.Stderr, "ai_logger insert failed: %v\n", err)
	}
}

// ---------- command data helpers ----------

func commandSchemaList(db *sql.DB) ([]string, error) {
	rows, err := db.Query(
		"SELECT schema_name FROM information_schema.schemata WHERE schema_name NOT IN ('information_schema', 'pg_catalog', 'pg_toast', 'pg_temp_1', 'pg_toast_temp_1') ORDER BY schema_name",
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var schemaName string
		if err := rows.Scan(&schemaName); err != nil {
			continue
		}
		out = append(out, schemaName)
	}
	return out, nil
}

func commandTablesList(db *sql.DB, schema string) ([]string, error) {
	rows, err := db.Query(
		"SELECT table_name FROM information_schema.tables "+
			"WHERE table_schema = $1 AND table_type = 'BASE TABLE' ORDER BY table_name",
		schema,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			continue
		}
		out = append(out, tableName)
	}
	return out, nil
}

func commandTableColumns(db *sql.DB, schema, table string) ([]string, error) {
	rows, err := db.Query(
		"SELECT column_name FROM information_schema.columns "+
			"WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position",
		schema, table,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []string{}
	for rows.Next() {
		var colName string
		if err := rows.Scan(&colName); err != nil {
			continue
		}
		out = append(out, colName)
	}
	return out, nil
}

func commandTableTypes(db *sql.DB, schema, table string) (map[string]string, error) {
	rows, err := db.Query(
		"SELECT column_name, data_type FROM information_schema.columns "+
			"WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position",
		schema, table,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := map[string]string{}
	for rows.Next() {
		var colName, dataType string
		if err := rows.Scan(&colName, &dataType); err != nil {
			continue
		}
		out[colName] = dataType
	}
	return out, nil
}

func commandTableRows(db *sql.DB, schema, table string, limit int) ([]CommandColumn, []CommandRow, error) {
	qSchema, okSchema := quoteIdentifier(schema)
	qTable, okTable := quoteIdentifier(table)
	if !okSchema || !okTable {
		return nil, nil, fmt.Errorf("nama tabel tidak valid")
	}

	rows, err := db.Query(fmt.Sprintf("SELECT * FROM %s.%s LIMIT $1", qSchema, qTable), limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()

	cols, err := rows.Columns()
	if err != nil {
		return nil, nil, err
	}

	columns := make([]CommandColumn, len(cols))
	typeNames := make([]string, len(cols))
	for i, col := range cols {
		columns[i] = CommandColumn{Name: col}
	}

	// fetch type names once
	if types, err := commandTableTypes(db, schema, table); err == nil {
		for i, col := range cols {
			if t, ok := types[col]; ok {
				typeNames[i] = t
			}
		}
		for i := range columns {
			columns[i].Type = typeNames[i]
		}
	}

	rowsList := []CommandRow{}
	values := make([]interface{}, len(cols))
	ptrs := make([]interface{}, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}

	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			continue
		}
		cells := make([]CommandCell, len(cols))
		for i, col := range cols {
			var v interface{}
			if values[i] != nil {
				v = values[i]
			}
			cells[i] = CommandCell{
				Value: v,
				Raw:   fmt.Sprintf("%v", v),
			}
		}
		rowsList = append(rowsList, CommandRow{Cells: cells})
	}

	return columns, rowsList, nil
}

// ---------- handler helpers ----------

func renderCommandReply(w http.ResponseWriter, reply CommandReply) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(reply)
}

// ---------- handlerHelp ----------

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
		{
			Method:  "GET",
			Address: "/api/init-ai-logger",
			Query:   "?schema=ai_logger",
			Desc:    "Inisialisasi sekali: buat schema dan tabel ai_logger.requests untuk mencatat permintaan AI",
			Example: "fetch('/api/init-ai-logger')",
		},
	}

	json.NewEncoder(w).Encode(help)
}

// ---------- Handler ----------

func Handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS, DELETE")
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
	case path == "/api/tables":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		tablesHandler(w, r)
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
	case path == "/api/init-ai-logger":
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		initAiLogger(w, r)
	case strings.HasPrefix(path, "/api/command"):
		if r.Method != http.MethodGet {
			http.Error(w, `{"error":"method not allowed"}`, http.StatusMethodNotAllowed)
			return
		}
		commandHandler(w, r)
	default:
		http.NotFound(w, r)
	}
}

// ---------- chatHandler ----------

func chatHandler(w http.ResponseWriter, r *http.Request) {
	var req ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, `{"error":"invalid request"}`, http.StatusBadRequest)
		return
	}

	firstUserContent := ""
	for _, msg := range req.Messages {
		if strings.ToLower(msg.Role) == "user" && msg.Content != "" {
			firstUserContent = msg.Content
			break
		}
	}

	if strings.HasPrefix(strings.TrimSpace(firstUserContent), "/") {
		commandReply := handleCommand(firstUserContent, req.Schema)
		renderCommandReply(w, commandReply)
		return
	}

	if strings.Contains(strings.ToLower(firstUserContent), "help") {
		dbURL := os.Getenv("NEON_DATABASE_URL")
		if dbURL != "" {
			if db, err := sql.Open("postgres", dbURL); err == nil {
				defer db.Close()
				if schemas, err := commandSchemaList(db); err == nil && len(schemas) > 0 {
					reply := helpReply(schemas, dbURL)
					logAiRequest(db, req.Schema, req.Model, true, firstUserContent, reply.Text, "")
					renderCommandReply(w, reply)
					return
				}
			}
		}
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
		dbURL := os.Getenv("NEON_DATABASE_URL")
		if dbURL != "" {
			if db, err := sql.Open("postgres", dbURL); err == nil {
				defer db.Close()
				logAiRequest(db, req.Schema, modelName, false, firstUserContent, "", fmt.Sprintf("Gemini error: %v", err))
			}
		}
		json.NewEncoder(w).Encode(ChatResponse{
			Reply: fmt.Sprintf("Gemini error: %v", err),
		})
		return
	}

	// catat log jika ada database
	if dbURL := os.Getenv("NEON_DATABASE_URL"); dbURL != "" {
		if db, err := sql.Open("postgres", dbURL); err == nil {
			defer db.Close()
			logAiRequest(db, req.Schema, modelName, false, firstUserContent, truncatePlain(text, 400), "")
		}
	}

	json.NewEncoder(w).Encode(ChatResponse{
		Reply: text,
	})
}

func helpReply(schemas []string, dbURL string) CommandReply {
	var schemaList strings.Builder
	for i, s := range schemas {
		if i > 0 {
			schemaList.WriteString(", ")
		}
		schemaList.WriteString(s)
	}

	instruction := "Menggunakan Gemini untuk melihat data Neon:\n" +
		"1. Tulis pertanyaan biasa dalam bahasa Indonesia, mis. 'tampilkan 5 penjualan terbaru dari tabel penjualan'.\n" +
		"2. Gemini akan membaca sampel data dan menjawab dalam bahasa Indonesia.\n" +
		"3. Kamu juga bisa pakai perintah berawalan '/' untuk melihat schema, tabel, DDL, atau baris tabel secara langsung (lihat panduan di chat).\n" +
		"4. Pastikan schema database sudah dipilih di dropdown di atas.\n"

	return CommandReply{
		Kind:  "markdown",
		Title: "Panduan Gemini + Neon",
		Text:  instruction,
	}
}

// ---------- commandHandler ----------

func commandHandler(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	raw := q.Get("q")
	if raw == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Perintah kosong",
			Text:  "Gunakan /perintah di kolom chat. Contoh: /bantuan, /schema, /tabel, /ddl, /deskripsi nama_tabel, /baris nama_tabel, /schema <nama_schema>",
		})
		return
	}

	raw = strings.TrimSpace(raw)
	parts := strings.Fields(raw)
	if len(parts) == 0 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Perintah kosong",
			Text:  "Perintah tidak boleh kosong.",
		})
		return
	}

	switch strings.ToLower(parts[0]) {
	case "/bantuan", "/help":
		handleCmdHelp(w, r, parts)
	case "/schemas":
		handleCmdSchemas(w, r)
	case "/schema":
		handleCmdSchema(w, r, parts)
	case "/tabel", "/tables":
		handleCmdTables(w, r, parts)
	case "/ddl", "/describe":
		handleCmdDescribe(w, r, parts, raw)
	case "/baris", "/rows":
		handleCmdRows(w, r, parts, raw)
	case "/count":
		handleCmdCount(w, r, parts)
	default:
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Perintah tidak dikenal",
			Text:  fmt.Sprintf("Perintah '%s' tidak dikenal. Ketik '/bantuan' untuk melihat daftar perintah.", parts[0]),
		})
	}
}

func handleCmdHelp(w http.ResponseWriter, r *http.Request, parts []string) {
	cmdList := `Perintah berawalan '/' yang tersedia:

/bantuan     — lihat panduan singkat ini
/schema      — lihat daftar schema di database
/schema <nama_schema> — lihat tabel di schema tertentu
/tabel       — lihat daftar tabel di schema yang dipilih
/ddl <nama_tabel>     — lihat perintah CREATE TABLE (DDL) untuk tabel tersebut
/deskripsi <nama_tabel> — lihat nama dan tipe kolom tabel
/baris <nama_tabel>   — lihat sampel baris tabel (hingga 20 baris)
/count <nama_tabel>   — hitung jumlah baris tabel

Setelah melihat data, tulis pertanyaan biasa (tanpa '/') untuk bertanya kepada Gemini tentang data tersebut.`

	renderCommandReply(w, CommandReply{
		Kind:  "markdown",
		Title: "Daftar perintah",
		Text:  cmdList,
	})
}

func handleCmdSchemas(w http.ResponseWriter, r *http.Request) {
	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		})
		return
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		})
		return
	}
	defer db.Close()

	schemas, err := commandSchemaList(db)
	if err != nil {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Gagal membaca schema",
			Text:  fmt.Sprintf("Gagal membaca schema: %v", err),
		})
		return
	}

	if len(schemas) == 0 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Tidak ada schema",
			Text:  "Tidak ditemukan schema selain yang dipakai sistem.",
		})
		return
	}

	var b strings.Builder
	for _, s := range schemas {
		b.WriteString(fmt.Sprintf("%s\n", s))
	}
	renderCommandReply(w, CommandReply{
		Kind:  "text",
		Title: "Daftar schema",
		Text:  b.String(),
	})
}

func handleCmdSchema(w http.ResponseWriter, r *http.Request, parts []string) {
	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		})
		return
	}

	schema := "public"
	if len(parts) > 1 {
		schema = parts[1]
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		})
		return
	}
	defer db.Close()

	qSchema, okSchema := quoteIdentifier(schema)
	if !okSchema {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Schema tidak valid",
			Text:  fmt.Sprintf("'%s' bukan nama schema yang valid.", schema),
		})
		return
	}

	if _, err := db.Exec(fmt.Sprintf("SELECT 1 FROM information_schema.schemata WHERE schema_name = $1", schema)); err != nil {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Schema tidak ada",
			Text:  fmt.Sprintf("Schema '%s' tidak ditemukan.", schema),
		})
		return
	}

	tables, err := commandTablesList(db, schema)
	if err != nil {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Gagal membaca tabel",
			Text:  fmt.Sprintf("Gagal membaca tabel di schema '%s': %v", schema, err),
		})
		return
	}

	if len(tables) == 0 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tidak ada tabel di schema '%s'", schema),
			Text:  fmt.Sprintf("Tidak ditemukan tabel di schema '%s'.", schema),
		})
		return
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Schema: %s\n\nTabel:\n", schema))
	for _, t := range tables {
		b.WriteString(fmt.Sprintf("- %s\n", t))
	}
	renderCommandReply(w, CommandReply{
		Kind:  "text",
		Title: fmt.Sprintf("Tabel di schema '%s'", schema),
		Text:  b.String(),
	})
}

func handleCmdTables(w http.ResponseWriter, r *http.Request, parts []string) {
	schema := r.URL.Query().Get("schema")
	if schema == "" {
		schema = "public"
	}

	renderCommandReply(w, commandTablesResult(schema))
}

func commandTablesResult(schema string) CommandReply {
	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		return CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		}
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	tables, err := commandTablesList(db, schema)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal membaca tabel",
			Text:  fmt.Sprintf("Gagal membaca tabel di schema '%s': %v", schema, err),
		}
	}

	if len(tables) == 0 {
		return CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tidak ada tabel di schema '%s'", schema),
			Text:  fmt.Sprintf("Tidak ditemukan tabel di schema '%s'.", schema),
		}
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Schema: %s\n\nTabel:\n", schema))
	for _, t := range tables {
		b.WriteString(fmt.Sprintf("- %s\n", t))
	}
	return CommandReply{
		Kind:  "text",
		Title: fmt.Sprintf("Tabel di schema '%s'", schema),
		Text:  b.String(),
	}
}

func handleCmdDescribe(w http.ResponseWriter, r *http.Request, parts []string, raw string) {
	if len(parts) < 2 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  fmt.Sprintf("Gunakan: /deskripsi <nama_tabel>\nContoh: /deskripsi nama_tabel\nAtau: /ddl <nama_tabel>\nMenggunakan teks setelah perintah sebagai nama tabel.",
		})
		return
	}

	tableName := strings.TrimSpace(strings.Join(parts[1:], " "))
	if tableName == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Mohon tuliskan nama tabel setelah /deskripsi.",
		})
		return
	}

	renderCommandReply(w, commandDescribeResult(tableName))
}

func commandDescribeResult(tableName string) CommandReply {
	schema := "public"
	// allow /deskripsi schema.table
	if idx := strings.Index(tableName, "."); idx > 0 {
		schema = tableName[:idx]
		tableName = tableName[idx+1:]
	}

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		return CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		}
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	qSchema, okSchema := quoteIdentifier(schema)
	qTable, okTable := quoteIdentifier(tableName)
	if !okSchema || !okTable {
		return CommandReply{
			Kind:  "text",
			Title: "Nama tabel tidak valid",
			Text:  fmt.Sprintf("'%s' bukan nama tabel yang valid.", tableName),
		}
	}

	if _, err := db.Exec(fmt.Sprintf("SELECT 1 FROM information_schema.tables WHERE table_schema = $1 AND table_name = $2", schema, tableName)); err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Tabel tidak ditemukan",
			Text:  fmt.Sprintf("Tabel '%s' tidak ditemukan di schema '%s'.", tableName, schema),
		}
	}

	cols, err := commandTableColumns(db, schema, tableName)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal membaca kolom",
			Text:  fmt.Sprintf("Gagal membaca kolom: %v", err),
		}
	}

	if len(cols) == 0 {
		return CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tidak ada kolom di '%s'", tableName),
			Text:  fmt.Sprintf("Tabel '%s' tidak memiliki kolom yang dikenal.", tableName),
		}
	}

	types, _ := commandTableTypes(db, schema, tableName)

	var b strings.Builder
	b.WriteString(fmt.Sprintf("Tabel: %s (schema: %s)\n\nKolom:\n", tableName, schema))
	for _, col := range cols {
		typeName := types[col]
		if typeName == "" {
			typeName = "unknown"
		}
		b.WriteString(fmt.Sprintf("- %s: %s\n", col, typeName))
	}
	return CommandReply{
		Kind:  "text",
		Title: fmt.Sprintf("Deskripsi tabel '%s'", tableName),
		Text:  b.String(),
	}
}

func handleCmdRows(w http.ResponseWriter, r *http.Request, parts []string, raw string) {
	if len(parts) < 2 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  fmt.Sprintf("Gunakan: /baris <nama_tabel>\nContoh: /baris nama_tabel\nMenggunakan teks setelah perintah sebagai nama tabel.",
		})
		return
	}

	tableName := strings.TrimSpace(strings.Join(parts[1:], " "))
	if tableName == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Mohon tuliskan nama tabel setelah /baris.",
		})
		return
	}

	renderCommandReply(w, commandRowsResult(tableName, 20))
}

func commandRowsResult(tableName string, limit int) CommandReply {
	schema := "public"
	if idx := strings.Index(tableName, "."); idx > 0 {
		schema = tableName[:idx]
		tableName = tableName[idx+1:]
	}

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		return CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		}
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	cols, rows, err := commandTableRows(db, schema, tableName, limit)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal membaca baris",
			Text:  fmt.Sprintf("Gagal membaca baris: %v", err),
		}
	}

	if len(cols) == 0 {
		return CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tabel '%s' tidak dikenal", tableName),
			Text:  fmt.Sprintf("Tabel '%s' tidak ditemukan atau tidak memiliki kolom.", tableName),
		}
	}

	if len(rows) == 0 {
		return CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tidak ada baris di '%s'", tableName),
			Text:  fmt.Sprintf("Tabel '%s' kosong.", tableName),
		}
	}

	return CommandReply{
		Kind:    "table",
		Title:   fmt.Sprintf("Sampel baris dari tabel '%s' (%s)", tableName, schema),
		Columns: cols,
		Rows:    rows,
	}
}

func handleCmdCount(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 2 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Gunakan: /count <nama_tabel>\nContoh: /count nama_tabel",
		})
		return
	}

	tableName := strings.TrimSpace(strings.Join(parts[1:], " "))
	if tableName == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Mohon tuliskan nama tabel setelah /count.",
		})
		return
	}

	renderCommandReply(w, commandCountResult(tableName))
}

func commandCountResult(tableName string) CommandReply {
	schema := "public"
	if idx := strings.Index(tableName, "."); idx > 0 {
		schema = tableName[:idx]
		tableName = tableName[idx+1:]
	}

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		return CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		}
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	qSchema, okSchema := quoteIdentifier(schema)
	qTable, okTable := quoteIdentifier(tableName)
	if !okSchema || !okTable {
		return CommandReply{
			Kind:  "text",
			Title: "Nama tabel tidak valid",
			Text:  fmt.Sprintf("'%s' bukan nama tabel yang valid.", tableName),
		}
	}

	var count int64
	if err := db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s.%s", qSchema, qTable)).Scan(&count); err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal menghitung",
			Text:  fmt.Sprintf("Gagal menghitung baris: %v", err),
		}
	}

	return CommandReply{
		Kind:  "text",
		Title: fmt.Sprintf("Jumlah baris tabel '%s'", tableName),
		Text:  fmt.Sprintf("Tabel '%s' memiliki %d baris.", tableName, count),
	}
}
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	cols, rows, err := commandTableRows(db, schema, tableName, limit)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal membaca baris",
			Text:  fmt.Sprintf("Gagal membaca baris: %v", err),
		}
	}

	if len(cols) == 0 {
		return CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tabel '%s' tidak dikenal", tableName),
			Text:  fmt.Sprintf("Tabel '%s' tidak ditemukan atau tidak memiliki kolom.", tableName),
		}
	}

	if len(rows) == 0 {
		return CommandReply{
			Kind:  "text",
			Title: fmt.Sprintf("Tidak ada baris di '%s'", tableName),
			Text:  fmt.Sprintf("Tabel '%s' kosong.", tableName),
		}
	}

	return CommandReply{
		Kind:    "table",
		Title:   fmt.Sprintf("Sampel baris dari tabel '%s' (%s)", tableName, schema),
		Columns: cols,
		Rows:    rows,
	}
}

func handleCmdCount(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 2 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Gunakan: /count <nama_tabel>\nContoh: /count nama_tabel",
		})
		return
	}

	tableName := strings.TrimSpace(strings.Join(parts[1:], " "))
	if tableName == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Mohon tuliskan nama tabel setelah /count.",
		})
		return
	}

	renderCommandReply(w, commandCountResult(tableName))
}

func commandCountResult(tableName string) CommandReply {
	schema := "public"
	if idx := strings.Index(tableName, "."); idx > 0 {
		schema = tableName[:idx]
		tableName = tableName[idx+1:]
	}

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		return CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		}
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	qSchema, okSchema := quoteIdentifier(schema)
	qTable, okTable := quoteIdentifier(tableName)
	if !okSchema || !okTable {
		return CommandReply{
			Kind:  "text",
			Title: "Nama tabel tidak valid",
			Text:  fmt.Sprintf("'%s' bukan nama tabel yang valid.", tableName),
		}
	}

	var count int64
	if err := db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s.%s", qSchema, qTable)).Scan(&count); err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal menghitung",
			Text:  fmt.Sprintf("Gagal menghitung baris: %v", err),
		}
	}

	return CommandReply{
		Kind:  "text",
		Title: fmt.Sprintf("Jumlah baris tabel '%s'", tableName),
		Text:  fmt.Sprintf("Tabel '%s' memiliki %d baris.", tableName, count),
	}
}

// ---------- chatRowsHandler ----------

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

		res, err := db.Exec(fmt.Sprintf(
			"INSERT INTO %s.%s (role, content) VALUES ($1, $2) RETURNING id, role, content, created_at",
			qSchema, qTable,
		), req.Role, req.Content)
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
		err = db.QueryRow(fmt.Sprintf(
			"SELECT id, role, content, created_at FROM %s.%s WHERE id = currval(pg_get_serial_sequence('%s.%s','id'))",
			qSchema, qTable, qSchema, qTable,
		)).Scan(&lastID, &row.Role, &row.Content, &createdAt)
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

// ---------- tablesHandler ----------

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

	tableRows, err := db.Query(
		"SELECT table_name FROM information_schema.tables "+
			"WHERE table_schema = $1 AND table_type = 'BASE TABLE' ORDER BY table_name",
		schema,
	)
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

		cols, err := db.Query(
			"SELECT column_name FROM information_schema.columns "+
				"WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position",
			schema, tableName,
		)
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

		var tableRows2 []map[string]any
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
			tableRows2 = append(tableRows2, row)
		}

		tables = append(tables, TableInfo{
			Name:    tableName,
			Columns: columns,
			Rows:    tableRows2,
		})
	}

	json.NewEncoder(w).Encode(TablesResponse{
		Tables: tables,
	})
}
		}
	}

	return CommandReply{
		Kind:    "table",
		Title:   fmt.Sprintf("Sampel baris dari tabel '%s' (%s)", tableName, schema),
		Columns: cols,
		Rows:    rows,
	}
}

func handleCmdCount(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 2 {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Gunakan: /count <nama_tabel>\nContoh: /count nama_tabel",
		})
		return
	}

	tableName := strings.TrimSpace(strings.Join(parts[1:], " "))
	if tableName == "" {
		renderCommandReply(w, CommandReply{
			Kind:  "text",
			Title: "Nama tabel wajib diisi",
			Text:  "Mohon tuliskan nama tabel setelah /count.",
		})
		return
	}

	renderCommandReply(w, commandCountResult(tableName))
}

func commandCountResult(tableName string) CommandReply {
	schema := "public"
	if idx := strings.Index(tableName, "."); idx > 0 {
		schema = tableName[:idx]
		tableName = tableName[idx+1:]
	}

	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		return CommandReply{
			Kind:  "text",
			Title: "Database tidak tersedia",
			Text:  "NEON_DATABASE_URL belum dikonfigurasi.",
			Error: "NEON_DATABASE_URL not configured",
		}
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal koneksi",
			Text:  fmt.Sprintf("Gagal terhubung ke database: %v", err),
		}
	}
	defer db.Close()

	qSchema, okSchema := quoteIdentifier(schema)
	qTable, okTable := quoteIdentifier(tableName)
	if !okSchema || !okTable {
		return CommandReply{
			Kind:  "text",
			Title: "Nama tabel tidak valid",
			Text:  fmt.Sprintf("'%s' bukan nama tabel yang valid.", tableName),
		}
	}

	var count int64
	if err := db.QueryRow(fmt.Sprintf("SELECT COUNT(*) FROM %s.%s", qSchema, qTable)).Scan(&count); err != nil {
		return CommandReply{
			Kind:  "text",
			Title: "Gagal menghitung",
			Text:  fmt.Sprintf("Gagal menghitung baris: %v", err),
		}
	}

	return CommandReply{
		Kind:  "text",
		Title: fmt.Sprintf("Jumlah baris tabel '%s'", tableName),
		Text:  fmt.Sprintf("Tabel '%s' memiliki %d baris.", tableName, count),
	}
}

// ---------- chatRowsHandler ----------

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

		res, err := db.Exec(fmt.Sprintf(
			"INSERT INTO %s.%s (role, content) VALUES ($1, $2) RETURNING id, role, content, created_at",
			qSchema, qTable,
		), req.Role, req.Content)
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
		err = db.QueryRow(fmt.Sprintf(
			"SELECT id, role, content, created_at FROM %s.%s WHERE id = currval(pg_get_serial_sequence('%s.%s','id'))",
			qSchema, qTable, qSchema, qTable,
		)).Scan(&lastID, &row.Role, &row.Content, &createdAt)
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

// ---------- tablesHandler ----------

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

	tableRows, err := db.Query(
		"SELECT table_name FROM information_schema.tables "+
			"WHERE table_schema = $1 AND table_type = 'BASE TABLE' ORDER BY table_name",
		schema,
	)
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

		cols, err := db.Query(
			"SELECT column_name FROM information_schema.columns "+
				"WHERE table_schema = $1 AND table_name = $2 ORDER BY ordinal_position",
			schema, tableName,
		)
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

		var tableRows2 []map[string]any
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
			tableRows2 = append(tableRows2, row)
		}

		tables = append(tables, TableInfo{
			Name:    tableName,
			Columns: columns,
			Rows:    tableRows2,
		})
	}

	json.NewEncoder(w).Encode(TablesResponse{
		Tables: tables,
	})
}

