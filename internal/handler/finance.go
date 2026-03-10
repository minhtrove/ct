package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/models"
)

// logAudit creates an audit log entry
func logAudit(c *fiber.Ctx, action models.AuditAction, entity models.AuditEntity, entityID int64, user *models.User, changes map[string]interface{}) {
	database := GetDB()

	var changesJSON string
	if changes != nil {
		if b, err := json.Marshal(changes); err == nil {
			changesJSON = string(b)
		}
	}

	log := models.NewAuditLog(action, entity, entityID, user.ID, user.CompanyID, user.Name, user.Email)
	log.WithIPAddress(c.IP())
	log.WithUserAgent(c.Get("User-Agent"))
	if changesJSON != "" {
		log.WithChanges(changesJSON)
	}

	database.Exec(`
		INSERT INTO audit_logs (action, entity, entity_id, user_id, user_name, user_email, company_id, changes, ip_address, user_agent, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, log.Action, log.Entity, log.EntityID, log.UserID, log.UserName, log.UserEmail, log.CompanyID, log.Changes, log.IPAddress, log.UserAgent, log.CreatedAt)
}

// getUserFromSession fetches the user from the session
func getUserFromSession(c *fiber.Ctx) (*models.User, error) {
	userID, err := GetSession(c)
	if err != nil {
		return nil, err
	}

	database := GetDB()
	var user models.User
	var emailVerified int
	var verifyExpiresAt, lastEmailSentAt, resetExpiresAt, lastLoginAt sql.NullTime

	err = database.QueryRow(`
		SELECT id, email, password_hash, name, role, COALESCE(company_id, 0), COALESCE(avatar_file_id, 0),
			   email_verified, verify_token, verify_expires_at, last_email_sent_at,
			   reset_token, reset_expires_at, last_login_at, created_at, updated_at
		FROM users WHERE id = ?
	`, userID).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.Role, &user.CompanyID, &user.AvatarFileID,
		&emailVerified, &user.VerifyToken, &verifyExpiresAt, &lastEmailSentAt,
		&user.ResetToken, &resetExpiresAt, &lastLoginAt, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	user.EmailVerified = emailVerified == 1
	if verifyExpiresAt.Valid {
		user.VerifyExpiresAt = verifyExpiresAt.Time
	}
	if lastEmailSentAt.Valid {
		user.LastEmailSentAt = lastEmailSentAt.Time
	}
	if resetExpiresAt.Valid {
		user.ResetExpiresAt = resetExpiresAt.Time
	}
	if lastLoginAt.Valid {
		user.LastLoginAt = lastLoginAt.Time
	}

	return &user, nil
}

// CreateAccount handles POST /api/accounts
func CreateAccount(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Unauthorized")
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	// Parse form data
	name := c.FormValue("name")
	accountType := c.FormValue("type")
	accountNumber := c.FormValue("account_number")
	description := c.FormValue("description")

	if name == "" || accountType == "" {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "Name and type are required")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Name and type are required"})
	}

	// Create account (currency is always VND)
	// Use COALESCE to handle NULL company_id - default to 1 for single-company app
	now := time.Now()
	database := GetDB()
	companyID := user.CompanyID
	if companyID == 0 {
		companyID = 1 // Default company for single-company app
	}

	result, err := database.Exec(`
		INSERT INTO accounts (name, type, currency, account_number, description, balance, company_id, is_active, created_at, updated_at)
		VALUES (?, ?, 'VND', ?, ?, 0, ?, 1, ?, ?)
	`, name, accountType, accountNumber, description, companyID, now, now)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Failed to create account")
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create account"})
	}

	accountID, _ := result.LastInsertId()

	// Audit log
	logAudit(c, models.AuditActionCreate, models.AuditEntityAccount, accountID, user, map[string]interface{}{
		"name": name,
		"type": accountType,
	})

	// Return toast for HTMX or redirect for regular requests
	return RespondWithToastOrRedirect(c, "/accounts", true, "Success", "Account created successfully")
}

// CreateCategory handles POST /api/categories
func CreateCategory(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Unauthorized")
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	// Parse form data
	name := c.FormValue("name")
	categoryType := c.FormValue("type")
	color := c.FormValue("color")

	if name == "" || categoryType == "" {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "Name and type are required")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Name and type are required"})
	}

	if color == "" {
		color = "#6366f1" // Default indigo
	}

	// Create category
	now := time.Now()
	database := GetDB()

	result, err := database.Exec(`
		INSERT INTO categories (name, type, color, company_id, is_active, created_at, updated_at)
		VALUES (?, ?, ?, ?, 1, ?, ?)
	`, name, categoryType, color, user.CompanyID, now, now)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Failed to create category")
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create category"})
	}

	categoryID, _ := result.LastInsertId()

	// Audit log
	logAudit(c, models.AuditActionCreate, models.AuditEntityCategory, categoryID, user, map[string]interface{}{
		"name":  name,
		"type":  categoryType,
		"color": color,
	})

	// Return toast for HTMX or redirect for regular requests
	return RespondWithToastOrRedirect(c, "/categories", true, "Success", "Category created successfully")
}

// CreateBudget handles POST /api/budgets
func CreateBudget(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Unauthorized")
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	// Parse form data
	name := c.FormValue("name")
	categoryID := c.FormValue("category_id")
	amountStr := c.FormValue("amount")
	period := c.FormValue("period")

	if name == "" || categoryID == "" || amountStr == "" || period == "" {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "All fields are required")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "All fields are required"})
	}

	catID, err := strconv.ParseInt(categoryID, 10, 64)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "Invalid category ID")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid category ID"})
	}

	var amount float64
	_, err = parseFloat(amountStr, &amount)
	if err != nil || amount <= 0 {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "Invalid amount")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid amount"})
	}

	// Get period dates
	now := time.Now()
	startDate, endDate := models.GetBudgetPeriodDates(models.BudgetPeriod(period), now)

	// Create budget
	database := GetDB()
	result, err := database.Exec(`
		INSERT INTO budgets (name, category_id, amount, spent, currency, period, start_date, end_date, company_id, is_active, created_at, updated_at)
		VALUES (?, ?, ?, 0, 'VND', ?, ?, ?, ?, 1, ?, ?)
	`, name, catID, amount, period, startDate, endDate, user.CompanyID, now, now)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Failed to create budget")
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create budget"})
	}

	budgetID, _ := result.LastInsertId()

	// Audit log
	logAudit(c, models.AuditActionCreate, models.AuditEntityBudget, budgetID, user, map[string]interface{}{
		"name":        name,
		"category_id": categoryID,
		"amount":      amount,
		"period":      period,
	})

	// Return toast for HTMX or redirect for regular requests
	return RespondWithToastOrRedirect(c, "/budgets", true, "Success", "Budget created successfully")
}

// CreateTransaction handles POST /api/transactions
func CreateTransaction(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Unauthorized")
		}
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	// Parse form data
	txnType := c.FormValue("type")
	amountStr := c.FormValue("amount")
	description := c.FormValue("description")
	fromAccountID := c.FormValue("from_account_id")
	toAccountID := c.FormValue("to_account_id")
	categoryID := c.FormValue("category_id")

	if txnType == "" || amountStr == "" {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "Type and amount are required")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Type and amount are required"})
	}

	var amount float64
	_, err = parseFloat(amountStr, &amount)
	if err != nil || amount <= 0 {
		if IsHTMXRequest(c) {
			return ToastError(c, "Validation Error", "Invalid amount")
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid amount"})
	}

	// Parse optional IDs
	var fromAccID, toAccID, catID sql.NullInt64
	if fromAccountID != "" {
		if id, err := strconv.ParseInt(fromAccountID, 10, 64); err == nil {
			fromAccID = sql.NullInt64{Int64: id, Valid: true}
		}
	}
	if toAccountID != "" {
		if id, err := strconv.ParseInt(toAccountID, 10, 64); err == nil {
			toAccID = sql.NullInt64{Int64: id, Valid: true}
		}
	}
	if categoryID != "" {
		if id, err := strconv.ParseInt(categoryID, 10, 64); err == nil {
			catID = sql.NullInt64{Int64: id, Valid: true}
		}
	}

	// Create transaction
	now := time.Now()
	database := GetDB()

	result, err := database.Exec(`
		INSERT INTO transactions (type, amount, currency, description, from_account_id, to_account_id, category_id, 
			status, created_by_id, created_by_name, company_id, transaction_date, created_at, updated_at)
		VALUES (?, ?, 'VND', ?, ?, ?, ?, 'pending', ?, ?, ?, ?, ?, ?)
	`, txnType, amount, description, fromAccID, toAccID, catID, user.ID, user.Name, user.CompanyID, now, now, now)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Failed to create transaction")
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to create transaction"})
	}

	txnID, _ := result.LastInsertId()

	// Audit log
	logAudit(c, models.AuditActionCreate, models.AuditEntityTransaction, txnID, user, map[string]interface{}{
		"type":        txnType,
		"amount":      amount,
		"description": description,
	})

	// Send notification to managers/approvers about new transaction
	if svc := GetNotificationService(); svc != nil {
		link := fmt.Sprintf("/transactions?id=%d", txnID)
		svc.NotifyTransactionCreated(user.CompanyID, user.Name, txnType, amount, link)
	}

	// Return toast for HTMX or redirect for regular requests
	return RespondWithToastOrRedirect(c, "/transactions", true, "Success", "Transaction created successfully")
}

// Helper function to parse float
func parseFloat(s string, f *float64) (bool, error) {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return false, err
	}
	*f = v
	return true, nil
}

// ApproveTransaction handles POST /api/transactions/:id/approve
func ApproveTransaction(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	txnID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/approvals", false, "Error", "Invalid transaction ID")
	}

	database := GetDB()

	// Get transaction
	var txn models.Transaction
	var fromAccID, toAccID, catID, approvedByID sql.NullInt64
	var approvedAt sql.NullTime

	err = database.QueryRow(`
		SELECT id, type, amount, currency, description, from_account_id, to_account_id, category_id,
			   status, created_by_id, created_by_name, approved_by_id, rejection_reason, company_id,
			   transaction_date, approved_at, created_at, updated_at
		FROM transactions WHERE id = ?
	`, txnID).Scan(
		&txn.ID, &txn.Type, &txn.Amount, &txn.Currency, &txn.Description, &fromAccID, &toAccID, &catID,
		&txn.Status, &txn.CreatedByID, &txn.CreatedByName, &approvedByID, &txn.RejectionReason, &txn.CompanyID,
		&txn.TransactionDate, &approvedAt, &txn.CreatedAt, &txn.UpdatedAt,
	)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/approvals", false, "Error", "Transaction not found")
	}

	if fromAccID.Valid {
		txn.FromAccountID = fromAccID.Int64
	}
	if toAccID.Valid {
		txn.ToAccountID = toAccID.Int64
	}
	if catID.Valid {
		txn.CategoryID = catID.Int64
	}

	// Update status
	now := time.Now()
	_, err = database.Exec(`
		UPDATE transactions 
		SET status = ?, approved_by_id = ?, approved_at = ?, updated_at = ?
		WHERE id = ?
	`, models.TransactionStatusApproved, user.ID, now, now, txnID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/approvals", false, "Error", "Failed to approve transaction")
	}

	// Update account balances
	updateAccountBalance(c, &txn)

	// Update budget spent if this is an expense with a category
	if txn.Type == models.TransactionTypeExpense && txn.CategoryID != 0 {
		updateBudgetSpent(c, txn.CategoryID, txn.Amount)
	}

	// Audit log
	logAudit(c, models.AuditActionApprove, models.AuditEntityTransaction, txnID, user, map[string]interface{}{
		"amount": txn.Amount,
		"type":   string(txn.Type),
	})

	// Send notification to transaction creator about approval
	if svc := GetNotificationService(); svc != nil {
		// Get creator's role for notification policy check
		var creatorRole string
		database.QueryRow(`SELECT role FROM users WHERE id = ?`, txn.CreatedByID).Scan(&creatorRole)

		link := fmt.Sprintf("/transactions?id=%d", txnID)
		svc.NotifyTransactionApproved(txn.CreatedByID, txn.CompanyID, creatorRole, user.Name, string(txn.Type), txn.Amount, link)
	}

	return RespondWithToastOrRedirect(c, "/approvals", true, "Success", "Transaction approved")
}

// RejectTransaction handles POST /api/transactions/:id/reject
func RejectTransaction(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	txnID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/approvals", false, "Error", "Invalid transaction ID")
	}

	reason := c.FormValue("reason")

	database := GetDB()

	// Get transaction details for audit log and notification
	var txn models.Transaction
	err = database.QueryRow(`
		SELECT id, type, amount, created_by_id, company_id 
		FROM transactions WHERE id = ?
	`, txnID).Scan(&txn.ID, &txn.Type, &txn.Amount, &txn.CreatedByID, &txn.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/approvals", false, "Error", "Transaction not found")
	}

	// Update status
	now := time.Now()
	_, err = database.Exec(`
		UPDATE transactions 
		SET status = ?, rejection_reason = ?, approved_by_id = ?, approved_at = ?, updated_at = ?
		WHERE id = ?
	`, models.TransactionStatusRejected, reason, user.ID, now, now, txnID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/approvals", false, "Error", "Failed to reject transaction")
	}

	// Audit log
	logAudit(c, models.AuditActionReject, models.AuditEntityTransaction, txnID, user, map[string]interface{}{
		"amount": txn.Amount,
		"reason": reason,
	})

	// Send notification to transaction creator about rejection
	if svc := GetNotificationService(); svc != nil {
		// Get creator's role for notification policy check
		var creatorRole string
		database.QueryRow(`SELECT role FROM users WHERE id = ?`, txn.CreatedByID).Scan(&creatorRole)

		link := fmt.Sprintf("/transactions?id=%d", txnID)
		svc.NotifyTransactionRejected(txn.CreatedByID, txn.CompanyID, creatorRole, user.Name, string(txn.Type), txn.Amount, reason, link)
	}

	return RespondWithToastOrRedirect(c, "/approvals", true, "Success", "Transaction rejected")
}

// UpdateUserRole handles POST /api/users/:id/role
func UpdateUserRole(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	// Check permission to update user roles using Casbin
	if !authz.CanAccess(user.Role, authz.ResourceTeam, authz.ActionUpdate) {
		return RespondWithToastOrRedirect(c, "/team", false, "Error", "Permission denied")
	}

	targetUserID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/team", false, "Error", "Invalid user ID")
	}

	newRole := c.FormValue("role")
	if newRole == "" {
		return RespondWithToastOrRedirect(c, "/team", false, "Error", "Role is required")
	}

	database := GetDB()

	// Get old role value first
	var oldRole string
	var targetUserName string
	err = database.QueryRow(`SELECT role, name FROM users WHERE id = ?`, targetUserID).Scan(&oldRole, &targetUserName)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/team", false, "Error", "User not found")
	}

	// Update role
	_, err = database.Exec(`
		UPDATE users SET role = ?, updated_at = ? WHERE id = ?
	`, newRole, time.Now(), targetUserID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/team", false, "Error", "Failed to update role")
	}

	// Audit log with old and new values
	logAudit(c, models.AuditActionUpdate, models.AuditEntityUser, targetUserID, user, map[string]interface{}{
		"field":     "role",
		"old_value": oldRole,
		"new_value": newRole,
		"user_name": targetUserName,
	})

	return RespondWithToastOrRedirect(c, "/team", true, "Success", "Role updated successfully")
}

// UpdateAccount handles PUT /api/accounts/:id
func UpdateAccount(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	accountID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/accounts", false, "Error", "Invalid account ID")
	}

	name := c.FormValue("name")
	accountType := c.FormValue("type")

	database := GetDB()

	// Get old values for audit log
	var oldName, oldType string
	database.QueryRow(`SELECT name, type FROM accounts WHERE id = ? AND company_id = ?`, accountID, user.CompanyID).Scan(&oldName, &oldType)

	_, err = database.Exec(`
		UPDATE accounts SET name = ?, type = ?, updated_at = ?
		WHERE id = ? AND company_id = ?
	`, name, accountType, time.Now(), accountID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/accounts", false, "Error", "Failed to update account")
	}

	// Build changes list for audit log
	var auditChanges []map[string]interface{}
	if oldName != name {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "name", "old": oldName, "new": name})
	}
	if oldType != accountType {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "type", "old": oldType, "new": accountType})
	}
	logAudit(c, models.AuditActionUpdate, models.AuditEntityAccount, accountID, user, map[string]interface{}{
		"changes": auditChanges,
	})

	return RespondWithToastOrRedirect(c, "/accounts", true, "Success", "Account updated successfully")
}

// DeleteAccount handles DELETE /api/accounts/:id
func DeleteAccount(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	accountID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/accounts", false, "Error", "Invalid account ID")
	}

	database := GetDB()
	_, err = database.Exec(`
		UPDATE accounts SET is_active = 0, updated_at = ?
		WHERE id = ? AND company_id = ?
	`, time.Now(), accountID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/accounts", false, "Error", "Failed to delete account")
	}

	logAudit(c, models.AuditActionDelete, models.AuditEntityAccount, accountID, user, nil)

	return RespondWithToastOrRedirect(c, "/accounts", true, "Success", "Account deleted successfully")
}

// UpdateCategory handles PUT /api/categories/:id
func UpdateCategory(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	categoryID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/categories", false, "Error", "Invalid category ID")
	}

	name := c.FormValue("name")
	catType := c.FormValue("type")
	color := c.FormValue("color")

	database := GetDB()

	// Get old values for audit log
	var oldName, oldType, oldColor string
	database.QueryRow(`SELECT name, type, color FROM categories WHERE id = ? AND company_id = ?`, categoryID, user.CompanyID).Scan(&oldName, &oldType, &oldColor)

	_, err = database.Exec(`
		UPDATE categories SET name = ?, type = ?, color = ?, updated_at = ?
		WHERE id = ? AND company_id = ?
	`, name, catType, color, time.Now(), categoryID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/categories", false, "Error", "Failed to update category")
	}

	// Build changes list for audit log
	var auditChanges []map[string]interface{}
	if oldName != name {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "name", "old": oldName, "new": name})
	}
	if oldType != catType {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "type", "old": oldType, "new": catType})
	}
	if oldColor != color {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "color", "old": oldColor, "new": color})
	}
	logAudit(c, models.AuditActionUpdate, models.AuditEntityCategory, categoryID, user, map[string]interface{}{
		"changes": auditChanges,
	})

	return RespondWithToastOrRedirect(c, "/categories", true, "Success", "Category updated successfully")
}

// DeleteCategory handles DELETE /api/categories/:id
func DeleteCategory(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	categoryID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/categories", false, "Error", "Invalid category ID")
	}

	database := GetDB()
	_, err = database.Exec(`
		UPDATE categories SET is_active = 0, updated_at = ?
		WHERE id = ? AND company_id = ?
	`, time.Now(), categoryID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/categories", false, "Error", "Failed to delete category")
	}

	logAudit(c, models.AuditActionDelete, models.AuditEntityCategory, categoryID, user, nil)

	return RespondWithToastOrRedirect(c, "/categories", true, "Success", "Category deleted successfully")
}

// UpdateBudget handles PUT /api/budgets/:id
func UpdateBudget(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	budgetID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/budgets", false, "Error", "Invalid budget ID")
	}

	name := c.FormValue("name")
	var amount float64
	parseFloat(c.FormValue("amount"), &amount)

	database := GetDB()

	// Get old values for audit log
	var oldName string
	var oldAmount float64
	database.QueryRow(`SELECT name, amount FROM budgets WHERE id = ? AND company_id = ?`, budgetID, user.CompanyID).Scan(&oldName, &oldAmount)

	_, err = database.Exec(`
		UPDATE budgets SET name = ?, amount = ?, updated_at = ?
		WHERE id = ? AND company_id = ?
	`, name, amount, time.Now(), budgetID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/budgets", false, "Error", "Failed to update budget")
	}

	// Build changes list for audit log
	var auditChanges []map[string]interface{}
	if oldName != name {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "name", "old": oldName, "new": name})
	}
	if oldAmount != amount {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "amount", "old": fmt.Sprintf("%.0f", oldAmount), "new": fmt.Sprintf("%.0f", amount)})
	}
	logAudit(c, models.AuditActionUpdate, models.AuditEntityBudget, budgetID, user, map[string]interface{}{
		"changes": auditChanges,
	})

	return RespondWithToastOrRedirect(c, "/budgets", true, "Success", "Budget updated successfully")
}

// DeleteBudget handles DELETE /api/budgets/:id
func DeleteBudget(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	budgetID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/budgets", false, "Error", "Invalid budget ID")
	}

	database := GetDB()
	_, err = database.Exec(`
		UPDATE budgets SET is_active = 0, updated_at = ?
		WHERE id = ? AND company_id = ?
	`, time.Now(), budgetID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/budgets", false, "Error", "Failed to delete budget")
	}

	logAudit(c, models.AuditActionDelete, models.AuditEntityBudget, budgetID, user, nil)

	return RespondWithToastOrRedirect(c, "/budgets", true, "Success", "Budget deleted successfully")
}

// UpdateTransaction handles PUT /api/transactions/:id
func UpdateTransaction(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	txnID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/transactions", false, "Error", "Invalid transaction ID")
	}

	description := c.FormValue("description")
	var amount float64
	parseFloat(c.FormValue("amount"), &amount)

	// Parse transaction date
	var txnDate sql.NullTime
	if dateStr := c.FormValue("transaction_date"); dateStr != "" {
		if parsed, err := time.Parse("2006-01-02", dateStr); err == nil {
			txnDate = sql.NullTime{Time: parsed, Valid: true}
		}
	}

	database := GetDB()
	now := time.Now()

	// Get old values for audit log
	var oldDescription string
	var oldAmount float64
	database.QueryRow(`SELECT description, amount FROM transactions WHERE id = ? AND company_id = ?`, txnID, user.CompanyID).Scan(&oldDescription, &oldAmount)

	if txnDate.Valid {
		_, err = database.Exec(`
			UPDATE transactions SET description = ?, amount = ?, transaction_date = ?, updated_at = ?
			WHERE id = ? AND company_id = ?
		`, description, amount, txnDate.Time, now, txnID, user.CompanyID)
	} else {
		_, err = database.Exec(`
			UPDATE transactions SET description = ?, amount = ?, updated_at = ?
			WHERE id = ? AND company_id = ?
		`, description, amount, now, txnID, user.CompanyID)
	}
	if err != nil {
		return RespondWithToastOrRedirect(c, "/transactions", false, "Error", "Failed to update transaction")
	}

	// Build changes list for audit log
	var auditChanges []map[string]interface{}
	if oldDescription != description {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "description", "old": oldDescription, "new": description})
	}
	if oldAmount != amount {
		auditChanges = append(auditChanges, map[string]interface{}{"field": "amount", "old": fmt.Sprintf("%.0f", oldAmount), "new": fmt.Sprintf("%.0f", amount)})
	}
	logAudit(c, models.AuditActionUpdate, models.AuditEntityTransaction, txnID, user, map[string]interface{}{
		"changes": auditChanges,
	})

	return RespondWithToastOrRedirect(c, "/transactions", true, "Success", "Transaction updated successfully")
}

// DeleteTransaction handles DELETE /api/transactions/:id
func DeleteTransaction(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		if IsHTMXRequest(c) {
			return ToastError(c, "Error", "Please sign in to continue")
		}
		return c.Redirect("/signin")
	}

	txnID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/transactions", false, "Error", "Invalid transaction ID")
	}

	database := GetDB()
	_, err = database.Exec(`DELETE FROM transactions WHERE id = ? AND company_id = ?`, txnID, user.CompanyID)
	if err != nil {
		return RespondWithToastOrRedirect(c, "/transactions", false, "Error", "Failed to delete transaction")
	}

	logAudit(c, models.AuditActionDelete, models.AuditEntityTransaction, txnID, user, nil)

	return RespondWithToastOrRedirect(c, "/transactions", true, "Success", "Transaction deleted successfully")
}

// updateAccountBalance updates account balance based on transaction
func updateAccountBalance(c *fiber.Ctx, txn *models.Transaction) {
	database := GetDB()

	switch txn.Type {
	case models.TransactionTypeIncome:
		// Add to destination account
		if txn.ToAccountID != 0 {
			database.Exec(`UPDATE accounts SET balance = balance + ? WHERE id = ?`, txn.Amount, txn.ToAccountID)
		}
	case models.TransactionTypeExpense:
		// Subtract from source account
		if txn.FromAccountID != 0 {
			database.Exec(`UPDATE accounts SET balance = balance - ? WHERE id = ?`, txn.Amount, txn.FromAccountID)
		}
	case models.TransactionTypeTransfer:
		// Subtract from source, add to destination
		if txn.FromAccountID != 0 {
			database.Exec(`UPDATE accounts SET balance = balance - ? WHERE id = ?`, txn.Amount, txn.FromAccountID)
		}
		if txn.ToAccountID != 0 {
			database.Exec(`UPDATE accounts SET balance = balance + ? WHERE id = ?`, txn.Amount, txn.ToAccountID)
		}
	}
}

// updateBudgetSpent updates the spent amount for budgets linked to this category
// and sends notifications if any budget is exceeded
func updateBudgetSpent(c *fiber.Ctx, categoryID int64, amount float64) {
	database := GetDB()

	// Find all active budgets for this category and increment spent
	database.Exec(`
		UPDATE budgets SET spent = spent + ?
		WHERE category_id = ? AND is_active = 1
	`, amount, categoryID)

	// Check if any budget is now exceeded and send notifications
	if svc := GetNotificationService(); svc != nil {
		rows, err := database.Query(`
			SELECT id, name, amount, spent, company_id
			FROM budgets
			WHERE category_id = ? AND is_active = 1 AND spent > amount
		`, categoryID)
		if err != nil {
			return
		}
		defer rows.Close()

		for rows.Next() {
			var budgetID, companyID int64
			var budgetName string
			var budgetAmount, spent float64
			if err := rows.Scan(&budgetID, &budgetName, &budgetAmount, &spent, &companyID); err != nil {
				continue
			}

			// Only notify if we just crossed the threshold (within the amount we just added)
			if spent-amount <= budgetAmount {
				link := fmt.Sprintf("/budgets?id=%d", budgetID)
				svc.NotifyBudgetExceeded(companyID, budgetName, budgetAmount, spent, link)
			}
		}
	}
}
