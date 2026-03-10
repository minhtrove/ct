// Package page defines HTTP handlers for the web application.
package page

import (
	"github.com/gofiber/fiber/v2"

	"github.com/minhtranin/ct/internal/render"
	view "github.com/minhtranin/ct/internal/view/components"
	"github.com/minhtranin/ct/internal/view/layouts"
)

func Story(f *fiber.Ctx) error {
	// Get user from session
	user, err := getUser(f)
	if err != nil {
		return f.Redirect("/signin")
	}

	// Get unread notification count
	unreadCount := getUnreadNotificationCount(user.ID)

	return render.HTML(
		f,
		layouts.Dashboard("Story", view.StoryPage(), false, user.Email, user.Role, f.Path(), unreadCount),
	)
}
