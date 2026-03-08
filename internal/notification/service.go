// Package notification provides notification management services
package notification

import (
	"database/sql"
	"strconv"
	"time"

	"github.com/minhtranin/ct/internal/logger"
	"github.com/minhtranin/ct/internal/models"
)

// Service handles notification operations
type Service struct {
	db *sql.DB
}

// NewService creates a new notification service
func NewService(db *sql.DB) *Service {
	return &Service{db: db}
}

// Create creates a new notification for a user
func (s *Service) Create(userID, companyID int64, title, message, notificationType, link string) (*models.Notification, error) {
	now := time.Now()

	result, err := s.db.Exec(`
		INSERT INTO notifications (user_id, company_id, title, message, type, link, is_read, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 0, ?)
	`, userID, companyID, title, message, notificationType, link, now)
	if err != nil {
		logger.Error("Notification", "Failed to create notification: "+err.Error())
		return nil, err
	}

	id, _ := result.LastInsertId()
	return &models.Notification{
		ID:        id,
		UserID:    userID,
		CompanyID: companyID,
		Title:     title,
		Message:   message,
		Type:      notificationType,
		Link:      link,
		IsRead:    false,
		CreatedAt: now,
	}, nil
}

// CreateForRole creates notifications for all users with a specific role in a company
// It respects notification policies - only creates if the role has that notification type enabled
func (s *Service) CreateForRole(companyID int64, role, title, message, notificationType, link string) error {
	// First check if this notification type is enabled for this role
	if !s.IsNotificationEnabledForRole(role, notificationType) {
		return nil // Silently skip - policy disabled
	}

	// Find all users with this role in this company
	rows, err := s.db.Query(`
		SELECT id FROM users WHERE company_id = ? AND role = ?
	`, companyID, role)
	if err != nil {
		return err
	}
	defer rows.Close()

	now := time.Now()
	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			continue
		}

		s.db.Exec(`
			INSERT INTO notifications (user_id, company_id, title, message, type, link, is_read, created_at)
			VALUES (?, ?, ?, ?, ?, ?, 0, ?)
		`, userID, companyID, title, message, notificationType, link, now)
	}

	return nil
}

// CreateForRoles creates notifications for multiple roles
func (s *Service) CreateForRoles(companyID int64, roles []string, title, message, notificationType, link string) error {
	for _, role := range roles {
		if err := s.CreateForRole(companyID, role, title, message, notificationType, link); err != nil {
			logger.Error("Notification", "Failed to create notification for role "+role+": "+err.Error())
		}
	}
	return nil
}

// CreateForUser creates a notification for a specific user if the notification type is enabled for their role
func (s *Service) CreateForUser(userID, companyID int64, userRole, title, message, notificationType, link string) (*models.Notification, error) {
	// Check if this notification type is enabled for the user's role
	if !s.IsNotificationEnabledForRole(userRole, notificationType) {
		return nil, nil // Silently skip - policy disabled
	}

	return s.Create(userID, companyID, title, message, notificationType, link)
}

// GetByUserID retrieves notifications for a user with pagination
func (s *Service) GetByUserID(userID int64, page, pageSize int) (*models.NotificationListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	offset := (page - 1) * pageSize

	// Get total count
	var total int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM notifications WHERE user_id = ?
	`, userID).Scan(&total)
	if err != nil {
		return nil, err
	}

	// Get unread count
	var unreadCount int
	err = s.db.QueryRow(`
		SELECT COUNT(*) FROM notifications WHERE user_id = ? AND is_read = 0
	`, userID).Scan(&unreadCount)
	if err != nil {
		return nil, err
	}

	// Get notifications
	rows, err := s.db.Query(`
		SELECT id, user_id, company_id, title, message, type, COALESCE(link, ''), is_read, created_at
		FROM notifications
		WHERE user_id = ?
		ORDER BY created_at DESC
		LIMIT ? OFFSET ?
	`, userID, pageSize, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var notifications []models.Notification
	for rows.Next() {
		var n models.Notification
		var isRead int
		if err := rows.Scan(&n.ID, &n.UserID, &n.CompanyID, &n.Title, &n.Message, &n.Type, &n.Link, &isRead, &n.CreatedAt); err != nil {
			continue
		}
		n.IsRead = isRead == 1
		notifications = append(notifications, n)
	}

	return &models.NotificationListResult{
		Notifications: notifications,
		Total:         total,
		UnreadCount:   unreadCount,
		Page:          page,
		PageSize:      pageSize,
		HasMore:       offset+len(notifications) < total,
	}, nil
}

// GetUnreadCount returns the count of unread notifications for a user
func (s *Service) GetUnreadCount(userID int64) (int, error) {
	var count int
	err := s.db.QueryRow(`
		SELECT COUNT(*) FROM notifications WHERE user_id = ? AND is_read = 0
	`, userID).Scan(&count)
	return count, err
}

// MarkAsRead marks a notification as read
func (s *Service) MarkAsRead(notificationID, userID int64) error {
	_, err := s.db.Exec(`
		UPDATE notifications SET is_read = 1 WHERE id = ? AND user_id = ?
	`, notificationID, userID)
	return err
}

// MarkAllAsRead marks all notifications as read for a user
func (s *Service) MarkAllAsRead(userID int64) error {
	_, err := s.db.Exec(`
		UPDATE notifications SET is_read = 1 WHERE user_id = ? AND is_read = 0
	`, userID)
	return err
}

// Delete deletes a notification
func (s *Service) Delete(notificationID, userID int64) error {
	_, err := s.db.Exec(`
		DELETE FROM notifications WHERE id = ? AND user_id = ?
	`, notificationID, userID)
	return err
}

// DeleteOldNotifications deletes notifications older than the specified number of days
func (s *Service) DeleteOldNotifications(retentionDays int) (int64, error) {
	cutoff := time.Now().AddDate(0, 0, -retentionDays)

	result, err := s.db.Exec(`
		DELETE FROM notifications WHERE created_at < ?
	`, cutoff)
	if err != nil {
		return 0, err
	}

	return result.RowsAffected()
}

// ==================== Notification Policy Methods ====================

// GetNotificationPolicies retrieves all notification policies
func (s *Service) GetNotificationPolicies() ([]models.NotificationPolicy, error) {
	rows, err := s.db.Query(`
		SELECT id, role, notification_type, enabled, created_at
		FROM notification_policies
		ORDER BY role, notification_type
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var policies []models.NotificationPolicy
	for rows.Next() {
		var p models.NotificationPolicy
		var enabled int
		if err := rows.Scan(&p.ID, &p.Role, &p.NotificationType, &enabled, &p.CreatedAt); err != nil {
			continue
		}
		p.Enabled = enabled == 1
		policies = append(policies, p)
	}

	return policies, nil
}

// GetPoliciesForRole retrieves notification policies for a specific role
func (s *Service) GetPoliciesForRole(role string) ([]models.NotificationPolicy, error) {
	rows, err := s.db.Query(`
		SELECT id, role, notification_type, enabled, created_at
		FROM notification_policies
		WHERE role = ?
		ORDER BY notification_type
	`, role)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var policies []models.NotificationPolicy
	for rows.Next() {
		var p models.NotificationPolicy
		var enabled int
		if err := rows.Scan(&p.ID, &p.Role, &p.NotificationType, &enabled, &p.CreatedAt); err != nil {
			continue
		}
		p.Enabled = enabled == 1
		policies = append(policies, p)
	}

	return policies, nil
}

// IsNotificationEnabledForRole checks if a notification type is enabled for a role
func (s *Service) IsNotificationEnabledForRole(role, notificationType string) bool {
	var enabled int
	err := s.db.QueryRow(`
		SELECT enabled FROM notification_policies
		WHERE role = ? AND notification_type = ?
	`, role, notificationType).Scan(&enabled)

	if err != nil {
		// If no policy found, check defaults
		defaults := models.DefaultNotificationPolicies()
		for _, p := range defaults {
			if p.Role == role && p.NotificationType == notificationType {
				return p.Enabled
			}
		}
		return false
	}

	return enabled == 1
}

// UpdateNotificationPolicy updates or creates a notification policy
func (s *Service) UpdateNotificationPolicy(role, notificationType string, enabled bool) error {
	enabledInt := 0
	if enabled {
		enabledInt = 1
	}

	// Try update first
	result, err := s.db.Exec(`
		UPDATE notification_policies SET enabled = ?
		WHERE role = ? AND notification_type = ?
	`, enabledInt, role, notificationType)
	if err != nil {
		return err
	}

	rowsAffected, _ := result.RowsAffected()
	if rowsAffected == 0 {
		// Insert new policy
		_, err = s.db.Exec(`
			INSERT INTO notification_policies (role, notification_type, enabled, created_at)
			VALUES (?, ?, ?, ?)
		`, role, notificationType, enabledInt, time.Now())
		return err
	}

	return nil
}

// SeedDefaultPolicies seeds the default notification policies if they don't exist
func (s *Service) SeedDefaultPolicies() error {
	defaults := models.DefaultNotificationPolicies()

	for _, p := range defaults {
		enabledInt := 0
		if p.Enabled {
			enabledInt = 1
		}

		// Use INSERT OR IGNORE to not overwrite existing policies
		_, err := s.db.Exec(`
			INSERT OR IGNORE INTO notification_policies (role, notification_type, enabled, created_at)
			VALUES (?, ?, ?, ?)
		`, p.Role, p.NotificationType, enabledInt, time.Now())
		if err != nil {
			logger.Error("Notification", "Failed to seed policy: "+err.Error())
		}
	}

	return nil
}

// ==================== Helper Methods for Specific Notification Types ====================

// NotifyBudgetExceeded sends budget exceeded notifications
func (s *Service) NotifyBudgetExceeded(companyID int64, budgetName string, budgetAmount, spent float64, link string) {
	title := "Budget Exceeded"
	message := budgetName + " has exceeded its limit. Spent: $" + formatAmount(spent) + " / Budget: $" + formatAmount(budgetAmount)

	// Notify all roles that have budget_alert enabled
	for _, role := range []string{"super_admin", "ceo", "manager", "admin", "dev"} {
		s.CreateForRole(companyID, role, title, message, models.NotificationTypeBudgetAlert, link)
	}
}

// NotifyTransactionCreated sends transaction created notifications
func (s *Service) NotifyTransactionCreated(companyID int64, creatorName string, txnType string, amount float64, link string) {
	title := "New Transaction"
	message := creatorName + " created a new " + txnType + " transaction for $" + formatAmount(amount)

	// Notify all roles that have transaction_created enabled
	for _, role := range []string{"super_admin", "ceo", "manager", "admin", "dev"} {
		s.CreateForRole(companyID, role, title, message, models.NotificationTypeTransactionCreated, link)
	}
}

// NotifyTransactionApproved sends approval result notifications to the transaction creator
func (s *Service) NotifyTransactionApproved(userID, companyID int64, userRole, approverName string, txnType string, amount float64, link string) {
	title := "Transaction Approved"
	message := approverName + " approved your " + txnType + " transaction for $" + formatAmount(amount)

	s.CreateForUser(userID, companyID, userRole, title, message, models.NotificationTypeApprovalResult, link)
}

// NotifyTransactionRejected sends rejection notifications to the transaction creator
func (s *Service) NotifyTransactionRejected(userID, companyID int64, userRole, approverName string, txnType string, amount float64, reason, link string) {
	title := "Transaction Rejected"
	message := approverName + " rejected your " + txnType + " transaction for $" + formatAmount(amount)
	if reason != "" {
		message += ". Reason: " + reason
	}

	s.CreateForUser(userID, companyID, userRole, title, message, models.NotificationTypeApprovalResult, link)
}

// NotifyDailyReportReady sends daily report notifications
func (s *Service) NotifyDailyReportReady(companyID int64, reportDate time.Time, link string) {
	title := "Daily Report Ready"
	message := "Your daily financial report for " + reportDate.Format("Jan 2, 2006") + " is ready to view."

	// Notify all roles that have daily_report enabled
	for _, role := range []string{"super_admin", "ceo", "manager", "admin", "dev"} {
		s.CreateForRole(companyID, role, title, message, models.NotificationTypeDailyReport, link)
	}
}

// formatAmount formats a float amount to 2 decimal places
func formatAmount(amount float64) string {
	return strconv.FormatFloat(amount, 'f', 2, 64)
}
