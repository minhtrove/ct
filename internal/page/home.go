// Package page defines HTTP handlers for the web application.
package page

import (
	"database/sql"
	"time"

	"github.com/gofiber/fiber/v2"

	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/models"
	"github.com/minhtranin/ct/internal/render"
	view "github.com/minhtranin/ct/internal/view/components"
	"github.com/minhtranin/ct/internal/view/layouts"
)

// getUser fetches user from session and database, returns user and role
func getUser(f *fiber.Ctx) (*models.User, error) {
	userIDStr, err := handler.GetSession(f)
	if err != nil {
		return nil, err
	}

	db := handler.GetDB()

	var user models.User
	var emailVerified int
	var companyID, avatarFileID sql.NullInt64
	var verifyExpiresAt, lastEmailSentAt, resetExpiresAt, lastLoginAt sql.NullTime

	err = db.QueryRow(`
		SELECT id, email, password_hash, name, role, company_id, avatar_file_id,
			   email_verified, verify_token, verify_expires_at, last_email_sent_at,
			   reset_token, reset_expires_at, last_login_at, created_at, updated_at
		FROM users WHERE id = ?
	`, userIDStr).Scan(
		&user.ID, &user.Email, &user.PasswordHash, &user.Name, &user.Role, &companyID, &avatarFileID,
		&emailVerified, &user.VerifyToken, &verifyExpiresAt, &lastEmailSentAt,
		&user.ResetToken, &resetExpiresAt, &lastLoginAt, &user.CreatedAt, &user.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	user.EmailVerified = emailVerified == 1
	if companyID.Valid {
		user.CompanyID = companyID.Int64
	}
	if avatarFileID.Valid {
		user.AvatarFileID = avatarFileID.Int64
	}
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

	// Set default role if empty
	if user.Role == "" {
		user.Role = "dev"
	}

	return &user, nil
}

// getUnreadNotificationCount returns the number of unread notifications for a user
func getUnreadNotificationCount(userID int64) int {
	notificationService := handler.GetNotificationService()
	if notificationService == nil {
		return 0
	}
	count, err := notificationService.GetUnreadCount(userID)
	if err != nil {
		return 0
	}
	return count
}

// isHTMXRequest checks if the request is an HTMX request
func isHTMXRequest(f *fiber.Ctx) bool {
	return f.Get("HX-Request") == "true"
}

func Home(f *fiber.Ctx) error {
	// Check if user is authenticated
	_, err := handler.GetSession(f)
	if err == nil {
		// User is logged in, fetch user data and show dashboard
		return Dashboard(f)
	}
	return render.HTML(
		f,
		layouts.Base("Sign In", view.SignInPage("")),
	)
}

func SignIn(f *fiber.Ctx) error {
	// Check if user is already authenticated
	_, err := handler.GetSession(f)
	if err == nil {
		// User is logged in, redirect to dashboard
		return f.Redirect("/dashboard")
	}
	return render.HTML(
		f,
		layouts.Base("Sign In", view.SignInPage("")),
	)
}

func SignUp(f *fiber.Ctx) error {
	// Check if user is already authenticated
	_, err := handler.GetSession(f)
	if err == nil {
		// User is logged in, redirect to dashboard
		return f.Redirect("/dashboard")
	}
	return render.HTML(
		f,
		layouts.Base("Sign Up", view.SignUpPage("")),
	)
}

func Dashboard(f *fiber.Ctx) error {
	user, err := getUser(f)
	if err != nil {
		return f.Redirect("/signin")
	}

	db := handler.GetDB()

	// Fetch accounts for the company
	var accounts []models.Account
	rows, err := db.Query(`
		SELECT id, name, type, balance, currency, description, account_number, company_id, is_active, created_at, updated_at
		FROM accounts WHERE company_id = ? AND is_active = 1
	`, user.CompanyID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var acc models.Account
			var isActive int
			rows.Scan(&acc.ID, &acc.Name, &acc.Type, &acc.Balance, &acc.Currency, &acc.Description, &acc.AccountNumber, &acc.CompanyID, &isActive, &acc.CreatedAt, &acc.UpdatedAt)
			acc.IsActive = isActive == 1
			accounts = append(accounts, acc)
		}
	}

	// Calculate total balance
	var totalBalance float64
	for _, acc := range accounts {
		totalBalance += acc.Balance
	}

	// Count pending approvals
	var pendingCount int
	db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE company_id = ? AND status = 'pending'`, user.CompanyID).Scan(&pendingCount)

	// Fetch budgets for the company
	var budgets []models.Budget
	budgetRows, err := db.Query(`
		SELECT id, category_id, name, amount, spent, currency, period, start_date, end_date, company_id, is_active, created_at, updated_at
		FROM budgets WHERE company_id = ? AND is_active = 1
	`, user.CompanyID)
	if err == nil {
		defer budgetRows.Close()
		for budgetRows.Next() {
			var b models.Budget
			var isActive int
			budgetRows.Scan(&b.ID, &b.CategoryID, &b.Name, &b.Amount, &b.Spent, &b.Currency, &b.Period, &b.StartDate, &b.EndDate, &b.CompanyID, &isActive, &b.CreatedAt, &b.UpdatedAt)
			b.IsActive = isActive == 1
			budgets = append(budgets, b)
		}
	}

	// Build budget summaries (for now, show budget amount as limit, 0 spent)
	var budgetSummaries []view.BudgetSummary
	for _, budget := range budgets {
		summary := view.BudgetSummary{
			Name:        budget.Name,
			Spent:       budget.Spent,
			Limit:       budget.Amount,
			Utilization: 0,
			Color:       "#6366f1", // indigo
		}
		if budget.Amount > 0 {
			summary.Utilization = (budget.Spent / budget.Amount) * 100
		}
		budgetSummaries = append(budgetSummaries, summary)
	}

	// Fetch approved transactions for last 6 months for chart
	sixMonthsAgo := time.Now().AddDate(0, -6, 0)
	var transactions []models.Transaction
	txnRows, err := db.Query(`
		SELECT id, type, amount, currency, description, from_account_id, to_account_id, category_id,
			   status, created_by_id, created_by_name, approved_by_id, rejection_reason, company_id,
			   transaction_date, approved_at, created_at, updated_at
		FROM transactions 
		WHERE company_id = ? AND status = 'approved' AND transaction_date >= ?
	`, user.CompanyID, sixMonthsAgo)
	if err == nil {
		defer txnRows.Close()
		for txnRows.Next() {
			var txn models.Transaction
			var fromAccID, toAccID, catID, approvedByID sql.NullInt64
			var approvedAt sql.NullTime
			txnRows.Scan(
				&txn.ID, &txn.Type, &txn.Amount, &txn.Currency, &txn.Description, &fromAccID, &toAccID, &catID,
				&txn.Status, &txn.CreatedByID, &txn.CreatedByName, &approvedByID, &txn.RejectionReason, &txn.CompanyID,
				&txn.TransactionDate, &approvedAt, &txn.CreatedAt, &txn.UpdatedAt,
			)
			if fromAccID.Valid {
				txn.FromAccountID = fromAccID.Int64
			}
			if toAccID.Valid {
				txn.ToAccountID = toAccID.Int64
			}
			if catID.Valid {
				txn.CategoryID = catID.Int64
			}
			if approvedByID.Valid {
				txn.ApprovedByID = approvedByID.Int64
			}
			if approvedAt.Valid {
				txn.ApprovedAt = approvedAt.Time
			}
			transactions = append(transactions, txn)
		}
	}

	// Build monthly chart data
	monthlyData := make(map[string]*view.MonthlyChartPoint)
	for _, txn := range transactions {
		monthKey := txn.TransactionDate.Format("Jan 2006")
		if _, exists := monthlyData[monthKey]; !exists {
			monthlyData[monthKey] = &view.MonthlyChartPoint{Label: txn.TransactionDate.Format("Jan")}
		}
		if txn.Type == models.TransactionTypeIncome {
			monthlyData[monthKey].Income += txn.Amount
		} else if txn.Type == models.TransactionTypeExpense {
			monthlyData[monthKey].Expense += txn.Amount
		}
	}

	// Calculate this month's income and expenses
	now := time.Now()
	startOfMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	endOfMonth := startOfMonth.AddDate(0, 1, -1)

	var monthIncome, monthExpense float64
	db.QueryRow(`
		SELECT COALESCE(SUM(amount), 0) FROM transactions 
		WHERE company_id = ? AND status = 'approved' AND type = 'income' 
		AND transaction_date >= ? AND transaction_date <= ?
	`, user.CompanyID, startOfMonth, endOfMonth).Scan(&monthIncome)

	db.QueryRow(`
		SELECT COALESCE(SUM(amount), 0) FROM transactions 
		WHERE company_id = ? AND status = 'approved' AND type = 'expense' 
		AND transaction_date >= ? AND transaction_date <= ?
	`, user.CompanyID, startOfMonth, endOfMonth).Scan(&monthExpense)

	// Convert map to sorted slice (last 6 months)
	var monthlyChartData []view.MonthlyChartPoint
	for i := 5; i >= 0; i-- {
		month := time.Now().AddDate(0, -i, 0)
		monthKey := month.Format("Jan 2006")
		label := month.Format("Jan")
		if data, exists := monthlyData[monthKey]; exists {
			monthlyChartData = append(monthlyChartData, *data)
		} else {
			monthlyChartData = append(monthlyChartData, view.MonthlyChartPoint{Label: label, Income: 0, Expense: 0})
		}
	}

	// Build dashboard data
	data := view.DashboardData{
		User:             user,
		TotalBalance:     totalBalance,
		MonthIncome:      monthIncome,
		MonthExpense:     monthExpense,
		PendingCount:     pendingCount,
		Accounts:         accounts,
		BudgetSummaries:  budgetSummaries,
		MonthlyChartData: monthlyChartData,
	}

	// Check if HTMX request - return only content
	if isHTMXRequest(f) {
		return render.HTML(f, view.DashboardPage(data))
	}

	// Read sidebar state from cookie
	collapsed := false
	if f.Cookies("sidebar_state") == "false" {
		collapsed = true
	}

	// Get unread notification count
	unreadCount := getUnreadNotificationCount(user.ID)

	return render.HTML(
		f,
		layouts.Dashboard("Dashboard", view.DashboardPage(data), collapsed, user.Email, user.Role, f.Path(), unreadCount),
	)
}

func ForgotPassword(f *fiber.Ctx) error {
	return render.HTML(
		f,
		layouts.Base("Forgot Password", view.ForgotPasswordPage("")),
	)
}

func ResetPassword(f *fiber.Ctx) error {
	token := f.Query("token")
	return render.HTML(
		f,
		layouts.Base("Reset Password", view.ResetPasswordPage("", token)),
	)
}

func Logout(f *fiber.Ctx) error {
	return handler.Logout(f)
}

func VerifyEmailPage(f *fiber.Ctx) error {
	email := f.Query("email")
	if email == "" {
		return f.Redirect("/signup")
	}

	// Fetch user from database
	db := handler.GetDB()

	var user models.User
	var emailVerified int
	var verifyExpiresAt, lastEmailSentAt sql.NullTime

	err := db.QueryRow(`
		SELECT id, email, email_verified, verify_token, verify_expires_at, last_email_sent_at
		FROM users WHERE email = ?
	`, email).Scan(&user.ID, &user.Email, &emailVerified, &user.VerifyToken, &verifyExpiresAt, &lastEmailSentAt)
	if err != nil {
		return f.Redirect("/signup")
	}

	user.EmailVerified = emailVerified == 1
	if verifyExpiresAt.Valid {
		user.VerifyExpiresAt = verifyExpiresAt.Time
	}
	if lastEmailSentAt.Valid {
		user.LastEmailSentAt = lastEmailSentAt.Time
	}

	// If already verified, redirect to dashboard
	if user.EmailVerified {
		return f.Redirect("/dashboard")
	}

	// Only send email if:
	// 1. Code is expired (>15 min) OR no code exists
	// 2. AND it's been more than 1 minute since last email
	shouldSendEmail := false
	if user.VerifyToken == "" || user.VerifyExpiresAt.Before(time.Now()) {
		// Code is expired or doesn't exist - check cooldown
		if user.LastEmailSentAt.IsZero() || time.Since(user.LastEmailSentAt) >= 1*time.Minute {
			shouldSendEmail = true
		}
	}

	if shouldSendEmail {
		handler.SendVerificationEmail(email, user.VerifyToken)

		// Update LastEmailSentAt
		db.Exec(`UPDATE users SET last_email_sent_at = ? WHERE id = ?`, time.Now(), user.ID)
	}

	// Render page with LastEmailSentAt
	return render.HTML(
		f,
		layouts.Base("Verify Your Email", view.VerifyEmailPage("", email, user.LastEmailSentAt)),
	)
}

// AccessDenied handles the access denied page
func AccessDenied(f *fiber.Ctx) error {
	user, err := getUser(f)
	if err != nil {
		return f.Redirect("/signin")
	}

	// Read sidebar state from cookie
	collapsed := false
	if f.Cookies("sidebar_state") == "false" {
		collapsed = true
	}

	// Get unread notification count
	unreadCount := getUnreadNotificationCount(user.ID)

	return render.HTML(
		f,
		layouts.Dashboard("Access Denied", view.AccessDeniedPage(), collapsed, user.Email, user.Role, f.Path(), unreadCount),
	)
}
