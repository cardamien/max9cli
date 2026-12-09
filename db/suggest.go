package db

import (
	"database/sql"
	"sort"
	"strings"
)

// FuzzySuggest returns similar object names for "did you mean?" suggestions.
// Uses prefix matching and edit-distance-like heuristic.
func FuzzySuggest(db *sql.DB, query string, limit int) ([]string, error) {
	// Try prefix match first. Cut by runes, not bytes, and escape LIKE's own % and _.
	runes := []rune(query)
	like := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(string(runes[:minInt(3, len(runes))]))
	rows, err := db.Query(`SELECT DISTINCT name FROM objects WHERE name LIKE ? ESCAPE '\' LIMIT ?`, like+"%", limit*2)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type scored struct {
		name  string
		score int
	}
	var candidates []scored
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		candidates = append(candidates, scored{name, levenshtein(strings.ToLower(query), strings.ToLower(name))})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Also try FTS prefix search (best effort: a failed query only means fewer suggestions)
	if prefix := sanitizeFTS(string(runes[:minInt(len(runes), 5)]) + "*"); len(runes) >= 2 && prefix != "" {
		rows2, err := db.Query(`SELECT DISTINCT name FROM objects WHERE rowid IN (SELECT rowid FROM objects_fts WHERE objects_fts MATCH ?) LIMIT ?`, prefix, limit*2)
		if err == nil {
			defer rows2.Close()
			for rows2.Next() {
				var name string
				if rows2.Scan(&name) != nil {
					continue
				}
				candidates = append(candidates, scored{name, levenshtein(strings.ToLower(query), strings.ToLower(name))})
			}
		}
	}

	// Broad fallback: scan all names if we have few candidates (handles transpositions like cicle~/cycle~)
	if len(candidates) < limit {
		rows3, err := db.Query("SELECT DISTINCT name FROM objects")
		if err == nil {
			defer rows3.Close()
			for rows3.Next() {
				var name string
				if rows3.Scan(&name) != nil {
					continue
				}
				dist := levenshtein(strings.ToLower(query), strings.ToLower(name))
				if dist <= 3 {
					candidates = append(candidates, scored{name, dist})
				}
			}
		}
	}

	// Deduplicate and sort by score
	seen := map[string]bool{}
	var unique []scored
	for _, c := range candidates {
		if !seen[c.name] && c.score <= len(query)/2+2 {
			seen[c.name] = true
			unique = append(unique, c)
		}
	}
	sort.Slice(unique, func(i, j int) bool { return unique[i].score < unique[j].score })

	var result []string
	for i, c := range unique {
		if i >= limit {
			break
		}
		result = append(result, c.name)
	}
	return result, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// levenshtein computes simple edit distance between two strings.
func levenshtein(a, b string) int {
	la, lb := len(a), len(b)
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			d[i][j] = minInt(minInt(d[i-1][j]+1, d[i][j-1]+1), d[i-1][j-1]+cost)
		}
	}
	return d[la][lb]
}
