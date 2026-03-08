package router

import (
	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/middleware"
	"github.com/minhtranin/ct/internal/page"
)

func registerPages(r fiber.Router) {
	// Public pages - NO auth middleware
	r.Get("/", page.Home)
	r.Get("/signin", page.SignIn)
	r.Get("/signup", page.SignUp)
	r.Get("/verify-email", page.VerifyEmailPage)
	r.Get("/forgot-password", page.ForgotPassword)
	r.Get("/reset-password", page.ResetPassword)
	r.Get("/logout", page.Logout)

	// Protected pages - apply RequireAuth + Casbin authorization

	// Dashboard (all authenticated users with dashboard view permission)
	r.Get("/dashboard",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceDashboard, authz.ActionView),
		page.Dashboard)

	// Access Denied page (all authenticated users)
	r.Get("/access-denied", middleware.RequireAuth(), page.AccessDenied)

	// Developer Tools / Storybook
	r.Get("/story",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceStory, authz.ActionView),
		page.Story)

	// Transactions page
	r.Get("/transactions",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceTransactions, authz.ActionView),
		page.TransactionsPage)

	// Approval pages
	r.Get("/approvals",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceApprovals, authz.ActionView),
		page.ApprovalsPage)

	// Reporting pages
	r.Get("/reports",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceReports, authz.ActionView),
		page.ReportsPage)

	r.Get("/audit",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceAudit, authz.ActionView),
		page.AuditPage)

	// Management pages
	r.Get("/accounts",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceAccounts, authz.ActionView),
		page.AccountsPage)
	r.Get("/categories",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceCategories, authz.ActionView),
		page.CategoriesPage)
	r.Get("/budgets",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceBudgets, authz.ActionView),
		page.BudgetsPage)
	r.Get("/settings",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceSettings, authz.ActionView),
		page.SettingsPage)

	// Team page
	r.Get("/team",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceTeam, authz.ActionView),
		page.TeamPage)

	// Roles management page
	r.Get("/roles",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionView),
		page.RolesPage)
}
