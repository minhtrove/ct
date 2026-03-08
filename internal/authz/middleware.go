// Package authz provides Casbin-based authorization for the application
package authz

import (
	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/view/shared/toast"
)

// FiberMiddleware creates a Fiber middleware that checks Casbin permissions
func FiberMiddleware(resource, action string) fiber.Handler {
	return func(c *fiber.Ctx) error {
		// Get user role from context (set by RequireAuth middleware)
		userRole := c.Locals("userRole")
		if userRole == nil {
			return handleUnauthorized(c, "Authentication required")
		}

		roleStr := userRole.(string)

		// Check permission using Casbin
		allowed, err := Enforce(roleStr, resource, action)
		if err != nil {
			return handleError(c, "Authorization error")
		}

		if !allowed {
			return handleForbidden(c, "You don't have permission to access this resource")
		}

		return c.Next()
	}
}

// RequirePermission creates a middleware that checks if user has specific permission
func RequirePermission(resource, action string) fiber.Handler {
	return FiberMiddleware(resource, action)
}

// RequireAnyPermission creates a middleware that allows access if user has ANY of the permissions
func RequireAnyPermission(permissions ...struct{ Resource, Action string }) fiber.Handler {
	return func(c *fiber.Ctx) error {
		userRole := c.Locals("userRole")
		if userRole == nil {
			return handleUnauthorized(c, "Authentication required")
		}

		roleStr := userRole.(string)

		// Check if user has ANY of the required permissions
		for _, p := range permissions {
			allowed, err := Enforce(roleStr, p.Resource, p.Action)
			if err == nil && allowed {
				return c.Next()
			}
		}

		return handleForbidden(c, "You don't have permission to access this resource")
	}
}

// handleUnauthorized returns an unauthorized response
func handleUnauthorized(c *fiber.Ctx, message string) error {
	if isHTMXRequest(c) {
		c.Set("Content-Type", "text/html")
		return toast.Toast(toast.Props{
			Title:         "Authentication required",
			Description:   message,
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

// handleForbidden returns a forbidden response
func handleForbidden(c *fiber.Ctx, message string) error {
	if isHTMXRequest(c) {
		c.Set("Content-Type", "text/html")
		return toast.Toast(toast.Props{
			Title:         "Access denied",
			Description:   message,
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

// handleError returns an error response
func handleError(c *fiber.Ctx, message string) error {
	if isHTMXRequest(c) {
		c.Set("Content-Type", "text/html")
		return toast.Toast(toast.Props{
			Title:         "Error",
			Description:   message,
			Variant:       toast.VariantError,
			Position:      toast.PositionTopLeft,
			Duration:      5000,
			Dismissible:   true,
			ShowIndicator: true,
			Icon:          true,
		}).Render(c.Context(), c.Response().BodyWriter())
	}
	return c.Status(fiber.StatusInternalServerError).SendString(message)
}

// isHTMXRequest checks if the request is an HTMX request
func isHTMXRequest(c *fiber.Ctx) bool {
	return c.Get("HX-Requested-With") == "true" || c.Get("HX-Request") == "true"
}
