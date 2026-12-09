package db

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/Cardamien/max9cli/internal"
)

// LookupJSAPIClass returns a class with its methods and properties.
// Filters by category='js' to avoid collisions with Node for Max API entries.
func LookupJSAPIClass(db *sql.DB, className string) (*internal.JSAPIClass, error) {
	var c internal.JSAPIClass
	var parentClass sql.NullString
	err := db.QueryRow(`SELECT name, COALESCE(description, ''), parent_class, category FROM js_api_classes WHERE name = ? AND category = 'js'`, className).
		Scan(&c.Name, &c.Description, &parentClass, &c.Category)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("jsapi class not found: %s", className)
	} else if err != nil {
		return nil, fmt.Errorf("jsapi class %s: %w", className, err)
	}
	if parentClass.Valid {
		c.ParentClass = parentClass.String
	}

	// Methods
	rows, err := db.Query(`SELECT name, `+jsMethodCols+` FROM js_api_methods WHERE class_name = ? ORDER BY name`, className)
	if err != nil {
		return nil, fmt.Errorf("jsapi methods: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m internal.JSAPIMethod
		if err := rows.Scan(&m.Name, &m.Signature, &m.Description, &m.ReturnType, &m.Parameters); err != nil {
			return nil, fmt.Errorf("jsapi methods: %w", err)
		}
		c.Methods = append(c.Methods, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("jsapi methods: %w", err)
	}

	// Properties
	rows2, err := db.Query(`SELECT name, COALESCE(type, ''), COALESCE(access, ''), COALESCE(description, '') FROM js_api_properties WHERE class_name = ? ORDER BY name`, className)
	if err != nil {
		return nil, fmt.Errorf("jsapi properties: %w", err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var p internal.JSAPIProperty
		if err := rows2.Scan(&p.Name, &p.Type, &p.Access, &p.Description); err != nil {
			return nil, fmt.Errorf("jsapi properties: %w", err)
		}
		c.Properties = append(c.Properties, p)
	}
	if err := rows2.Err(); err != nil {
		return nil, fmt.Errorf("jsapi properties: %w", err)
	}

	return &c, nil
}

// jsMethodCols are the nullable js_api_methods columns, NULL read as "".
const jsMethodCols = `COALESCE(signature, ''), COALESCE(description, ''), COALESCE(return_type, ''), COALESCE(parameters, '')`

// LookupJSAPIMethod returns a single method from a class.
func LookupJSAPIMethod(db *sql.DB, className, methodName string) (*internal.JSAPIMethod, error) {
	var m internal.JSAPIMethod
	err := db.QueryRow(`SELECT name, `+jsMethodCols+` FROM js_api_methods WHERE class_name = ? AND name = ?`,
		className, methodName).Scan(&m.Name, &m.Signature, &m.Description, &m.ReturnType, &m.Parameters)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, notFound("method %s.%s not found", className, methodName)
	} else if err != nil {
		return nil, fmt.Errorf("method %s.%s: %w", className, methodName, err)
	}
	return &m, nil
}

// ListJSAPIClasses returns all classes with method/property counts.
// Filters to category='js' to exclude Node for Max and LOM entries.
func ListJSAPIClasses(db *sql.DB) ([]internal.JSAPIListItem, error) {
	rows, err := db.Query(`SELECT f.class_name, f.method_count, f.property_count FROM js_api_full f JOIN js_api_classes c ON f.class_name = c.name WHERE c.category = 'js' ORDER BY f.class_name`)
	if err != nil {
		return nil, fmt.Errorf("list jsapi: %w", err)
	}
	defer rows.Close()

	var items []internal.JSAPIListItem
	for rows.Next() {
		var item internal.JSAPIListItem
		if err := rows.Scan(&item.Name, &item.MethodCount, &item.PropertyCount); err != nil {
			return nil, fmt.Errorf("list jsapi: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list jsapi: %w", err)
	}
	return items, nil
}
