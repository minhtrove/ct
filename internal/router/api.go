// Package router handles the routing for the API endpoints.
package router

import (
	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/middleware"
)

func registerAPI(app *fiber.App) {
	// Public routes - NO auth middleware
	app.Post("/api/auth/signup", handler.SignUp)
	app.Post("/api/auth/signin", handler.SignIn)
	app.Post("/api/auth/verify-code", handler.VerifyCode)
	app.Post("/api/auth/resend-verification", handler.ResendVerification)
	app.Post("/api/auth/forgot-password", handler.ForgotPassword)
	app.Post("/api/auth/reset-password", handler.ResetPassword)
	app.Get("/api/auth/verify-email", handler.VerifyEmail)
	app.Get("/api/auth/logout", handler.Logout)
	app.Get("/api/health", handler.Health)

	// Protected routes - apply RequireAuth + Casbin authorization

	// Transaction routes
	app.Post("/api/transactions",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceTransactions, authz.ActionCreate),
		handler.CreateTransaction)
	app.Post("/api/transactions/:id",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceTransactions, authz.ActionUpdate),
		handler.UpdateTransaction)
	app.Post("/api/transactions/:id/delete",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceTransactions, authz.ActionDelete),
		handler.DeleteTransaction)

	// Approval routes
	app.Post("/api/transactions/:id/approve",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceApprovals, authz.ActionUpdate),
		handler.ApproveTransaction)
	app.Post("/api/transactions/:id/reject",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceApprovals, authz.ActionUpdate),
		handler.RejectTransaction)

	// Account routes
	app.Post("/api/accounts",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceAccounts, authz.ActionCreate),
		handler.CreateAccount)
	app.Post("/api/accounts/:id",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceAccounts, authz.ActionUpdate),
		handler.UpdateAccount)
	app.Post("/api/accounts/:id/delete",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceAccounts, authz.ActionDelete),
		handler.DeleteAccount)

	// Category routes
	app.Post("/api/categories",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceCategories, authz.ActionCreate),
		handler.CreateCategory)
	app.Post("/api/categories/:id",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceCategories, authz.ActionUpdate),
		handler.UpdateCategory)
	app.Post("/api/categories/:id/delete",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceCategories, authz.ActionDelete),
		handler.DeleteCategory)

	// Budget routes
	app.Post("/api/budgets",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceBudgets, authz.ActionCreate),
		handler.CreateBudget)
	app.Post("/api/budgets/:id",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceBudgets, authz.ActionUpdate),
		handler.UpdateBudget)
	app.Post("/api/budgets/:id/delete",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceBudgets, authz.ActionDelete),
		handler.DeleteBudget)

	// User management routes - uses Team resource with Update action
	app.Post("/api/users/:id/role",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceTeam, authz.ActionUpdate),
		handler.UpdateUserRole)

	// Role/Permission management routes
	app.Get("/api/roles",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionView),
		handler.GetRoles)
	app.Get("/api/roles/:role/permissions",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionView),
		handler.GetRolePermissions)
	app.Post("/api/roles/:role/permissions",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionUpdate),
		handler.UpdateRolePermission)
	app.Delete("/api/roles/:role/permissions",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionUpdate),
		handler.DeleteRolePermission)

	// Role CRUD routes
	app.Post("/api/roles",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionCreate),
		handler.CreateRole)
	app.Post("/api/roles/:role/delete",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionDelete),
		handler.DeleteRole)

	// Role inheritance routes
	app.Get("/api/roles/inheritances",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionView),
		handler.GetRoleInheritances)
	app.Post("/api/roles/inheritance",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionUpdate),
		handler.AddRoleInheritance)
	app.Post("/api/roles/inheritance/remove",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionUpdate),
		handler.RemoveRoleInheritance)

	// Notification routes - available to all authenticated users
	app.Get("/api/notifications",
		middleware.RequireAuth(),
		handler.GetNotifications)
	app.Get("/api/notifications/unread-count",
		middleware.RequireAuth(),
		handler.GetUnreadNotificationCount)
	app.Post("/api/notifications/:id/read",
		middleware.RequireAuth(),
		handler.MarkNotificationAsRead)
	app.Post("/api/notifications/read-all",
		middleware.RequireAuth(),
		handler.MarkAllNotificationsAsRead)
	app.Post("/api/notifications/:id/delete",
		middleware.RequireAuth(),
		handler.DeleteNotification)

	// Notification policy routes - super_admin only
	app.Get("/api/notification-policies",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionView),
		handler.GetNotificationPolicies)
	app.Post("/api/notification-policies",
		middleware.RequireAuth(),
		authz.RequirePermission(authz.ResourceRoles, authz.ActionUpdate),
		handler.UpdateNotificationPolicy)
}
