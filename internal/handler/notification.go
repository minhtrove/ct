package handler

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/minhtranin/ct/internal/notification"
	"github.com/minhtranin/ct/internal/render"
	notificationView "github.com/minhtranin/ct/internal/view/shared/notification"
)

// notificationService holds the notification service instance
var notificationService *notification.Service

// SetNotificationService sets the notification service for handlers
func SetNotificationService(s *notification.Service) {
	notificationService = s
}

// GetNotificationService returns the notification service
func GetNotificationService() *notification.Service {
	return notificationService
}

// GetNotifications handles GET /api/notifications
// Returns paginated notifications for the current user
// Returns HTML partial for HTMX requests, JSON for API requests
func GetNotifications(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	page, _ := strconv.Atoi(c.Query("page", "1"))
	pageSize, _ := strconv.Atoi(c.Query("page_size", "10"))

	result, err := notificationService.GetByUserID(user.ID, page, pageSize)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get notifications"})
	}

	// Return HTML partial for HTMX requests
	if IsHTMXRequest(c) {
		// Convert to view model
		items := make([]notificationView.NotificationItem, len(result.Notifications))
		for i, n := range result.Notifications {
			items[i] = notificationView.NotificationItem{
				ID:      n.ID,
				Title:   n.Title,
				Message: n.Message,
				Type:    n.Type,
				Link:    n.Link,
				IsRead:  n.IsRead,
				TimeAgo: timeAgo(n.CreatedAt),
			}
		}

		return render.HTML(c, notificationView.NotificationList(notificationView.BellDropdownProps{
			Notifications: items,
			UnreadCount:   result.UnreadCount,
			HasMore:       result.HasMore,
			Page:          result.Page,
		}))
	}

	return c.JSON(result)
}

// GetUnreadNotificationCount handles GET /api/notifications/unread-count
// Returns the count of unread notifications
func GetUnreadNotificationCount(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	count, err := notificationService.GetUnreadCount(user.ID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to get unread count"})
	}

	return c.JSON(fiber.Map{"unread_count": count})
}

// MarkNotificationAsRead handles POST /api/notifications/:id/read
func MarkNotificationAsRead(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	notificationID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid notification ID"})
	}

	if err := notificationService.MarkAsRead(notificationID, user.ID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to mark as read"})
	}

	return c.JSON(fiber.Map{"success": true})
}

// MarkAllNotificationsAsRead handles POST /api/notifications/read-all
func MarkAllNotificationsAsRead(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	if err := notificationService.MarkAllAsRead(user.ID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to mark all as read"})
	}

	return c.JSON(fiber.Map{"success": true})
}

// DeleteNotification handles DELETE /api/notifications/:id
func DeleteNotification(c *fiber.Ctx) error {
	user, err := getUserFromSession(c)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized"})
	}

	notificationID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid notification ID"})
	}

	if err := notificationService.Delete(notificationID, user.ID); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Failed to delete notification"})
	}

	return c.JSON(fiber.Map{"success": true})
}

// timeAgo returns a human-readable relative time string
func timeAgo(t time.Time) string {
	now := time.Now()
	diff := now.Sub(t)

	switch {
	case diff < time.Minute:
		return "Just now"
	case diff < time.Hour:
		mins := int(diff.Minutes())
		if mins == 1 {
			return "1 minute ago"
		}
		return strconv.Itoa(mins) + " minutes ago"
	case diff < 24*time.Hour:
		hours := int(diff.Hours())
		if hours == 1 {
			return "1 hour ago"
		}
		return strconv.Itoa(hours) + " hours ago"
	case diff < 7*24*time.Hour:
		days := int(diff.Hours() / 24)
		if days == 1 {
			return "Yesterday"
		}
		return strconv.Itoa(days) + " days ago"
	case diff < 30*24*time.Hour:
		weeks := int(diff.Hours() / 24 / 7)
		if weeks == 1 {
			return "1 week ago"
		}
		return strconv.Itoa(weeks) + " weeks ago"
	default:
		return t.Format("Jan 2, 2006")
	}
}
