package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// SearchGuides searches articles and tutorials: tutorials first, then articles, limit in all.
func SearchGuides(db *sql.DB, query string, limit int) (*internal.SearchResponse, error) {
	var results []internal.SearchResult

	// Search tutorials
	rows, err := db.Query(`SELECT id, title, COALESCE(series, ''), COALESCE(description, '') FROM tutorials WHERE title LIKE ? OR description LIKE ? OR content LIKE ? LIMIT ?`,
		"%"+query+"%", "%"+query+"%", "%"+query+"%", limit)
	if err != nil {
		return nil, fmt.Errorf("search tutorials: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var title, series, desc string
		if err := rows.Scan(&id, &title, &series, &desc); err != nil {
			return nil, fmt.Errorf("search tutorials: %w", err)
		}
		results = append(results, internal.SearchResult{
			SourceType: "tutorial",
			ID:         id,
			Name:       title,
			Content:    desc,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search tutorials: %w", err)
	}

	// Search articles, with what is left of the limit (a negative limit means none, as in SQLite)
	artLimit := limit
	if limit >= 0 {
		artLimit = max(limit-len(results), 0)
	}
	rows2, err := db.Query(`SELECT rowid, COALESCE(title, ''), COALESCE(description, '') FROM articles WHERE title LIKE ? OR description LIKE ? OR content LIKE ? LIMIT ?`,
		"%"+query+"%", "%"+query+"%", "%"+query+"%", artLimit)
	if err != nil {
		return nil, fmt.Errorf("search articles: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var id int64
		var title, desc string
		if err := rows2.Scan(&id, &title, &desc); err != nil {
			return nil, fmt.Errorf("search articles: %w", err)
		}
		results = append(results, internal.SearchResult{
			SourceType: "article",
			ID:         id,
			Name:       title,
			Content:    desc,
		})
	}
	if err := rows2.Err(); err != nil {
		return nil, fmt.Errorf("search articles: %w", err)
	}

	// Total counts every match, not the rows the limit let through: it shrank with --limit, and the
	// "more results" line the formatter prints from it never appeared.
	var total int
	if err := db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM tutorials WHERE title LIKE ?1 OR description LIKE ?1 OR content LIKE ?1) +
		(SELECT COUNT(*) FROM articles WHERE title LIKE ?1 OR description LIKE ?1 OR content LIKE ?1)`,
		"%"+query+"%").Scan(&total); err != nil {
		return nil, fmt.Errorf("search guides: %w", err)
	}

	return &internal.SearchResponse{Results: results, Total: total, Limit: limit}, nil
}

// GetGuideByID returns full content of a tutorial or article.
func GetGuideByID(db *sql.DB, guideType string, id int64) (*internal.GuideResult, error) {
	switch guideType {
	case "tutorial":
		var g internal.GuideResult
		err := db.QueryRow(`SELECT id, title, COALESCE(series, ''), COALESCE(description, ''), COALESCE(content, '') FROM tutorials WHERE id = ?`, id).
			Scan(&g.ID, &g.Title, &g.Series, &g.Description, &g.Content)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("tutorial not found: %w", err)
		} else if err != nil {
			return nil, fmt.Errorf("tutorial %d: %w", id, err)
		}
		g.Type = "tutorial"
		return &g, nil
	case "article":
		var g internal.GuideResult
		err := db.QueryRow(`SELECT rowid, COALESCE(title, ''), COALESCE(description, ''), COALESCE(content, '') FROM articles WHERE rowid = ?`, id).
			Scan(&g.ID, &g.Title, &g.Description, &g.Content)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("article not found: %w", err)
		} else if err != nil {
			return nil, fmt.Errorf("article %d: %w", id, err)
		}
		g.Type = "article"
		return &g, nil
	default:
		return nil, fmt.Errorf("unknown guide type: %s", guideType)
	}
}
