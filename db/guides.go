package db

import (
	"database/sql"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// SearchGuides searches articles and tutorials.
func SearchGuides(db *sql.DB, query string, limit int) (*internal.SearchResponse, error) {
	var results []internal.SearchResult

	// Search tutorials
	rows, err := db.Query(`SELECT id, title, series, description FROM tutorials WHERE title LIKE ? OR description LIKE ? OR content LIKE ? LIMIT ?`,
		"%"+query+"%", "%"+query+"%", "%"+query+"%", limit)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var id int64
			var title, series, desc string
			rows.Scan(&id, &title, &series, &desc)
			results = append(results, internal.SearchResult{
				SourceType: "tutorial",
				ID:         id,
				Name:       title,
				Content:    desc,
			})
		}
	}

	// Search articles
	rows2, err := db.Query(`SELECT rowid, title, description FROM articles WHERE title LIKE ? OR description LIKE ? OR content LIKE ? LIMIT ?`,
		"%"+query+"%", "%"+query+"%", "%"+query+"%", limit)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var id int64
			var title, desc string
			rows2.Scan(&id, &title, &desc)
			results = append(results, internal.SearchResult{
				SourceType: "article",
				ID:         id,
				Name:       title,
				Content:    desc,
			})
		}
	}

	return &internal.SearchResponse{Results: results, Total: len(results), Limit: limit}, nil
}

// GetGuideByID returns full content of a tutorial or article.
func GetGuideByID(db *sql.DB, guideType string, id int64) (*internal.GuideResult, error) {
	switch guideType {
	case "tutorial":
		var g internal.GuideResult
		err := db.QueryRow(`SELECT id, title, series, description, content FROM tutorials WHERE id = ?`, id).
			Scan(&g.ID, &g.Title, &g.Series, &g.Description, &g.Content)
		if err != nil {
			return nil, fmt.Errorf("tutorial not found: %w", err)
		}
		g.Type = "tutorial"
		return &g, nil
	case "article":
		var g internal.GuideResult
		err := db.QueryRow(`SELECT rowid, title, description, content FROM articles WHERE rowid = ?`, id).
			Scan(&g.ID, &g.Title, &g.Description, &g.Content)
		if err != nil {
			return nil, fmt.Errorf("article not found: %w", err)
		}
		g.Type = "article"
		return &g, nil
	default:
		return nil, fmt.Errorf("unknown guide type: %s", guideType)
	}
}
