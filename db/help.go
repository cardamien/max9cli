package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// LookupHelp returns tabs and comment counts for an object's help patches.
func LookupHelp(db *sql.DB, objectName string) (*internal.HelpResult, error) {
	rows, err := db.Query(`SELECT tab_name, tab_index, digest,
		(SELECT COUNT(*) FROM help_comments WHERE help_patch_id = hp.id) AS comment_count
		FROM help_patches hp WHERE object_name = ? ORDER BY tab_index`, objectName)
	if err != nil {
		return nil, fmt.Errorf("help lookup: %w", err)
	}
	defer rows.Close()

	result := &internal.HelpResult{ObjectName: objectName}
	for rows.Next() {
		var tab internal.HelpTab
		var digest sql.NullString // many tabs have no digest
		if err := rows.Scan(&tab.TabName, &tab.TabIndex, &digest, &tab.CommentCount); err != nil {
			return nil, fmt.Errorf("help lookup: %w", err)
		}
		tab.Digest = digest.String
		result.Tabs = append(result.Tabs, tab)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("help lookup: %w", err)
	}
	if len(result.Tabs) == 0 {
		return nil, nil
	}
	return result, nil
}

// LookupHelpFull returns the tab overview plus every tab's comments, in tab order, each comment
// tagged with its tab name.
func LookupHelpFull(db *sql.DB, objectName string) (*internal.HelpResult, error) {
	result, err := LookupHelp(db, objectName)
	if err != nil || result == nil {
		return result, err
	}
	rows, err := db.Query(`SELECT hp.tab_name, hc.text, COALESCE(hc.is_bubble, 0)
		FROM help_comments hc JOIN help_patches hp ON hc.help_patch_id = hp.id
		WHERE hp.object_name = ? ORDER BY hp.tab_index, hc.id`, objectName)
	if err != nil {
		return nil, fmt.Errorf("help comments: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var c internal.HelpComment
		var isBubble int
		if err := rows.Scan(&c.Tab, &c.Text, &isBubble); err != nil {
			return nil, fmt.Errorf("help comments: %w", err)
		}
		c.IsBubble = isBubble != 0
		result.Comments = append(result.Comments, c)
	}
	return result, rows.Err()
}

// LookupHelpTab returns comments for a specific tab.
func LookupHelpTab(db *sql.DB, objectName, tabName string) (*internal.HelpResult, error) {
	result, err := LookupHelp(db, objectName)
	if err != nil || result == nil {
		return result, err
	}

	// Get help_patch_id for the tab
	var patchID int64
	err = db.QueryRow(`SELECT id FROM help_patches WHERE object_name = ? AND tab_name = ?`, objectName, tabName).Scan(&patchID)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil // tab not found, return without comments
	} else if err != nil {
		return nil, fmt.Errorf("help tab: %w", err)
	}

	rows, err := db.Query(`SELECT text, COALESCE(is_bubble, 0) FROM help_comments WHERE help_patch_id = ? ORDER BY id`, patchID)
	if err != nil {
		return nil, fmt.Errorf("help tab: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var c internal.HelpComment
		var isBubble int
		if err := rows.Scan(&c.Text, &isBubble); err != nil {
			return nil, fmt.Errorf("help tab: %w", err)
		}
		c.IsBubble = isBubble != 0
		result.Comments = append(result.Comments, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("help tab: %w", err)
	}
	return result, nil
}

// SearchHelp searches help comments via FTS.
func SearchHelp(db *sql.DB, query string, limit int) (*internal.SearchResponse, error) {
	ftsQuery := sanitizeFTS(query)
	if ftsQuery == "" {
		return &internal.SearchResponse{Limit: limit}, nil
	}
	rows, err := db.Query(`SELECT object_name, tab_name, comment_text FROM help_fts WHERE help_fts MATCH ? LIMIT ?`, ftsQuery, limit)
	if err != nil {
		return nil, fmt.Errorf("search help: %w", err)
	}
	defer rows.Close()

	var results []internal.SearchResult
	for rows.Next() {
		var objName, tabName, text string
		if err := rows.Scan(&objName, &tabName, &text); err != nil {
			return nil, fmt.Errorf("search help: %w", err)
		}
		results = append(results, internal.SearchResult{
			SourceType: "help",
			Name:       fmt.Sprintf("%s [%s]", objName, tabName),
			Content:    text,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("search help: %w", err)
	}

	var total int
	if err := db.QueryRow(`SELECT COUNT(*) FROM help_fts WHERE help_fts MATCH ?`, ftsQuery).Scan(&total); err != nil {
		return nil, fmt.Errorf("search help: %w", err)
	}

	return &internal.SearchResponse{Results: results, Total: total, Limit: limit}, nil
}
