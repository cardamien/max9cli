package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// LookupLOMClass returns a class with properties and functions.
func LookupLOMClass(db *sql.DB, className string) (*internal.LOMClass, error) {
	var c internal.LOMClass
	var parentClass sql.NullString
	err := db.QueryRow(`SELECT name, COALESCE(description, ''), COALESCE(canonical_path, ''), parent_class FROM lom_classes WHERE name = ?`, className).
		Scan(&c.Name, &c.Description, &c.CanonicalPath, &parentClass)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("lom class not found: %s", className)
	} else if err != nil {
		return nil, fmt.Errorf("lom class %s: %w", className, err)
	}
	if parentClass.Valid {
		c.ParentClass = parentClass.String
	}

	// Properties
	rows, err := db.Query(`SELECT name, COALESCE(type, ''), COALESCE(access, ''), COALESCE(description, '') FROM lom_properties WHERE class_name = ? ORDER BY name`, className)
	if err != nil {
		return nil, fmt.Errorf("lom properties: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p internal.LOMProperty
		if err := rows.Scan(&p.Name, &p.Type, &p.Access, &p.Description); err != nil {
			return nil, fmt.Errorf("lom properties: %w", err)
		}
		c.Properties = append(c.Properties, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lom properties: %w", err)
	}

	// Functions
	rows2, err := db.Query(`SELECT name, COALESCE(signature, ''), COALESCE(description, '') FROM lom_functions WHERE class_name = ? ORDER BY name`, className)
	if err != nil {
		return nil, fmt.Errorf("lom functions: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var f internal.LOMFunction
		if err := rows2.Scan(&f.Name, &f.Signature, &f.Description); err != nil {
			return nil, fmt.Errorf("lom functions: %w", err)
		}
		c.Functions = append(c.Functions, f)
	}
	if err := rows2.Err(); err != nil {
		return nil, fmt.Errorf("lom functions: %w", err)
	}

	return &c, nil
}

// ListLOMClasses returns all LOM classes.
func ListLOMClasses(db *sql.DB) ([]internal.LOMClass, error) {
	rows, err := db.Query(`SELECT COALESCE(name, ''), COALESCE(description, ''), COALESCE(canonical_path, ''), COALESCE(parent_class, '') FROM lom_classes ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list lom: %w", err)
	}
	defer rows.Close()

	var classes []internal.LOMClass
	for rows.Next() {
		var c internal.LOMClass
		if err := rows.Scan(&c.Name, &c.Description, &c.CanonicalPath, &c.ParentClass); err != nil {
			return nil, fmt.Errorf("list lom: %w", err)
		}
		classes = append(classes, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list lom: %w", err)
	}
	return classes, nil
}

// LOMTree builds a hierarchical tree from parent_class relationships.
func LOMTree(db *sql.DB) ([]internal.LOMTreeNode, error) {
	classes, err := ListLOMClasses(db)
	if err != nil {
		return nil, err
	}

	// Build parent -> children map
	childMap := make(map[string][]string)
	allNames := make(map[string]bool)
	for _, c := range classes {
		allNames[c.Name] = true
		childMap[c.ParentClass] = append(childMap[c.ParentClass], c.Name)
	}

	// Find roots (classes whose parent is empty or not in the class list)
	var roots []string
	for _, c := range classes {
		if c.ParentClass == "" || !allNames[c.ParentClass] {
			roots = append(roots, c.Name)
		}
	}

	// Build tree recursively. Each class is placed once, so a parent_class cycle cannot recurse forever.
	placed := make(map[string]bool)
	var buildNode func(name string) internal.LOMTreeNode
	buildNode = func(name string) internal.LOMTreeNode {
		placed[name] = true
		node := internal.LOMTreeNode{ClassName: name}
		for _, child := range childMap[name] {
			if !placed[child] {
				node.Children = append(node.Children, buildNode(child))
			}
		}
		return node
	}

	var tree []internal.LOMTreeNode
	for _, root := range roots {
		if !placed[root] {
			tree = append(tree, buildNode(root))
		}
	}
	// Classes in a parent_class cycle have no root above them: list them as roots rather than drop them.
	for _, c := range classes {
		if !placed[c.Name] {
			tree = append(tree, buildNode(c.Name))
		}
	}
	return tree, nil
}
