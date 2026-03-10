package page

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/models"
	"github.com/minhtranin/ct/internal/render"
	view "github.com/minhtranin/ct/internal/view/components"
	"github.com/minhtranin/ct/internal/view/layouts"
)

const pageSize = 20

// TransactionsPage handles GET /transactions
func TransactionsPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	db := handler.GetDB()

	// Fetch accounts for dropdown
	var accounts []models.Account
	accRows, err := db.Query(`
		SELECT id, name, type, balance, currency, description, account_number, company_id, is_active, created_at, updated_at
		FROM accounts WHERE company_id = ? AND is_active = 1
	`, user.CompanyID)
	if err == nil {
		defer accRows.Close()
		for accRows.Next() {
			var acc models.Account
			var isActive int
			accRows.Scan(&acc.ID, &acc.Name, &acc.Type, &acc.Balance, &acc.Currency, &acc.Description, &acc.AccountNumber, &acc.CompanyID, &isActive, &acc.CreatedAt, &acc.UpdatedAt)
			acc.IsActive = isActive == 1
			accounts = append(accounts, acc)
		}
	}

	// Fetch categories for dropdown
	var categories []models.Category
	catRows, err := db.Query(`
		SELECT id, name, type, color, icon, description, company_id, is_active, created_at, updated_at
		FROM categories WHERE company_id = ? AND is_active = 1
	`, user.CompanyID)
	if err == nil {
		defer catRows.Close()
		for catRows.Next() {
			var cat models.Category
			var isActive int
			catRows.Scan(&cat.ID, &cat.Name, &cat.Type, &cat.Color, &cat.Icon, &cat.Description, &cat.CompanyID, &isActive, &cat.CreatedAt, &cat.UpdatedAt)
			cat.IsActive = isActive == 1
			categories = append(categories, cat)
		}
	}

	// Build query with filters
	query := `SELECT id, type, amount, currency, description, from_account_id, to_account_id, category_id,
			  status, created_by_id, created_by_name, approved_by_id, rejection_reason, company_id,
			  transaction_date, approved_at, created_at, updated_at
			  FROM transactions WHERE company_id = ?`
	countQuery := `SELECT COUNT(*) FROM transactions WHERE company_id = ?`
	args := []interface{}{user.CompanyID}
	countArgs := []interface{}{user.CompanyID}

	if filterType := c.Query("type"); filterType != "" {
		query += " AND type = ?"
		countQuery += " AND type = ?"
		args = append(args, filterType)
		countArgs = append(countArgs, filterType)
	}
	if filterStatus := c.Query("status"); filterStatus != "" {
		query += " AND status = ?"
		countQuery += " AND status = ?"
		args = append(args, filterStatus)
		countArgs = append(countArgs, filterStatus)
	}

	// Date range filtering
	if fromDate := c.Query("from"); fromDate != "" {
		if t, err := time.Parse("2006-01-02", fromDate); err == nil {
			query += " AND transaction_date >= ?"
			countQuery += " AND transaction_date >= ?"
			args = append(args, t)
			countArgs = append(countArgs, t)
		}
	}
	if toDate := c.Query("to"); toDate != "" {
		if t, err := time.Parse("2006-01-02", toDate); err == nil {
			t = t.Add(24 * time.Hour) // Include the entire day
			query += " AND transaction_date < ?"
			countQuery += " AND transaction_date < ?"
			args = append(args, t)
			countArgs = append(countArgs, t)
		}
	}

	// Pagination
	page := 1
	if p := c.Query("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			page = parsed
		}
	}
	skip := (page - 1) * pageSize

	// Count total
	var totalCount int
	db.QueryRow(countQuery, countArgs...).Scan(&totalCount)
	totalPages := totalCount / pageSize
	if totalCount%pageSize > 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	// Add ordering and pagination
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, skip)

	// Fetch transactions
	var transactions []models.Transaction
	txnRows, err := db.Query(query, args...)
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

	// Parse filter dates for datepicker
	var filterFromDate, filterToDate time.Time
	if fromStr := c.Query("from"); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			filterFromDate = t
		}
	}
	if toStr := c.Query("to"); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			filterToDate = t
		}
	}

	data := view.TransactionsData{
		Transactions:   transactions,
		Accounts:       accounts,
		Categories:     categories,
		CurrentPage:    page,
		TotalPages:     totalPages,
		TotalCount:     totalCount,
		FilterType:     c.Query("type"),
		FilterStatus:   c.Query("status"),
		FilterFrom:     c.Query("from"),
		FilterTo:       c.Query("to"),
		FilterFromDate: filterFromDate,
		FilterToDate:   filterToDate,
		CanCreate:    authz.CanAccess(user.Role, authz.ResourceTransactions, authz.ActionCreate),
		CanUpdate:    authz.CanAccess(user.Role, authz.ResourceTransactions, authz.ActionUpdate),
		CanDelete:    authz.CanAccess(user.Role, authz.ResourceTransactions, authz.ActionDelete),
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.TransactionsPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Transactions", view.TransactionsPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// AccountsPage handles GET /accounts
func AccountsPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceAccounts, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	db := handler.GetDB()

	var accounts []models.Account
	rows, err := db.Query(`
		SELECT id, name, type, balance, currency, description, account_number, company_id, is_active, created_at, updated_at
		FROM accounts WHERE company_id = ?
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

	var totalBalance float64
	for _, acc := range accounts {
		if acc.IsActive {
			totalBalance += acc.Balance
		}
	}

	data := view.AccountsData{
		Accounts:     accounts,
		TotalBalance: totalBalance,
		CanCreate:    authz.CanAccess(user.Role, authz.ResourceAccounts, authz.ActionCreate),
		CanUpdate:    authz.CanAccess(user.Role, authz.ResourceAccounts, authz.ActionUpdate),
		CanDelete:    authz.CanAccess(user.Role, authz.ResourceAccounts, authz.ActionDelete),
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.AccountsPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Accounts", view.AccountsPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// CategoriesPage handles GET /categories
func CategoriesPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceCategories, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	db := handler.GetDB()

	var incomeCategories []models.Category
	var expenseCategories []models.Category

	rows, err := db.Query(`
		SELECT id, name, type, color, icon, description, company_id, is_active, created_at, updated_at
		FROM categories WHERE company_id = ? AND is_active = 1
	`, user.CompanyID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var cat models.Category
			var isActive int
			rows.Scan(&cat.ID, &cat.Name, &cat.Type, &cat.Color, &cat.Icon, &cat.Description, &cat.CompanyID, &isActive, &cat.CreatedAt, &cat.UpdatedAt)
			cat.IsActive = isActive == 1
			if cat.Type == models.CategoryTypeIncome {
				incomeCategories = append(incomeCategories, cat)
			} else {
				expenseCategories = append(expenseCategories, cat)
			}
		}
	}

	data := view.CategoriesData{
		IncomeCategories:  incomeCategories,
		ExpenseCategories: expenseCategories,
		CanCreate:         authz.CanAccess(user.Role, authz.ResourceCategories, authz.ActionCreate),
		CanUpdate:         authz.CanAccess(user.Role, authz.ResourceCategories, authz.ActionUpdate),
		CanDelete:         authz.CanAccess(user.Role, authz.ResourceCategories, authz.ActionDelete),
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.CategoriesPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Categories", view.CategoriesPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// BudgetsPage handles GET /budgets
func BudgetsPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceBudgets, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	db := handler.GetDB()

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

	var categories []models.Category
	catRows, err := db.Query(`
		SELECT id, name, type, color, icon, description, company_id, is_active, created_at, updated_at
		FROM categories WHERE company_id = ? AND is_active = 1
	`, user.CompanyID)
	if err == nil {
		defer catRows.Close()
		for catRows.Next() {
			var cat models.Category
			var isActive int
			catRows.Scan(&cat.ID, &cat.Name, &cat.Type, &cat.Color, &cat.Icon, &cat.Description, &cat.CompanyID, &isActive, &cat.CreatedAt, &cat.UpdatedAt)
			cat.IsActive = isActive == 1
			categories = append(categories, cat)
		}
	}

	data := view.BudgetsData{
		Budgets:    budgets,
		Categories: categories,
		CanCreate:  authz.CanAccess(user.Role, authz.ResourceBudgets, authz.ActionCreate),
		CanUpdate:  authz.CanAccess(user.Role, authz.ResourceBudgets, authz.ActionUpdate),
		CanDelete:  authz.CanAccess(user.Role, authz.ResourceBudgets, authz.ActionDelete),
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.BudgetsPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Budgets", view.BudgetsPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// ReportsPage handles GET /reports
func ReportsPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceReports, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	// Get date filter from query param
	dateStr := c.Query("date")
	var startDate, endDate time.Time
	var periodLabel string

	if dateStr != "" {
		// Filter by specific date
		startDate, err = time.Parse("2006-01-02", dateStr)
		if err != nil {
			startDate = time.Now()
		}
		endDate = startDate.Add(24 * time.Hour)
		periodLabel = startDate.Format("Jan 2, 2006")
	} else {
		// Default: show today
		startDate = time.Now().Truncate(24 * time.Hour)
		endDate = startDate.Add(24 * time.Hour)
		periodLabel = startDate.Format("Jan 2, 2006")
	}

	db := handler.GetDB()

	// Fetch approved transactions with date filter
	var transactions []models.Transaction
	txnRows, err := db.Query(`
		SELECT id, type, amount, currency, description, from_account_id, to_account_id, category_id,
			   status, created_by_id, created_by_name, approved_by_id, rejection_reason, company_id,
			   transaction_date, approved_at, created_at, updated_at
		FROM transactions WHERE company_id = ? AND status = 'approved'
		AND transaction_date BETWEEN ? AND ?
	`, user.CompanyID, startDate.Format("2006-01-02 00:00:00"), endDate.Format("2006-01-02 23:59:59"))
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

	// Fetch status counts for all transactions (not just approved) in date range
	var approvedCount, rejectedCount, pendingCount int
	var approvedAmount, rejectedAmount, pendingAmount float64
	statusRows, err := db.Query(`
		SELECT status, COUNT(*), COALESCE(SUM(amount), 0)
		FROM transactions WHERE company_id = ? AND transaction_date BETWEEN ? AND ?
		GROUP BY status
	`, user.CompanyID, startDate.Format("2006-01-02 00:00:00"), endDate.Format("2006-01-02 23:59:59"))
	if err == nil {
		defer statusRows.Close()
		for statusRows.Next() {
			var status string
			var count int
			var amount float64
			statusRows.Scan(&status, &count, &amount)
			switch status {
			case "approved":
				approvedCount = count
				approvedAmount = amount
			case "rejected":
				rejectedCount = count
				rejectedAmount = amount
			case "pending":
				pendingCount = count
				pendingAmount = amount
			}
		}
	}

	// Fetch categories for mapping
	var categories []models.Category
	catRows, err := db.Query(`
		SELECT id, name, type, color, icon, description, company_id, is_active, created_at, updated_at
		FROM categories WHERE company_id = ?
	`, user.CompanyID)
	if err == nil {
		defer catRows.Close()
		for catRows.Next() {
			var cat models.Category
			var isActive int
			catRows.Scan(&cat.ID, &cat.Name, &cat.Type, &cat.Color, &cat.Icon, &cat.Description, &cat.CompanyID, &isActive, &cat.CreatedAt, &cat.UpdatedAt)
			cat.IsActive = isActive == 1
			categories = append(categories, cat)
		}
	}

	// Build category map (using int64 key)
	categoryMap := make(map[int64]models.Category)
	for _, cat := range categories {
		categoryMap[cat.ID] = cat
	}

	var totalIncome, totalExpense float64
	incomeByCategory := make(map[string]float64)
	expenseByCategory := make(map[string]float64)
	monthlyData := make(map[string]view.MonthlyAmount)

	for _, txn := range transactions {
		monthKey := txn.TransactionDate.Format("Jan 2006")
		monthly := monthlyData[monthKey]
		monthly.Month = monthKey

		if txn.Type == models.TransactionTypeIncome {
			totalIncome += txn.Amount
			monthly.Income += txn.Amount
			catName := "Other"
			if cat, ok := categoryMap[txn.CategoryID]; ok {
				catName = cat.Name
			}
			incomeByCategory[catName] += txn.Amount
		} else if txn.Type == models.TransactionTypeExpense {
			totalExpense += txn.Amount
			monthly.Expense += txn.Amount
			catName := "Other"
			if cat, ok := categoryMap[txn.CategoryID]; ok {
				catName = cat.Name
			}
			expenseByCategory[catName] += txn.Amount
		}

		monthlyData[monthKey] = monthly
	}

	// Convert maps to slices for charts
	var incomeCatData []view.CategoryAmount
	colors := []string{"#22c55e", "#10b981", "#14b8a6", "#06b6d4", "#0ea5e9", "#3b82f6"}
	i := 0
	for name, amount := range incomeByCategory {
		incomeCatData = append(incomeCatData, view.CategoryAmount{
			Name:   name,
			Amount: amount,
			Color:  colors[i%len(colors)],
		})
		i++
	}

	var expenseCatData []view.CategoryAmount
	expColors := []string{"#ef4444", "#f97316", "#eab308", "#f59e0b", "#ec4899", "#8b5cf6"}
	i = 0
	for name, amount := range expenseByCategory {
		expenseCatData = append(expenseCatData, view.CategoryAmount{
			Name:   name,
			Amount: amount,
			Color:  expColors[i%len(expColors)],
		})
		i++
	}

	var monthlyDataSlice []view.MonthlyAmount
	for _, data := range monthlyData {
		monthlyDataSlice = append(monthlyDataSlice, data)
	}

	data := view.ReportsData{
		TotalIncome:       totalIncome,
		TotalExpense:      totalExpense,
		NetProfit:         totalIncome - totalExpense,
		ApprovedCount:     approvedCount,
		ApprovedAmount:    approvedAmount,
		RejectedCount:     rejectedCount,
		RejectedAmount:    rejectedAmount,
		PendingCount:      pendingCount,
		PendingAmount:     pendingAmount,
		PeriodLabel:       periodLabel,
		SelectedDate:      startDate,
		IncomeByCategory:  incomeCatData,
		ExpenseByCategory: expenseCatData,
		MonthlyData:       monthlyDataSlice,
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.ReportsPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Reports", view.ReportsPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// AuditPage handles GET /audit
func AuditPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceAudit, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	db := handler.GetDB()

	// Build query with filters
	query := `SELECT id, action, entity, entity_id, user_id, user_name, user_email, company_id, changes, ip_address, user_agent, created_at
			  FROM audit_logs WHERE company_id = ?`
	countQuery := `SELECT COUNT(*) FROM audit_logs WHERE company_id = ?`
	args := []interface{}{user.CompanyID}
	countArgs := []interface{}{user.CompanyID}

	if filterEntity := c.Query("entity"); filterEntity != "" {
		query += " AND entity = ?"
		countQuery += " AND entity = ?"
		args = append(args, filterEntity)
		countArgs = append(countArgs, filterEntity)
	}
	if filterAction := c.Query("action"); filterAction != "" {
		query += " AND action = ?"
		countQuery += " AND action = ?"
		args = append(args, filterAction)
		countArgs = append(countArgs, filterAction)
	}

	// Date range filtering
	if fromDate := c.Query("from"); fromDate != "" {
		if t, err := time.Parse("2006-01-02", fromDate); err == nil {
			query += " AND created_at >= ?"
			countQuery += " AND created_at >= ?"
			args = append(args, t)
			countArgs = append(countArgs, t)
		}
	}
	if toDate := c.Query("to"); toDate != "" {
		if t, err := time.Parse("2006-01-02", toDate); err == nil {
			t = t.Add(24 * time.Hour)
			query += " AND created_at < ?"
			countQuery += " AND created_at < ?"
			args = append(args, t)
			countArgs = append(countArgs, t)
		}
	}

	// Pagination
	page := 1
	if p := c.Query("page"); p != "" {
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 {
			page = parsed
		}
	}
	skip := (page - 1) * pageSize

	// Count total
	var totalCount int
	db.QueryRow(countQuery, countArgs...).Scan(&totalCount)
	totalPages := totalCount / pageSize
	if totalCount%pageSize > 0 {
		totalPages++
	}
	if totalPages == 0 {
		totalPages = 1
	}

	// Add ordering and pagination
	query += " ORDER BY created_at DESC LIMIT ? OFFSET ?"
	args = append(args, pageSize, skip)

	// Fetch logs
	var logs []models.AuditLog
	rows, err := db.Query(query, args...)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var log models.AuditLog
			rows.Scan(&log.ID, &log.Action, &log.Entity, &log.EntityID, &log.UserID, &log.UserName, &log.UserEmail, &log.CompanyID, &log.Changes, &log.IPAddress, &log.UserAgent, &log.CreatedAt)
			logs = append(logs, log)
		}
	}

	// Parse filter dates for datepicker
	var auditFilterFromDate, auditFilterToDate time.Time
	if fromStr := c.Query("from"); fromStr != "" {
		if t, err := time.Parse("2006-01-02", fromStr); err == nil {
			auditFilterFromDate = t
		}
	}
	if toStr := c.Query("to"); toStr != "" {
		if t, err := time.Parse("2006-01-02", toStr); err == nil {
			auditFilterToDate = t
		}
	}

	data := view.AuditData{
		Logs:           logs,
		CurrentPage:    page,
		TotalPages:     totalPages,
		TotalCount:     totalCount,
		FilterEntity:   c.Query("entity"),
		FilterAction:   c.Query("action"),
		FilterFrom:     c.Query("from"),
		FilterTo:       c.Query("to"),
		FilterFromDate: auditFilterFromDate,
		FilterToDate:   auditFilterToDate,
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.AuditPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Audit Log", view.AuditPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// ApprovalsPage handles GET /approvals
func ApprovalsPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceApprovals, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	db := handler.GetDB()

	// Fetch pending transactions
	var pendingTransactions []models.Transaction
	txnRows, err := db.Query(`
		SELECT id, type, amount, currency, description, from_account_id, to_account_id, category_id,
			   status, created_by_id, created_by_name, approved_by_id, rejection_reason, company_id,
			   transaction_date, approved_at, created_at, updated_at
		FROM transactions WHERE company_id = ? AND status = 'pending'
		ORDER BY created_at DESC
	`, user.CompanyID)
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
			pendingTransactions = append(pendingTransactions, txn)
		}
	}

	// Fetch accounts
	var accounts []models.Account
	accRows, err := db.Query(`
		SELECT id, name, type, balance, currency, description, account_number, company_id, is_active, created_at, updated_at
		FROM accounts WHERE company_id = ?
	`, user.CompanyID)
	if err == nil {
		defer accRows.Close()
		for accRows.Next() {
			var acc models.Account
			var isActive int
			accRows.Scan(&acc.ID, &acc.Name, &acc.Type, &acc.Balance, &acc.Currency, &acc.Description, &acc.AccountNumber, &acc.CompanyID, &isActive, &acc.CreatedAt, &acc.UpdatedAt)
			acc.IsActive = isActive == 1
			accounts = append(accounts, acc)
		}
	}

	data := view.ApprovalsData{
		PendingTransactions: pendingTransactions,
		Accounts:            accounts,
		CanApprove:          authz.CanAccess(user.Role, authz.ResourceApprovals, authz.ActionUpdate),
		CanReject:           authz.CanAccess(user.Role, authz.ResourceApprovals, authz.ActionUpdate),
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.ApprovalsPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Approvals", view.ApprovalsPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// SettingsPage handles GET /settings
func SettingsPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceSettings, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	content := view.PlaceholderPage("Settings", "Configure company and system settings")

	if isHTMXRequest(c) {
		return render.HTML(c, content)
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Settings", content, false, user.Email, user.Role, c.Path(), unreadCount))
}

// TeamPage handles GET /team
func TeamPage(c *fiber.Ctx) error {
	user, err := getUser(c)
	if err != nil {
		return c.Redirect("/signin")
	}

	if !authz.CanAccess(user.Role, authz.ResourceTeam, authz.ActionView) {
		return c.Redirect("/dashboard")
	}

	db := handler.GetDB()

	// Fetch all users in company
	// When company_id is 0 (unset), show all users (single-tenant / pre-company mode)
	// Otherwise show users in the same company or with NULL company_id
	var users []models.User
	var rows *sql.Rows
	if user.CompanyID == 0 {
		rows, err = db.Query(`
			SELECT id, email, password_hash, name, role, company_id, avatar_file_id,
				   email_verified, verify_token, verify_expires_at, last_email_sent_at,
				   reset_token, reset_expires_at, last_login_at, created_at, updated_at
			FROM users
		`)
	} else {
		rows, err = db.Query(`
			SELECT id, email, password_hash, name, role, company_id, avatar_file_id,
				   email_verified, verify_token, verify_expires_at, last_email_sent_at,
				   reset_token, reset_expires_at, last_login_at, created_at, updated_at
			FROM users WHERE company_id = ? OR company_id IS NULL
		`, user.CompanyID)
	}
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var u models.User
			var emailVerified int
			var verifyExpiresAt, lastEmailSentAt, resetExpiresAt, lastLoginAt sql.NullTime
			rows.Scan(
				&u.ID, &u.Email, &u.PasswordHash, &u.Name, &u.Role, &u.CompanyID, &u.AvatarFileID,
				&emailVerified, &u.VerifyToken, &verifyExpiresAt, &lastEmailSentAt,
				&u.ResetToken, &resetExpiresAt, &lastLoginAt, &u.CreatedAt, &u.UpdatedAt,
			)
			u.EmailVerified = emailVerified == 1
			if verifyExpiresAt.Valid {
				u.VerifyExpiresAt = verifyExpiresAt.Time
			}
			if lastEmailSentAt.Valid {
				u.LastEmailSentAt = lastEmailSentAt.Time
			}
			if resetExpiresAt.Valid {
				u.ResetExpiresAt = resetExpiresAt.Time
			}
			if lastLoginAt.Valid {
				u.LastLoginAt = lastLoginAt.Time
			}
			users = append(users, u)
		}
	}

	data := view.TeamData{
		Users:        users,
		CurrentUser:  user,
		CanEditRoles: authz.CanAccess(user.Role, authz.ResourceTeam, authz.ActionUpdate),
		AllRoles:     authz.GetAllRoles(),
	}

	if isHTMXRequest(c) {
		return render.HTML(c, view.TeamPage(data))
	}

	unreadCount := getUnreadNotificationCount(user.ID)
	return render.HTML(c, layouts.Dashboard("Team", view.TeamPage(data), false, user.Email, user.Role, c.Path(), unreadCount))
}

// Helper to get user by ID
func getUserByID(c *fiber.Ctx, id string) (*models.User, error) {
	db := handler.GetDB()
	userID, err := strconv.ParseInt(id, 10, 64)
	if err != nil {
		return nil, err
	}

	var user models.User
	var emailVerified int
	var verifyExpiresAt, lastEmailSentAt, resetExpiresAt, lastLoginAt sql.NullTime

	err = db.QueryRow(`
		SELECT id, email, password_hash, name, role, company_id, avatar_file_id,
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
