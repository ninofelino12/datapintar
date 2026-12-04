package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"os"

	_ "github.com/lib/pq"
)

type SchemasResponse struct {
	Schemas []string `json:"schemas"`
}

func HandleSchemas(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")

	// Get database URL from environment
	dbURL := os.Getenv("NEON_DATABASE_URL")
	if dbURL == "" {
		http.Error(w, `{"error":"NEON_DATABASE_URL not configured"}`, http.StatusBadRequest)
		return
	}

	// Connect to database
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		http.Error(w, `{"error":"Failed to connect to database"}`, http.StatusInternalServerError)
		return
	}
	defer db.Close()

	// Query available schemas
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
