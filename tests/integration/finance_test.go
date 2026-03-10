package integration_test

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/minhtranin/ct/internal/cron"
	"github.com/minhtranin/ct/internal/notification"
	"github.com/minhtranin/ct/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateAccountHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create account via actual handler
	resp := ta.PostForm("/api/accounts", map[string]string{
		"name":           "Test Bank Account",
		"type":           "bank",
		"account_number": "1234567890",
		"description":    "Test account",
	})

	// Handler returns redirect or toast - check it's not 401/500
	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify account was created in DB
	var count int
	err := ta.DB.QueryRow("SELECT COUNT(*) FROM accounts WHERE name = ?", "Test Bank Account").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)

	// Verify audit log was created
	err = ta.DB.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE entity = 'account' AND action = 'create'").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestUpdateAccountHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// First create an account
	ta.PostForm("/api/accounts", map[string]string{
		"name": "Original Name",
		"type": "cash",
	})

	// Get account ID
	var accountID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Original Name").Scan(&accountID)

	// Update via handler
	resp := ta.PostForm("/api/accounts/1", map[string]string{
		"name": "Updated Name",
		"type": "bank",
	})

	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify update in DB
	var name string
	err := ta.DB.QueryRow("SELECT name FROM accounts WHERE id = ?", accountID).Scan(&name)
	require.NoError(t, err)
	assert.Equal(t, "Updated Name", name)

	// Verify audit log
	var count int
	err = ta.DB.QueryRow("SELECT COUNT(*) FROM audit_logs WHERE entity = 'account' AND action = 'update'").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestDeleteAccountHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create account
	ta.PostForm("/api/accounts", map[string]string{
		"name": "To Delete",
		"type": "cash",
	})

	var accountID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "To Delete").Scan(&accountID)

	// Delete via handler
	resp := ta.PostForm("/api/accounts/1/delete", map[string]string{})

	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify soft delete
	var isActive int
	err := ta.DB.QueryRow("SELECT is_active FROM accounts WHERE id = ?", accountID).Scan(&isActive)
	require.NoError(t, err)
	assert.Equal(t, 0, isActive)
}

func TestCreateTransactionHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create accounts first
	ta.PostForm("/api/accounts", map[string]string{
		"name": "Bank Account",
		"type": "bank",
	})
	ta.PostForm("/api/accounts", map[string]string{
		"name": "Cash",
		"type": "cash",
	})

	// Create category
	ta.PostForm("/api/categories", map[string]string{
		"name":  "Test Category",
		"type":  "expense",
		"color": "#ff0000",
	})

	// Get IDs
	var fromID, toID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank Account").Scan(&fromID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&toID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Test Category").Scan(&catID)

	// Create transaction via handler
	resp := ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "500000",
		"description":     "Test transaction",
		"from_account_id": string(rune('0' + fromID)),
		"to_account_id":   string(rune('0' + toID)),
		"category_id":     string(rune('0' + catID)),
	})

	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify transaction created
	var count int
	err := ta.DB.QueryRow("SELECT COUNT(*) FROM transactions WHERE description = ?", "Test transaction").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func TestApproveTransactionHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create accounts and category
	resp := ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	_ = resp
	resp = ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	_ = resp
	resp = ta.PostForm("/api/categories", map[string]string{"name": "Food", "type": "expense", "color": "#00ff00"})
	_ = resp

	// Get account IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Food").Scan(&catID)

	// Create transaction with proper IDs
	resp = ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "100000",
		"description":     "For approval",
		"from_account_id": string(rune('0' + bankID)),
		"to_account_id":   string(rune('0' + cashID)),
		"category_id":     string(rune('0' + catID)),
	})
	_ = resp

	// Get transaction ID
	var txnID int64
	ta.DB.QueryRow("SELECT id FROM transactions WHERE description = ?", "For approval").Scan(&txnID)

	// Get initial balance
	var initialBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE name = ?", "Bank").Scan(&initialBalance)

	// Approve transaction
	resp = ta.PostForm("/api/transactions/1/approve", map[string]string{})

	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify transaction is approved
	var status string
	err := ta.DB.QueryRow("SELECT status FROM transactions WHERE id = ?", txnID).Scan(&status)
	require.NoError(t, err)
	assert.Equal(t, "approved", status)

	// Verify balance was updated (money OUT from bank)
	var newBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE name = ?", "Bank").Scan(&newBalance)
	assert.Equal(t, initialBalance-100000, newBalance)

	// Verify notification created for creator
	var notifCount int
	err = ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE type = ?", "approval_result").Scan(&notifCount)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, notifCount, 1)
}

func TestRejectTransactionHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create account and category
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Office", "type": "expense", "color": "#0000ff"})

	// Get account IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Office").Scan(&catID)

	// Create transaction with proper IDs
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "50000",
		"description":     "For rejection",
		"from_account_id": string(rune('0' + bankID)),
		"to_account_id":   string(rune('0' + cashID)),
		"category_id":     string(rune('0' + catID)),
	})

	// Get transaction and account info
	var txnID, accID int64
	ta.DB.QueryRow("SELECT id FROM transactions WHERE description = ?", "For rejection").Scan(&txnID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&accID)

	// Get initial balance
	var initialBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", accID).Scan(&initialBalance)

	// Reject transaction
	resp := ta.PostForm("/api/transactions/1/reject", map[string]string{
		"reason": "Budget exceeded",
	})

	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify transaction is rejected
	var status, reason string
	err := ta.DB.QueryRow("SELECT status, rejection_reason FROM transactions WHERE id = ?", txnID).Scan(&status, &reason)
	require.NoError(t, err)
	assert.Equal(t, "rejected", status)
	assert.Equal(t, "Budget exceeded", reason)

	// Verify balance NOT changed (transaction was rejected)
	var newBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", accID).Scan(&newBalance)
	assert.Equal(t, initialBalance, newBalance)
}

func TestBudgetHandler(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create category first
	ta.PostForm("/api/categories", map[string]string{
		"name":  "Marketing",
		"type":  "expense",
		"color": "#ff00ff",
	})

	// Create budget via handler
	resp := ta.PostForm("/api/budgets", map[string]string{
		"name":        "Monthly Marketing",
		"amount":      "5000000",
		"category_id": "1",
		"period":      "monthly",
		"start_date":  "2026-03-01",
		"end_date":    "2026-03-31",
	})

	assert.True(t, resp.StatusCode == 200 || resp.StatusCode == 302,
		"Expected 200 or 302, got %d, body: %s", resp.StatusCode, readBody(resp))

	// Verify budget created
	var count int
	err := ta.DB.QueryRow("SELECT COUNT(*) FROM budgets WHERE name = ?", "Monthly Marketing").Scan(&count)
	require.NoError(t, err)
	assert.Equal(t, 1, count)
}

func readBody(resp *http.Response) string {
	if resp.Body == nil {
		return ""
	}
	body, _ := io.ReadAll(resp.Body)
	return strings.TrimSpace(string(body))
}

func intToString(n int64) string {
	if n == 0 {
		return "0"
	}
	result := ""
	for n > 0 {
		result = string(rune('0'+n%10)) + result
		n /= 10
	}
	return result
}

func TestApproveIncomeTransactionIncreasesBalance(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create accounts and category
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Sales", "type": "income", "color": "#00ff00"})

	// Get IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Sales").Scan(&catID)

	// Create income transaction (money coming IN to bank)
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "income",
		"amount":          "500000",
		"description":     "Sales revenue",
		"from_account_id": intToString(cashID),
		"to_account_id":   intToString(bankID),
		"category_id":     intToString(catID),
	})

	// Get initial balance of bank (destination account)
	var initialBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", bankID).Scan(&initialBalance)

	// Approve transaction
	ta.PostForm("/api/transactions/1/approve", map[string]string{})

	// Verify: balance should INCREASE (money comes IN to bank)
	var newBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", bankID).Scan(&newBalance)
	assert.Equal(t, initialBalance+500000, newBalance, "Income should increase destination account balance")

	// Verify transaction status
	var status string
	ta.DB.QueryRow("SELECT status FROM transactions WHERE id = 1").Scan(&status)
	assert.Equal(t, "approved", status)
}

func TestApproveTransferTransactionMovesMoney(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create two accounts with initial balances
	ta.PostForm("/api/accounts", map[string]string{"name": "Account A", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Account B", "type": "cash"})

	// Get IDs
	var accAID, accBID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Account A").Scan(&accAID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Account B").Scan(&accBID)

	// Set initial balances
	ta.DB.Exec("UPDATE accounts SET balance = 1000000 WHERE id = ?", accAID)
	ta.DB.Exec("UPDATE accounts SET balance = 0 WHERE id = ?", accBID)

	// Get initial balances
	var initialBalanceA, initialBalanceB float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", accAID).Scan(&initialBalanceA)
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", accBID).Scan(&initialBalanceB)

	// Create transfer transaction (from A to B)
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "transfer",
		"amount":          "300000",
		"description":     "Transfer to B",
		"from_account_id": intToString(accAID),
		"to_account_id":   intToString(accBID),
	})

	// Approve transaction
	ta.PostForm("/api/transactions/1/approve", map[string]string{})

	// Verify: Account A decreases, Account B increases
	var newBalanceA, newBalanceB float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", accAID).Scan(&newBalanceA)
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", accBID).Scan(&newBalanceB)

	assert.Equal(t, initialBalanceA-300000, newBalanceA, "Transfer should decrease source account")
	assert.Equal(t, initialBalanceB+300000, newBalanceB, "Transfer should increase destination account")
}

func TestApproveExpenseTransactionDecreasesBalance(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create account with initial balance
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Supplies", "type": "expense", "color": "#ff0000"})

	// Get IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Supplies").Scan(&catID)

	// Set initial balance
	ta.DB.Exec("UPDATE accounts SET balance = 500000 WHERE id = ?", bankID)

	// Create expense transaction
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "100000",
		"description":     "Office supplies",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})

	// Get initial balance
	var initialBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", bankID).Scan(&initialBalance)

	// Approve transaction
	ta.PostForm("/api/transactions/1/approve", map[string]string{})

	// Verify: balance should DECREASE
	var newBalance float64
	ta.DB.QueryRow("SELECT balance FROM accounts WHERE id = ?", bankID).Scan(&newBalance)
	assert.Equal(t, initialBalance-100000, newBalance, "Expense should decrease source account balance")
}

func TestNotificationOnTransactionApproved(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create accounts and category
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Food", "type": "expense", "color": "#00ff00"})

	// Get IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Food").Scan(&catID)

	// Create transaction
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "100000",
		"description":     "Test approval notification",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})

	// Get initial notification count
	var initialNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications").Scan(&initialNotifCount)

	// Approve transaction
	ta.PostForm("/api/transactions/1/approve", map[string]string{})

	// Verify notification was created for approval_result
	var notifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE type = ?", "approval_result").Scan(&notifCount)
	assert.Greater(t, notifCount, 0, "Should create notification on transaction approved")

	// Verify notification content
	var title, message string
	ta.DB.QueryRow("SELECT title, message FROM notifications WHERE type = ? ORDER BY id DESC LIMIT 1", "approval_result").Scan(&title, &message)
	assert.Contains(t, title, "Approved", "Notification title should mention approval")
}

func TestNotificationOnTransactionRejected(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create accounts and category
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Office", "type": "expense", "color": "#0000ff"})

	// Get IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Office").Scan(&catID)

	// Create transaction
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "50000",
		"description":     "Test rejection notification",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})

	// Reject transaction
	ta.PostForm("/api/transactions/1/reject", map[string]string{
		"reason": "Budget exceeded",
	})

	// Verify notification was created for rejection
	var notifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE type = ?", "approval_result").Scan(&notifCount)
	assert.Greater(t, notifCount, 0, "Should create notification on transaction rejected")

	// Verify notification content mentions rejection
	var title, message string
	ta.DB.QueryRow("SELECT title, message FROM notifications WHERE type = ? ORDER BY id DESC LIMIT 1", "approval_result").Scan(&title, &message)
	assert.Contains(t, title, "Rejected", "Notification title should mention rejection")
}

func TestNotificationOnBudgetExceeded(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create accounts and category via API (as super_admin)
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Marketing", "type": "expense", "color": "#ff00ff"})

	// Get IDs
	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Marketing").Scan(&catID)

	// Set bank balance high enough
	ta.DB.Exec("UPDATE accounts SET balance = 5000000 WHERE id = ?", bankID)

	// Create budget with low amount
	ta.PostForm("/api/budgets", map[string]string{
		"name":        "Small Budget",
		"amount":      "100000",
		"category_id": intToString(catID),
		"period":      "monthly",
		"start_date":  "2026-03-01",
		"end_date":    "2026-03-31",
	})

	// Create an expense transaction that will exceed the budget when approved
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "150000",
		"description":     "Big expense",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})

	// Approve transaction - this triggers updateBudgetSpent -> NotifyBudgetExceeded
	ta.PostForm("/api/transactions/1/approve", map[string]string{})

	// Verify budget alert notification was created
	var notifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE type = ?", "budget_alert").Scan(&notifCount)
	assert.Greater(t, notifCount, 0, "Should create budget exceeded notification via approval handler")
}

func TestNotificationBudgetAlert_RespectsPermission(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create a dev user (no /budgets view) and an admin user (has /budgets view)
	devUser, err := testutil.CreateUser(ta.DB, "dev@test.com", "Dev User", "dev", ta.TestUser.CompanyID)
	require.NoError(t, err)
	adminUser, err := testutil.CreateUser(ta.DB, "admin@test.com", "Admin User", "admin", ta.TestUser.CompanyID)
	require.NoError(t, err)

	// Setup: accounts, category, budget via API
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Marketing", "type": "expense", "color": "#ff00ff"})

	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Marketing").Scan(&catID)

	ta.DB.Exec("UPDATE accounts SET balance = 5000000 WHERE id = ?", bankID)

	ta.PostForm("/api/budgets", map[string]string{
		"name":        "Small Budget",
		"amount":      "100000",
		"category_id": intToString(catID),
		"period":      "monthly",
		"start_date":  "2026-03-01",
		"end_date":    "2026-03-31",
	})

	// Create and approve expense that exceeds budget (triggers NotifyBudgetExceeded via handler)
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "150000",
		"description":     "Big expense",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})
	ta.PostForm("/api/transactions/1/approve", map[string]string{})

	// Dev should NOT get budget_alert (no /budgets view permission)
	var devNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", devUser.ID, "budget_alert").Scan(&devNotifCount)
	assert.Equal(t, 0, devNotifCount, "Dev should NOT receive budget alert")

	// Admin should get budget_alert (has /budgets view permission)
	var adminNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", adminUser.ID, "budget_alert").Scan(&adminNotifCount)
	assert.Equal(t, 1, adminNotifCount, "Admin should receive budget alert")
}

func TestNotificationTransactionCreated_OnlyApprovers(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create a dev user (no /approvals update) and a manager user (has /approvals update)
	devUser, err := testutil.CreateUser(ta.DB, "dev@test.com", "Dev User", "dev", ta.TestUser.CompanyID)
	require.NoError(t, err)
	managerUser, err := testutil.CreateUser(ta.DB, "manager@test.com", "Manager User", "manager", ta.TestUser.CompanyID)
	require.NoError(t, err)

	// Setup accounts and category via API
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Food", "type": "expense", "color": "#00ff00"})

	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Food").Scan(&catID)

	// Create transaction via API - this triggers NotifyTransactionCreated in the handler
	ta.PostForm("/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "500000",
		"description":     "Test notification routing",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})

	// Dev should NOT get transaction_created (no /approvals update permission)
	var devNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", devUser.ID, "transaction_created").Scan(&devNotifCount)
	assert.Equal(t, 0, devNotifCount, "Dev should NOT receive transaction_created notification")

	// Manager should get transaction_created (has /approvals update permission)
	var managerNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", managerUser.ID, "transaction_created").Scan(&managerNotifCount)
	assert.Equal(t, 1, managerNotifCount, "Manager should receive transaction_created notification")
}

func TestNotificationApprovalResult_RespectsTransactionViewPermission(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create a dev user (no /transactions view) who creates the transaction
	// and an admin user (has /transactions view) who also creates one
	devUser, err := testutil.CreateUser(ta.DB, "dev@test.com", "Dev User", "dev", ta.TestUser.CompanyID)
	require.NoError(t, err)
	adminUser, err := testutil.CreateUser(ta.DB, "admin@test.com", "Admin User", "admin", ta.TestUser.CompanyID)
	require.NoError(t, err)

	// Setup accounts and category via API
	ta.PostForm("/api/accounts", map[string]string{"name": "Bank", "type": "bank"})
	ta.PostForm("/api/accounts", map[string]string{"name": "Cash", "type": "cash"})
	ta.PostForm("/api/categories", map[string]string{"name": "Food", "type": "expense", "color": "#00ff00"})

	var bankID, cashID, catID int64
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Bank").Scan(&bankID)
	ta.DB.QueryRow("SELECT id FROM accounts WHERE name = ?", "Cash").Scan(&cashID)
	ta.DB.QueryRow("SELECT id FROM categories WHERE name = ?", "Food").Scan(&catID)

	ta.DB.Exec("UPDATE accounts SET balance = 5000000 WHERE id = ?", bankID)

	// Dev creates a transaction (insert directly since dev role can't POST /api/transactions)
	ta.DB.Exec(`
		INSERT INTO transactions (type, amount, currency, description, from_account_id, to_account_id, category_id,
			status, created_by_id, created_by_name, company_id, transaction_date, created_at, updated_at)
		VALUES ('expense', 100000, 'VND', 'Dev transaction', ?, ?, ?, 'pending', ?, 'Dev User', ?, datetime('now'), datetime('now'), datetime('now'))
	`, bankID, cashID, catID, devUser.ID, ta.TestUser.CompanyID)

	var devTxnID int64
	ta.DB.QueryRow("SELECT id FROM transactions WHERE created_by_id = ?", devUser.ID).Scan(&devTxnID)

	// Admin creates a transaction via API
	ta.PostFormAs(adminUser, "/api/transactions", map[string]string{
		"type":            "expense",
		"amount":          "200000",
		"description":     "Admin transaction",
		"from_account_id": intToString(bankID),
		"to_account_id":   intToString(cashID),
		"category_id":     intToString(catID),
	})

	var adminTxnID int64
	ta.DB.QueryRow("SELECT id FROM transactions WHERE created_by_id = ?", adminUser.ID).Scan(&adminTxnID)

	// Super admin approves dev's transaction via API (triggers NotifyTransactionApproved)
	ta.PostForm("/api/transactions/"+intToString(devTxnID)+"/approve", map[string]string{})

	// Dev should NOT receive approval_result (no /transactions view permission)
	var devNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", devUser.ID, "approval_result").Scan(&devNotifCount)
	assert.Equal(t, 0, devNotifCount, "Dev should NOT receive approval_result notification")

	// Super admin approves admin's transaction via API
	ta.PostForm("/api/transactions/"+intToString(adminTxnID)+"/approve", map[string]string{})

	// Admin should receive approval_result (has /transactions view permission)
	var adminNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", adminUser.ID, "approval_result").Scan(&adminNotifCount)
	assert.Equal(t, 1, adminNotifCount, "Admin should receive approval_result notification")
}

func TestNotificationDailyReport_RespectsPermission(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create users: dev (no /reports view) and admin (has /reports view)
	devUser, err := testutil.CreateUser(ta.DB, "dev@test.com", "Dev User", "dev", ta.TestUser.CompanyID)
	require.NoError(t, err)
	adminUser, err := testutil.CreateUser(ta.DB, "admin@test.com", "Admin User", "admin", ta.TestUser.CompanyID)
	require.NoError(t, err)
	managerUser, err := testutil.CreateUser(ta.DB, "manager@test.com", "Manager User", "manager", ta.TestUser.CompanyID)
	require.NoError(t, err)

	// Create cron service and trigger daily report generation
	notificationSvc := notification.NewService(ta.DB)
	cronSvc, err := cron.NewService(ta.DB, notificationSvc)
	require.NoError(t, err)

	// Run daily report now - this triggers NotifyDailyReportReady via cron handler
	cronSvc.RunDailyReportNow()

	// Dev should NOT get daily_report (no /reports view permission)
	var devNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", devUser.ID, "daily_report").Scan(&devNotifCount)
	assert.Equal(t, 0, devNotifCount, "Dev should NOT receive daily_report notification")

	// Admin should get daily_report (has /reports view permission)
	var adminNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", adminUser.ID, "daily_report").Scan(&adminNotifCount)
	assert.Equal(t, 1, adminNotifCount, "Admin should receive daily_report notification")

	// Manager should get daily_report (has /reports view permission)
	var managerNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", managerUser.ID, "daily_report").Scan(&managerNotifCount)
	assert.Equal(t, 1, managerNotifCount, "Manager should receive daily_report notification")

	// Super admin (ta.TestUser) should also get daily_report
	var superAdminNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", ta.TestUser.ID, "daily_report").Scan(&superAdminNotifCount)
	assert.Equal(t, 1, superAdminNotifCount, "Super admin should receive daily_report notification")
}

func TestNotificationDailyReport_AllRolesWithReportsView(t *testing.T) {
	ta := testutil.SetupTestApp(t)
	defer ta.Teardown(t)

	// Create users with various roles that have /reports view
	ceoUser, err := testutil.CreateUser(ta.DB, "ceo@test.com", "CEO User", "ceo", ta.TestUser.CompanyID)
	require.NoError(t, err)

	// Create users with roles that don't have /reports view
	devUser, err := testutil.CreateUser(ta.DB, "dev2@test.com", "Dev User 2", "dev", ta.TestUser.CompanyID)
	require.NoError(t, err)

	// Trigger daily report via cron
	notificationSvc := notification.NewService(ta.DB)
	cronSvc, err := cron.NewService(ta.DB, notificationSvc)
	require.NoError(t, err)
	cronSvc.RunDailyReportNow()

	// Roles WITH /reports view should get notification: super_admin, admin, manager, ceo
	// Check CEO gets notification
	var ceoNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", ceoUser.ID, "daily_report").Scan(&ceoNotifCount)
	assert.Equal(t, 1, ceoNotifCount, "CEO should receive daily_report notification (has /reports view)")

	// Roles WITHOUT /reports view should NOT get notification: dev
	var devNotifCount int
	ta.DB.QueryRow("SELECT COUNT(*) FROM notifications WHERE user_id = ? AND type = ?", devUser.ID, "daily_report").Scan(&devNotifCount)
	assert.Equal(t, 0, devNotifCount, "Dev should NOT receive daily_report notification (no /reports view)")
}
