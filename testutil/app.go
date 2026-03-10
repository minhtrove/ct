// Package testutil provides test utilities for integration testing
package testutil

import (
	"bytes"
	"database/sql"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/notification"
	"github.com/minhtranin/ct/internal/router"
	_ "modernc.org/sqlite"
)

// TestCompany represents a test company
type TestCompany struct {
	ID   int64
	Name string
}

// TestUser represents a test user
type TestUser struct {
	ID        int64
	Email     string
	Name      string
	Role      string
	CompanyID int64
}

// CreateCompany creates a test company
func CreateCompany(db *sql.DB, name, email string) (*TestCompany, error) {
	result, err := db.Exec(`
		INSERT INTO companies (name, email, currency, created_at, updated_at)
		VALUES (?, ?, 'VND', ?, ?)
	`, name, email, time.Now(), time.Now())
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &TestCompany{ID: id, Name: name}, nil
}

// CreateUser creates a test user
func CreateUser(db *sql.DB, email, name, role string, companyID int64) (*TestUser, error) {
	result, err := db.Exec(`
		INSERT INTO users (email, password_hash, name, role, company_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, email, "hashed_password", name, role, companyID, time.Now(), time.Now())
	if err != nil {
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &TestUser{ID: id, Email: email, Name: name, Role: role, CompanyID: companyID}, nil
}

// TestApp represents a test application with real handlers
type TestApp struct {
	DB       *sql.DB
	App      *fiber.App
	TestUser *TestUser
}

// SetupTestApp creates a test app with real handlers
func SetupTestApp(t *testing.T) *TestApp {
	t.Helper()

	// Create test database
	testDir := "./data"
	if err := os.MkdirAll(testDir, 0755); err != nil {
		t.Fatalf("Failed to create test data directory: %v", err)
	}

	dbPath := filepath.Join(testDir, "ct_test.db")

	// Remove existing test DB
	if _, err := os.Stat(dbPath); err == nil {
		os.Remove(dbPath)
	}

	testDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("Failed to open test database: %v", err)
	}

	// Configure SQLite
	testDB.Exec("PRAGMA journal_mode = WAL")
	testDB.Exec("PRAGMA busy_timeout = 5000")
	testDB.Exec("PRAGMA foreign_keys = ON")

	// Create schema
	if err := createTestSchema(testDB); err != nil {
		testDB.Close()
		os.Remove(dbPath)
		t.Fatalf("Failed to create test schema: %v", err)
	}

	// Initialize Casbin enforcer
	if err := authz.InitEnforcer(testDB); err != nil {
		testDB.Close()
		os.Remove(dbPath)
		t.Fatalf("Failed to initialize Casbin: %v", err)
	}

	// Seed default policies
	authz.SeedDefaultPolicies()

	// Initialize handlers with test DB
	handler.InitAuth(testDB)

	// Initialize notification service
	notificationService := notification.NewService(testDB)
	handler.SetNotificationService(notificationService)

	// Create Fiber app
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
	})

	// Register routes (uses real handlers)
	router.Register(app)

	// Create test company
	company, err := CreateCompany(testDB, "Test Company", "test@company.com")
	if err != nil {
		t.Fatalf("Failed to create test company: %v", err)
	}

	// Create test user with super_admin role
	testUser, err := CreateUser(testDB, "test@company.com", "Test User", "super_admin", company.ID)
	if err != nil {
		t.Fatalf("Failed to create test user: %v", err)
	}

	return &TestApp{
		DB:       testDB,
		App:      app,
		TestUser: testUser,
	}
}

// Teardown closes the test app
func (ta *TestApp) Teardown(t *testing.T) {
	t.Helper()
	if ta.DB != nil {
		ta.DB.Close()
	}
	// Clean up test DB files
	os.Remove("./data/ct_test.db")
	os.Remove("./data/ct_test.db-wal")
	os.Remove("./data/ct_test.db-shm")
}

// PostForm makes an authenticated POST request with form data
func (ta *TestApp) PostForm(path string, formData map[string]string) *http.Response {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for key, value := range formData {
		w.WriteField(key, value)
	}
	w.Close()

	req := httptest.NewRequest("POST", path, &b)
	req.Header.Set("Content-Type", w.FormDataContentType())

	// Set session cookie (simulates logged in user)
	req.AddCookie(&http.Cookie{
		Name:  "user_id",
		Value: string(rune('0' + ta.TestUser.ID)),
	})

	resp, err := ta.App.Test(req)
	if err != nil {
		return &http.Response{StatusCode: 500}
	}
	return resp
}

// Get makes an authenticated GET request
func (ta *TestApp) Get(path string) *http.Response {
	req := httptest.NewRequest("GET", path, nil)

	// Set session cookie
	req.AddCookie(&http.Cookie{
		Name:  "user_id",
		Value: string(rune('0' + ta.TestUser.ID)),
	})

	resp, err := ta.App.Test(req)
	if err != nil {
		return &http.Response{StatusCode: 500}
	}
	return resp
}

// PostFormAs makes a POST request authenticated as a specific user
func (ta *TestApp) PostFormAs(user *TestUser, path string, formData map[string]string) *http.Response {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for key, value := range formData {
		w.WriteField(key, value)
	}
	w.Close()

	req := httptest.NewRequest("POST", path, &b)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.AddCookie(&http.Cookie{
		Name:  "user_id",
		Value: fmt.Sprintf("%d", user.ID),
	})

	resp, err := ta.App.Test(req)
	if err != nil {
		return &http.Response{StatusCode: 500}
	}
	return resp
}

// GetAs makes a GET request authenticated as a specific user
func (ta *TestApp) GetAs(user *TestUser, path string) *http.Response {
	req := httptest.NewRequest("GET", path, nil)
	req.AddCookie(&http.Cookie{
		Name:  "user_id",
		Value: fmt.Sprintf("%d", user.ID),
	})

	resp, err := ta.App.Test(req)
	if err != nil {
		return &http.Response{StatusCode: 500}
	}
	return resp
}

// createTestSchema creates the test database schema
func createTestSchema(db *sql.DB) error {
	schema := `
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

	CREATE TABLE IF NOT EXISTS custom_roles (
		role TEXT PRIMARY KEY,
		display_name TEXT NOT NULL,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		updated_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);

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
	`

	_, err := db.Exec(schema)
	return err
}
