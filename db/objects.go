package db

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/Cardamien/max9cli/internal"
)

// LookupObject returns all matching objects by name, optionally filtered by module.
func LookupObject(db *sql.DB, name string, module string) ([]internal.ObjectResult, error) {
	query := `SELECT o.name, o.module, o.category, o.digest, o.description_text,
		COALESCE(o.inlets, '[]'), COALESCE(o.outlets, '[]'),
		COALESCE(o.arguments, '[]'), COALESCE(o.attributes, '[]'),
		COALESCE(o.methods, '[]'), COALESCE(o.seealso, '[]'),
		COALESCE(o.output_description, '[]'),
		COALESCE((SELECT wo.description FROM web_objects wo WHERE wo.name = o.name AND LOWER(wo.module) = LOWER(o.module) ORDER BY wo.module DESC LIMIT 1), '') AS web_description,
		COALESCE((SELECT wo.output_description FROM web_objects wo WHERE wo.name = o.name AND LOWER(wo.module) = LOWER(o.module) ORDER BY wo.module DESC LIMIT 1), '') AS web_output_description,
		COALESCE((SELECT wo.source_url FROM web_objects wo WHERE wo.name = o.name AND LOWER(wo.module) = LOWER(o.module) ORDER BY wo.module DESC LIMIT 1), '') AS web_url,
		(SELECT COUNT(*) FROM help_patches hp WHERE hp.object_name = o.name) AS help_tab_count,
		(SELECT COUNT(*) FROM help_comments hc JOIN help_patches hp ON hc.help_patch_id = hp.id WHERE hp.object_name = o.name) AS help_comment_count,
		COALESCE((SELECT GROUP_CONCAT(DISTINCT t.series) FROM tutorials t WHERE t.content LIKE '%' || o.name || '%'), '') AS mentioned_in_tutorials
		FROM objects o
		WHERE o.name = ?`
	args := []any{name}

	if module != "" {
		query += " AND o.module = ?"
		args = append(args, module)
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("object lookup: %w", err)
	}
	defer rows.Close()

	var results []internal.ObjectResult
	for rows.Next() {
		var r internal.ObjectResult
		err := rows.Scan(&r.Name, &r.Module, &r.Category, &r.Digest, &r.DescriptionText,
			&r.Inlets, &r.Outlets, &r.Arguments, &r.Attributes, &r.Methods,
			&r.SeeAlso, &r.OutputDesc,
			&r.WebDescription, &r.WebOutputDesc, &r.WebURL,
			&r.HelpTabCount, &r.HelpCommentCount, &r.TutorialMentions)
		if err != nil {
			return nil, fmt.Errorf("scan object: %w", err)
		}
		results = append(results, r)
	}
	return results, nil
}

// IsRNBOModule reports whether a module holds RNBO objects rather than Max objects.
func IsRNBOModule(module string) bool {
	return module == "rnbo" || module == "rnbo-max"
}

// SplitRNBO separates RNBO rows from the rest; it returns the kept rows and the
// modules of the removed ones.
func SplitRNBO(results []internal.ObjectResult) ([]internal.ObjectResult, []string) {
	var kept []internal.ObjectResult
	var hidden []string
	for _, r := range results {
		if IsRNBOModule(r.Module) {
			hidden = append(hidden, r.Module)
		} else {
			kept = append(kept, r)
		}
	}
	return kept, hidden
}

// SearchObjects performs FTS5 search on objects.
func SearchObjects(db *sql.DB, query string, limit int) (*internal.SearchResponse, error) {
	ftsQuery := sanitizeFTS(query)

	rows, err := db.Query(
		`SELECT name, module, digest FROM objects WHERE rowid IN (
			SELECT rowid FROM objects_fts WHERE objects_fts MATCH ?
		) LIMIT ?`, ftsQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("search objects: %w", err)
	}
	defer rows.Close()

	var results []internal.SearchResult
	for rows.Next() {
		var name, module, digest string
		if err := rows.Scan(&name, &module, &digest); err != nil {
			continue
		}
		results = append(results, internal.SearchResult{
			SourceType: "object",
			Name:       fmt.Sprintf("%s (%s)", name, module),
			Content:    digest,
		})
	}

	var total int
	db.QueryRow(`SELECT COUNT(*) FROM objects_fts WHERE objects_fts MATCH ?`, ftsQuery).Scan(&total)

	return &internal.SearchResponse{Results: results, Total: total, Limit: limit}, nil
}

// ListObjects enumerates objects with filters. At least one filter required.
func ListObjects(db *sql.DB, module, prefix, category string, limit int) (*internal.SearchResponse, error) {
	if module == "" && prefix == "" && category == "" {
		return nil, fmt.Errorf("doc list requires at least one filter: --module, --prefix, or --category")
	}

	var conditions []string
	var args []any

	if module != "" {
		conditions = append(conditions, "module = ?")
		args = append(args, module)
	}
	if prefix != "" {
		conditions = append(conditions, "name LIKE ?")
		args = append(args, prefix+"%")
	}
	if category != "" {
		conditions = append(conditions, "category = ?")
		args = append(args, category)
	}

	where := strings.Join(conditions, " AND ")

	var total int
	db.QueryRow("SELECT COUNT(*) FROM objects WHERE "+where, args...).Scan(&total)

	args = append(args, limit)
	rows, err := db.Query(
		"SELECT name, module, digest FROM objects WHERE "+where+" ORDER BY name LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}
	defer rows.Close()

	var results []internal.SearchResult
	for rows.Next() {
		var name, module, digest string
		rows.Scan(&name, &module, &digest)
		results = append(results, internal.SearchResult{
			SourceType: "object",
			Name:       fmt.Sprintf("%s (%s)", name, module),
			Content:    digest,
		})
	}

	return &internal.SearchResponse{Results: results, Total: total, Limit: limit}, nil
}

// sanitizeFTS wraps terms containing ~ in quotes for FTS5 compatibility.
func sanitizeFTS(query string) string {
	words := strings.Fields(query)
	for i, w := range words {
		if strings.Contains(w, "~") && !strings.HasPrefix(w, "\"") {
			words[i] = fmt.Sprintf(`"%s"`, w)
		}
	}
	return strings.Join(words, " ")
}
