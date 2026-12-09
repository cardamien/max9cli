package db

import (
	"database/sql"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// LookupLOMClass returns a class with properties and functions.
func LookupLOMClass(db *sql.DB, className string) (*internal.LOMClass, error) {
	var c internal.LOMClass
	var parentClass sql.NullString
	err := db.QueryRow(`SELECT name, description, canonical_path, parent_class FROM lom_classes WHERE name = ?`, className).
		Scan(&c.Name, &c.Description, &c.CanonicalPath, &parentClass)
	if err != nil {
		return nil, fmt.Errorf("lom class not found: %s", className)
	}
	if parentClass.Valid {
		c.ParentClass = parentClass.String
	}

	// Properties
	rows, err := db.Query(`SELECT name, type, access, description FROM lom_properties WHERE class_name = ? ORDER BY name`, className)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var p internal.LOMProperty
			rows.Scan(&p.Name, &p.Type, &p.Access, &p.Description)
			c.Properties = append(c.Properties, p)
		}
	}

	// Functions
	rows2, err := db.Query(`SELECT name, signature, description FROM lom_functions WHERE class_name = ? ORDER BY name`, className)
	if err == nil {
		defer rows2.Close()
		for rows2.Next() {
			var f internal.LOMFunction
			rows2.Scan(&f.Name, &f.Signature, &f.Description)
			c.Functions = append(c.Functions, f)
		}
	}

	return &c, nil
}

// ListLOMClasses returns all LOM classes.
func ListLOMClasses(db *sql.DB) ([]internal.LOMClass, error) {
	rows, err := db.Query(`SELECT name, description, canonical_path, COALESCE(parent_class, '') FROM lom_classes ORDER BY name`)
	if err != nil {
		return nil, fmt.Errorf("list lom: %w", err)
	}
	defer rows.Close()

	var classes []internal.LOMClass
	for rows.Next() {
		var c internal.LOMClass
		rows.Scan(&c.Name, &c.Description, &c.CanonicalPath, &c.ParentClass)
		classes = append(classes, c)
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

	// Build tree recursively
	var buildNode func(name string) internal.LOMTreeNode
	buildNode = func(name string) internal.LOMTreeNode {
		node := internal.LOMTreeNode{ClassName: name}
		for _, child := range childMap[name] {
			node.Children = append(node.Children, buildNode(child))
		}
		return node
	}

	var tree []internal.LOMTreeNode
	for _, root := range roots {
		tree = append(tree, buildNode(root))
	}
	return tree, nil
}
