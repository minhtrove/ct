// Package authz provides Casbin-based authorization for the application
package authz

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/casbin/casbin/v2/model"
	"github.com/casbin/casbin/v2/persist"
)

// SQLiteAdapter implements persist.Adapter for SQLite using the existing *sql.DB connection
type SQLiteAdapter struct {
	db *sql.DB
}

// NewSQLiteAdapter creates a new adapter that uses the existing database connection
func NewSQLiteAdapter(db *sql.DB) *SQLiteAdapter {
	return &SQLiteAdapter{db: db}
}

// LoadPolicy loads all policy rules from the database
func (a *SQLiteAdapter) LoadPolicy(model model.Model) error {
	rows, err := a.db.Query("SELECT ptype, v0, v1, v2, v3, v4, v5 FROM casbin_rules")
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var ptype, v0, v1, v2, v3, v4, v5 string
		if err := rows.Scan(&ptype, &v0, &v1, &v2, &v3, &v4, &v5); err != nil {
			return err
		}
		line := buildPolicyLine(ptype, v0, v1, v2, v3, v4, v5)
		persist.LoadPolicyLine(line, model)
	}
	return rows.Err()
}

// SavePolicy saves all policy rules to the database
func (a *SQLiteAdapter) SavePolicy(model model.Model) error {
	// Clear existing policies
	if _, err := a.db.Exec("DELETE FROM casbin_rules"); err != nil {
		return err
	}

	// Save p policies
	for ptype, ast := range model["p"] {
		for _, rule := range ast.Policy {
			if err := a.insertPolicyLine(ptype, rule); err != nil {
				return err
			}
		}
	}

	// Save g policies (role assignments)
	for ptype, ast := range model["g"] {
		for _, rule := range ast.Policy {
			if err := a.insertPolicyLine(ptype, rule); err != nil {
				return err
			}
		}
	}
	return nil
}

// AddPolicy adds a policy rule to the storage
func (a *SQLiteAdapter) AddPolicy(sec string, ptype string, rule []string) error {
	return a.insertPolicyLine(ptype, rule)
}

// RemovePolicy removes a policy rule from the storage
func (a *SQLiteAdapter) RemovePolicy(sec string, ptype string, rule []string) error {
	query := "DELETE FROM casbin_rules WHERE ptype = ?"
	args := []interface{}{ptype}

	for i, v := range rule {
		query += fmt.Sprintf(" AND v%d = ?", i)
		args = append(args, v)
	}

	_, err := a.db.Exec(query, args...)
	return err
}

// RemoveFilteredPolicy removes policy rules that match the filter from the storage
func (a *SQLiteAdapter) RemoveFilteredPolicy(sec string, ptype string, fieldIndex int, fieldValues ...string) error {
	query := "DELETE FROM casbin_rules WHERE ptype = ?"
	args := []interface{}{ptype}

	for i, v := range fieldValues {
		if v != "" {
			query += fmt.Sprintf(" AND v%d = ?", fieldIndex+i)
			args = append(args, v)
		}
	}

	_, err := a.db.Exec(query, args...)
	return err
}

// insertPolicyLine inserts a single policy line into the database
func (a *SQLiteAdapter) insertPolicyLine(ptype string, rule []string) error {
	values := make([]string, 6)
	for i := 0; i < 6 && i < len(rule); i++ {
		values[i] = rule[i]
	}

	_, err := a.db.Exec(
		"INSERT INTO casbin_rules (ptype, v0, v1, v2, v3, v4, v5) VALUES (?, ?, ?, ?, ?, ?, ?)",
		ptype, values[0], values[1], values[2], values[3], values[4], values[5],
	)
	return err
}

// buildPolicyLine constructs a policy line string from components
func buildPolicyLine(ptype string, values ...string) string {
	var sb strings.Builder
	sb.WriteString(ptype)
	for _, v := range values {
		if v != "" {
			sb.WriteString(", ")
			sb.WriteString(v)
		}
	}
	return sb.String()
}
