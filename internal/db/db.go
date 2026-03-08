// Package db provides database connection and query utilities.
package db

import (
	"database/sql"
	"os"
	"path/filepath"

	"github.com/minhtranin/ct/internal/logger"
	_ "modernc.org/sqlite"
)

// DB holds the database connection
var DB *sql.DB

// ConnectToSQLite connects to SQLite database and creates tables if they don't exist
func ConnectToSQLite(dbPath string) (*sql.DB, error) {
	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return nil, err
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, err
	}

	// Test connection
	if err = db.Ping(); err != nil {
		return nil, err
	}

	// Enable WAL mode for better concurrency (allows multiple readers + external tools)
	_, err = db.Exec("PRAGMA journal_mode = WAL")
	if err != nil {
		return nil, err
	}

	// Set busy timeout to wait instead of failing immediately on lock
	_, err = db.Exec("PRAGMA busy_timeout = 5000")
	if err != nil {
		return nil, err
	}

	// Enable foreign keys
	_, err = db.Exec("PRAGMA foreign_keys = ON")
	if err != nil {
		return nil, err
	}

	// Create tables
	if err = createTables(db); err != nil {
		return nil, err
	}

	DB = db
	logger.Info("SQLite", "Connected to SQLite successfully")
	return db, nil
}

// createTables creates all necessary tables
func createTables(db *sql.DB) error {
	schema := `
	-- companies table
	CREATE TABLE IF NOT EXISTS companies (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		email TEXT NOT NULL,
		phone TEXT DEFAULT '',
		address TEXT DEFAULT '',
		currency TEXT DEFAULT 'VND',
		timezone TEXT DEFAULT 'UTC',
		is_active INTEGER DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- users table
	CREATE TABLE IF NOT EXISTS users (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		email TEXT UNIQUE NOT NULL,
		password_hash TEXT NOT NULL,
		name TEXT DEFAULT '',
		role TEXT DEFAULT 'dev',
		company_id INTEGER REFERENCES companies(id),
		avatar_file_id INTEGER DEFAULT 0,
		email_verified INTEGER DEFAULT 0,
		verify_token TEXT DEFAULT '',
		verify_expires_at DATETIME,
		last_email_sent_at DATETIME,
		reset_token TEXT DEFAULT '',
		reset_expires_at DATETIME,
		last_login_at DATETIME,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- accounts table
	CREATE TABLE IF NOT EXISTS accounts (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		balance REAL DEFAULT 0,
		currency TEXT DEFAULT 'VND',
		description TEXT DEFAULT '',
		account_number TEXT DEFAULT '',
		company_id INTEGER REFERENCES companies(id),
		is_active INTEGER DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- categories table
	CREATE TABLE IF NOT EXISTS categories (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		type TEXT NOT NULL,
		color TEXT DEFAULT '#6366f1',
		icon TEXT DEFAULT '',
		description TEXT DEFAULT '',
		company_id INTEGER REFERENCES companies(id),
		is_active INTEGER DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- budgets table
	CREATE TABLE IF NOT EXISTS budgets (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		category_id INTEGER REFERENCES categories(id),
		name TEXT NOT NULL,
		amount REAL NOT NULL,
		spent REAL DEFAULT 0,
		currency TEXT DEFAULT 'VND',
		period TEXT NOT NULL,
		start_date DATETIME NOT NULL,
		end_date DATETIME NOT NULL,
		company_id INTEGER REFERENCES companies(id),
		is_active INTEGER DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- transactions table
	CREATE TABLE IF NOT EXISTS transactions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		type TEXT NOT NULL,
		amount REAL NOT NULL,
		currency TEXT DEFAULT 'VND',
		description TEXT DEFAULT '',
		from_account_id INTEGER REFERENCES accounts(id),
		to_account_id INTEGER REFERENCES accounts(id),
		category_id INTEGER REFERENCES categories(id),
		status TEXT DEFAULT 'pending',
		created_by_id INTEGER REFERENCES users(id),
		created_by_name TEXT DEFAULT '',
		approved_by_id INTEGER REFERENCES users(id),
		approved_by_name TEXT DEFAULT '',
		rejection_reason TEXT DEFAULT '',
		company_id INTEGER REFERENCES companies(id),
		transaction_date DATETIME,
		approved_at DATETIME,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- audit_logs table
	CREATE TABLE IF NOT EXISTS audit_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		action TEXT NOT NULL,
		entity TEXT NOT NULL,
		entity_id INTEGER DEFAULT 0,
		user_id INTEGER REFERENCES users(id),
		user_name TEXT DEFAULT '',
		user_email TEXT DEFAULT '',
		company_id INTEGER REFERENCES companies(id),
		changes TEXT DEFAULT '',
		ip_address TEXT DEFAULT '',
		user_agent TEXT DEFAULT '',
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- casbin_rules table for RBAC policies
	CREATE TABLE IF NOT EXISTS casbin_rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		ptype TEXT NOT NULL,
		v0 TEXT DEFAULT '',
		v1 TEXT DEFAULT '',
		v2 TEXT DEFAULT '',
		v3 TEXT DEFAULT '',
		v4 TEXT DEFAULT '',
		v5 TEXT DEFAULT ''
	);

	-- notifications table for in-app notifications
	CREATE TABLE IF NOT EXISTS notifications (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL REFERENCES users(id),
		company_id INTEGER NOT NULL REFERENCES companies(id),
		title TEXT NOT NULL,
		message TEXT NOT NULL,
		type TEXT NOT NULL DEFAULT 'info',
		link TEXT DEFAULT '',
		is_read INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

	-- notification_policies table for role-based notification settings
	CREATE TABLE IF NOT EXISTS notification_policies (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		role TEXT NOT NULL,
		notification_type TEXT NOT NULL,
		enabled INTEGER DEFAULT 1,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		UNIQUE(role, notification_type)
	);

	-- Create indexes for better query performance
	CREATE INDEX IF NOT EXISTS idx_users_email ON users(email);
	CREATE INDEX IF NOT EXISTS idx_users_company_id ON users(company_id);
	CREATE INDEX IF NOT EXISTS idx_accounts_company_id ON accounts(company_id);
	CREATE INDEX IF NOT EXISTS idx_categories_company_id ON categories(company_id);
	CREATE INDEX IF NOT EXISTS idx_budgets_company_id ON budgets(company_id);
	CREATE INDEX IF NOT EXISTS idx_transactions_company_id ON transactions(company_id);
	CREATE INDEX IF NOT EXISTS idx_transactions_status ON transactions(status);
	CREATE INDEX IF NOT EXISTS idx_audit_logs_company_id ON audit_logs(company_id);
	CREATE INDEX IF NOT EXISTS idx_casbin_rules_ptype ON casbin_rules(ptype);
	CREATE INDEX IF NOT EXISTS idx_notifications_user ON notifications(user_id, is_read, created_at DESC);
	CREATE INDEX IF NOT EXISTS idx_notification_policies_role ON notification_policies(role);
	`

	_, err := db.Exec(schema)
	return err
}

// GetDB returns the database instance
func GetDB() *sql.DB {
	return DB
}
