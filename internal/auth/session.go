// Package auth handles session management
package auth

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/models"
)

// SessionManager handles user sessions
type SessionManager struct{}

// NewSessionManager creates a new session manager
func NewSessionManager() *SessionManager {
	return &SessionManager{}
}

// SetSession sets the user session cookie
func (s *SessionManager) SetSession(c *fiber.Ctx, user *models.User) error {
	c.Cookie(&fiber.Cookie{
		Name:     "user_id",
		Value:    strconv.FormatInt(user.ID, 10),
		HTTPOnly: true,
		Secure:   c.Protocol() == "https", // Only use HTTPS in production
		SameSite: "lax",
		MaxAge:   86400 * 7, // 7 days
	})
	return nil
}

// GetSession retrieves the current user ID from session
func (s *SessionManager) GetSession(c *fiber.Ctx) (int64, error) {
	userIDStr := c.Cookies("user_id")
	if userIDStr == "" {
		return 0, fiber.NewError(fiber.StatusUnauthorized, "Not authenticated")
	}

	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		return 0, fiber.NewError(fiber.StatusUnauthorized, "Invalid session")
	}

	return userID, nil
}

// ClearSession removes the user session cookie
func (s *SessionManager) ClearSession(c *fiber.Ctx) error {
	c.Cookie(&fiber.Cookie{
		Name:     "user_id",
		Value:    "",
		Expires:  time.Now().Add(-24 * time.Hour),
		HTTPOnly: true,
		SameSite: "lax",
	})
	return nil
}

// IsAuthenticated checks if user is authenticated
func (s *SessionManager) IsAuthenticated(c *fiber.Ctx) bool {
	_, err := s.GetSession(c)
	return err == nil
}
