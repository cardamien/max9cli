package db

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/Cardamien/max9cli/internal"
)

// LookupObject returns all matching objects by name, optionally filtered by module.
func LookupObject(db *sql.DB, name string, module string) ([]internal.ObjectResult, error) {
	query := `SELECT o.name, o.module, COALESCE(o.category, ''), COALESCE(o.digest, ''), COALESCE(o.description_text, ''),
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
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("object lookup: %w", err)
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
	if ftsQuery == "" {
		return &internal.SearchResponse{Limit: limit}, nil
	}

	// Best matches first, a match in the name over the digest over the body. Without ORDER BY the rows came in
	// rowid order and LIMIT kept whichever came first: "filter" listed change, console, stripnote.
	rows, err := db.Query(
		`SELECT o.name, o.module, COALESCE(o.digest, '') FROM objects_fts JOIN objects o ON o.rowid = objects_fts.rowid
		WHERE objects_fts MATCH ? ORDER BY bm25(objects_fts, 10.0, 5.0, 1.0) LIMIT ?`, ftsQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("search objects: %w", err)
	}
	defer rows.Close()

	var results []internal.SearchResult
	for rows.Next() {
		var name, module, digest string
		if err := rows.Scan(&name, &module, &digest); err != nil {
			return nil, fmt.Errorf("search objects: %w", err)
		}
		results = append(results, internal.SearchResult{
			SourceType: "object",
			Name:       fmt.Sprintf("%s (%s)", name, module),
			Content:    digest,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search objects: %w", err)
	}

	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM objects_fts WHERE objects_fts MATCH ?`, ftsQuery).Scan(&total); err != nil {
		return nil, fmt.Errorf("search objects: %w", err)
	}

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
		// The prefix is literal text: LIKE's own % and _ are escaped (--prefix % listed every object).
		conditions = append(conditions, `name LIKE ? ESCAPE '\'`)
		args = append(args, strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(prefix)+"%")
	}
	if category != "" {
		conditions = append(conditions, "category = ?")
		args = append(args, category)
	}

	where := strings.Join(conditions, " AND ")

	var total int
	if err := db.QueryRow("SELECT COUNT(*) FROM objects WHERE "+where, args...).Scan(&total); err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}

	args = append(args, limit)
	rows, err := db.Query(
		"SELECT name, module, COALESCE(digest, '') FROM objects WHERE "+where+" ORDER BY name LIMIT ?", args...)
	if err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}
	defer rows.Close()

	var results []internal.SearchResult
	for rows.Next() {
		var name, module, digest string
		if err := rows.Scan(&name, &module, &digest); err != nil {
			return nil, fmt.Errorf("list objects: %w", err)
		}
		results = append(results, internal.SearchResult{
			SourceType: "object",
			Name:       fmt.Sprintf("%s (%s)", name, module),
			Content:    digest,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list objects: %w", err)
	}

	return &internal.SearchResponse{Results: results, Total: total, Limit: limit}, nil
}

// sanitizeFTS turns free text into an FTS5 query that cannot be a syntax error. A word made only of
// FTS5 bareword characters stays as is; any other word (cycle~, a-b, x.y, name:foo, (, ^) becomes a
// quoted string, which FTS5 tokenizes like the indexed text. A trailing * stays a prefix query. A
// "quoted phrase" is kept. AND, OR and NOT stay operators between two terms and are dropped elsewhere.
// Returns "" when nothing searchable is left; callers then return no results.
func sanitizeFTS(query string) string {
	type tok struct {
		s  string
		op bool
	}
	var toks []tok
	for i := 0; i < len(query); {
		c := query[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '"':
			inner := query[i+1:] // an unclosed quote runs to the end
			i = len(query)
			if end := strings.IndexByte(inner, '"'); end >= 0 {
				i = len(query) - len(inner) + end + 1
				inner = inner[:end]
			}
			star := i < len(query) && query[i] == '*'
			if star {
				i++
			}
			if strings.TrimSpace(inner) != "" {
				toks = append(toks, tok{s: ftsString(inner, star)})
			}
		default:
			j := i
			for j < len(query) && !strings.ContainsRune(" \t\n\r\"", rune(query[j])) {
				j++
			}
			w := query[i:j]
			i = j
			if w == "AND" || w == "OR" || w == "NOT" {
				toks = append(toks, tok{s: w, op: true})
				continue
			}
			base := strings.TrimRight(w, "*")
			if base == "" {
				continue
			}
			star := base != w
			if isFTSBareword(base) && base != "NEAR" {
				if star {
					base += "*"
				}
				toks = append(toks, tok{s: base})
			} else {
				toks = append(toks, tok{s: ftsString(base, star)})
			}
		}
	}
	var out []string
	for k, t := range toks {
		if t.op && (len(out) == 0 || toks[k-1].op || k+1 >= len(toks) || toks[k+1].op) {
			continue // an operator needs a term on each side
		}
		out = append(out, t.s)
	}
	return strings.Join(out, " ")
}

// ftsString quotes s as an FTS5 string ("" escapes a quote), with * after it for a prefix query.
func ftsString(s string, star bool) string {
	q := `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	if star {
		q += "*"
	}
	return q
}

// isFTSBareword reports whether s is an FTS5 bareword: ASCII letters, digits, _, and non-ASCII bytes.
func isFTSBareword(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c >= 0x80) {
			return false
		}
	}
	return true
}
