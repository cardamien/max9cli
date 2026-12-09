package db

import (
	"database/sql"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// UnifiedSearch queries the unified_fts index across all content types.
func UnifiedSearch(db *sql.DB, query string, limit int) (*internal.SearchResponse, error) {
	ftsQuery := sanitizeFTS(query)
	if ftsQuery == "" {
		return &internal.SearchResponse{Limit: limit}, nil
	}

	rows, err := db.Query(
		`SELECT source_type, name, snippet(unified_fts, 2, '>>>', '<<<', '...', 40) AS content
		 FROM unified_fts WHERE unified_fts MATCH ? ORDER BY rank LIMIT ?`, ftsQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("unified search: %w", err)
	}
	defer rows.Close()

	var results []internal.SearchResult
	for rows.Next() {
		var r internal.SearchResult
		if err := rows.Scan(&r.SourceType, &r.Name, &r.Content); err != nil {
			return nil, fmt.Errorf("unified search: %w", err)
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("unified search: %w", err)
	}

	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM unified_fts WHERE unified_fts MATCH ?`, ftsQuery).Scan(&total); err != nil {
		return nil, fmt.Errorf("unified search: %w", err)
	}

	return &internal.SearchResponse{Results: results, Total: total, Limit: limit}, nil
}
