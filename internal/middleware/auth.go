// Package middleware provides HTTP middleware for authentication and authorization
package middleware

import (
	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/view/shared/toast"
)

// RequireAuth checks if the user is authenticated and loads user info into context
func RequireAuth() fiber.Handler {
	return func(c *fiber.Ctx) error {
		userID, err := handler.GetSession(c)
		if err != nil || userID == "" {
			// Return toast for HTMX requests, redirect for regular requests
			if c.Get("HX-Requested-With") == "true" || c.Get("HX-Request") == "true" {
				c.Set("Content-Type", "text/html")
				return toast.Toast(toast.Props{
					Title:         "Authentication required",
					Description:   "Please sign in to continue",
					Variant:       toast.VariantError,
					Position:      toast.PositionTopLeft,
					Duration:      5000,
					Dismissible:   true,
					ShowIndicator: true,
					Icon:          true,
				}).Render(c.Context(), c.Response().BodyWriter())
			}
			return c.Redirect("/signin")
		}

		// Fetch user from database and store in context
		db := handler.GetDB()
		var user struct {
			ID    int64  `json:"id"`
			Role  string `json:"role"`
			Email string `json:"email"`
		}

		err = db.QueryRow(`SELECT id, role, email FROM users WHERE id = ?`, userID).Scan(&user.ID, &user.Role, &user.Email)
		if err != nil {
			// User not found in database - return toast
			if c.Get("HX-Requested-With") == "true" || c.Get("HX-Request") == "true" {
				c.Set("Content-Type", "text/html")
				return toast.Toast(toast.Props{
					Title:         "Session expired",
					Description:   "Please sign in again",
					Variant:       toast.VariantError,
					Position:      toast.PositionTopLeft,
					Duration:      5000,
					Dismissible:   true,
					ShowIndicator: true,
					Icon:          true,
				}).Render(c.Context(), c.Response().BodyWriter())
			}
			return c.Redirect("/signin")
		}

		// Store user info in context for middleware to use
		c.Locals("userID", userID)
		c.Locals("userRole", user.Role)
		c.Locals("userEmail", user.Email)

		return c.Next()
	}
}

// RequireRole checks if the user has the required role
// Note: This is now a simple role check. For resource-based permissions, use authz.RequirePermission middleware
func RequireRole(requiredRole string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Check if user info is in context (set by RequireAuth)
		userRole := c.Locals("userRole")
		if userRole == nil {
			return c.Status(fiber.StatusUnauthorized).SendString("Authentication required")
		}

		roleStr := userRole.(string)

		// Check if user has the required role or a higher role
		// Role hierarchy: dev < admin < manager < ceo
		roleLevel := map[string]int{
			authz.RoleDev:     1,
			authz.RoleAdmin:   2,
			authz.RoleManager: 3,
			authz.RoleCEO:     4,
		}

		userLevel := roleLevel[roleStr]
		requiredLevel := roleLevel[requiredRole]

		if userLevel < requiredLevel {
			// Return toast for HTMX requests
			if c.Get("HX-Requested-With") == "true" || c.Get("HX-Request") == "true" {
				c.Set("Content-Type", "text/html")
				return toast.Toast(toast.Props{
					Title:         "Access denied",
					Description:   "You don't have permission to access this page",
					Variant:       toast.VariantError,
					Position:      toast.PositionTopLeft,
					Duration:      5000,
					Dismissible:   true,
					ShowIndicator: true,
					Icon:          true,
				}).Render(c.Context(), c.Response().BodyWriter())
			}
			return c.Redirect("/access-denied")
		}

		return c.Next()
	}
}

// RequirePermission checks if the user has a specific permission
func RequirePermission(permissionCheck func(role string) bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userRole := c.Locals("userRole")
		if userRole == nil {
			return c.Status(fiber.StatusUnauthorized).SendString("Authentication required")
		}

		roleStr := userRole.(string)
		if !permissionCheck(roleStr) {
			// Return toast for HTMX requests
			if c.Get("HX-Requested-With") == "true" || c.Get("HX-Request") == "true" {
				c.Set("Content-Type", "text/html")
				return toast.Toast(toast.Props{
					Title:         "Access denied",
					Description:   "You don't have permission to access this page",
					Variant:       toast.VariantError,
					Position:      toast.PositionTopLeft,
					Duration:      5000,
					Dismissible:   true,
					ShowIndicator: true,
					Icon:          true,
				}).Render(c.Context(), c.Response().BodyWriter())
			}
			return c.Redirect("/access-denied")
		}

		return c.Next()
	}
}
