// Package handler provides HTTP handlers for the application
package handler

import (
	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/view/shared/toast"
)

// ToastSuccess renders a success toast notification (no refresh)
func ToastSuccess(c *fiber.Ctx, title, message string) error {
	c.Set("Content-Type", "text/html")
	// Set HX-Trigger header to signal success to HTMX
	c.Set("HX-Trigger", "showSuccessToast")
	return toast.Toast(toast.Props{
		Title:         title,
		Description:   message,
		Variant:       toast.VariantSuccess,
		Position:      toast.PositionTopRight,
		Duration:      4000,
		Dismissible:   true,
		ShowIndicator: true,
		Icon:          true,
	}).Render(c.Context(), c.Response().BodyWriter())
}

// ToastSuccessWithRefresh renders a success toast, closes dialogs, and refreshes the page
func ToastSuccessWithRefresh(c *fiber.Ctx, title, message string) error {
	c.Set("Content-Type", "text/html")
	// Set HX-Trigger header to signal success and trigger refresh
	c.Set("HX-Trigger", "closeDialogAndRefresh")
	return toast.Toast(toast.Props{
		Title:         title,
		Description:   message,
		Variant:       toast.VariantSuccess,
		Position:      toast.PositionTopRight,
		Duration:      4000,
		Dismissible:   true,
		ShowIndicator: true,
		Icon:          true,
	}).Render(c.Context(), c.Response().BodyWriter())
}

// ToastError renders an error toast notification
func ToastError(c *fiber.Ctx, title, message string) error {
	c.Set("Content-Type", "text/html")
	return toast.Toast(toast.Props{
		Title:         title,
		Description:   message,
		Variant:       toast.VariantError,
		Position:      toast.PositionTopRight,
		Duration:      5000,
		Dismissible:   true,
		ShowIndicator: true,
		Icon:          true,
	}).Render(c.Context(), c.Response().BodyWriter())
}

// ToastWarning renders a warning toast notification
func ToastWarning(c *fiber.Ctx, title, message string) error {
	c.Set("Content-Type", "text/html")
	return toast.Toast(toast.Props{
		Title:         title,
		Description:   message,
		Variant:       toast.VariantWarning,
		Position:      toast.PositionTopRight,
		Duration:      4000,
		Dismissible:   true,
		ShowIndicator: true,
		Icon:          true,
	}).Render(c.Context(), c.Response().BodyWriter())
}

// ToastInfo renders an info toast notification
func ToastInfo(c *fiber.Ctx, title, message string) error {
	c.Set("Content-Type", "text/html")
	return toast.Toast(toast.Props{
		Title:         title,
		Description:   message,
		Variant:       toast.VariantInfo,
		Position:      toast.PositionTopRight,
		Duration:      4000,
		Dismissible:   true,
		ShowIndicator: true,
		Icon:          true,
	}).Render(c.Context(), c.Response().BodyWriter())
}

// IsHTMXRequest checks if the request is from HTMX
func IsHTMXRequest(c *fiber.Ctx) bool {
	return c.Get("HX-Request") == "true"
}

// RespondWithToastOrRedirect handles response based on request type
// For HTMX requests, returns a toast with dialog close and page refresh; for regular requests, redirects
func RespondWithToastOrRedirect(c *fiber.Ctx, redirectURL string, isSuccess bool, title, message string) error {
	if IsHTMXRequest(c) {
		if isSuccess {
			// Return toast, close dialogs, and refresh page
			return ToastSuccessWithRefresh(c, title, message)
		}
		return ToastError(c, title, message)
	}

	// Regular request - redirect with query params
	separator := "?"
	if len(redirectURL) > 0 && redirectURL[len(redirectURL)-1] == '?' {
		separator = ""
	}
	if isSuccess {
		return c.Redirect(redirectURL + separator + "success=" + message)
	}
	return c.Redirect(redirectURL + separator + "error=" + message)
}
