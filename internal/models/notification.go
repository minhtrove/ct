// Package models defines database models for the application
package models

import (
	"time"
)

// Notification types
const (
	NotificationTypeBudgetAlert        = "budget_alert"
	NotificationTypeDailyReport        = "daily_report"
	NotificationTypeTransactionCreated = "transaction_created"
	NotificationTypeApprovalResult     = "approval_result"
)

// NotificationTypes returns all valid notification types
func NotificationTypes() []string {
	return []string{
		NotificationTypeBudgetAlert,
		NotificationTypeDailyReport,
		NotificationTypeTransactionCreated,
		NotificationTypeApprovalResult,
	}
}

// NotificationTypeDisplayNames provides human-readable names for notification types
var NotificationTypeDisplayNames = map[string]string{
	NotificationTypeBudgetAlert:        "Budget Alert",
	NotificationTypeDailyReport:        "Daily Report",
	NotificationTypeTransactionCreated: "Transaction Created",
	NotificationTypeApprovalResult:     "Approval Result",
}

// NotificationTypeDisplayName returns the display name for a notification type
func NotificationTypeDisplayName(notificationType string) string {
	if name, ok := NotificationTypeDisplayNames[notificationType]; ok {
		return name
	}
	return notificationType
}

// Notification represents an in-app notification
type Notification struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	CompanyID int64     `json:"company_id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	Type      string    `json:"type"` // budget_alert, daily_report, transaction_created, approval_result
	Link      string    `json:"link,omitempty"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

// NotificationPolicy defines which notification types are enabled for each role
type NotificationPolicy struct {
	ID               int64     `json:"id"`
	Role             string    `json:"role"`
	NotificationType string    `json:"notification_type"`
	Enabled          bool      `json:"enabled"`
	CreatedAt        time.Time `json:"created_at"`
}

// DefaultNotificationPolicies returns the default notification settings for each role
// This is used to seed the database on first run
func DefaultNotificationPolicies() []NotificationPolicy {
	return []NotificationPolicy{
		// super_admin - all notifications enabled
		{Role: "super_admin", NotificationType: NotificationTypeBudgetAlert, Enabled: true},
		{Role: "super_admin", NotificationType: NotificationTypeDailyReport, Enabled: true},
		{Role: "super_admin", NotificationType: NotificationTypeTransactionCreated, Enabled: true},
		{Role: "super_admin", NotificationType: NotificationTypeApprovalResult, Enabled: true},

		// ceo - all notifications enabled
		{Role: "ceo", NotificationType: NotificationTypeBudgetAlert, Enabled: true},
		{Role: "ceo", NotificationType: NotificationTypeDailyReport, Enabled: true},
		{Role: "ceo", NotificationType: NotificationTypeTransactionCreated, Enabled: true},
		{Role: "ceo", NotificationType: NotificationTypeApprovalResult, Enabled: true},

		// manager - all notifications enabled
		{Role: "manager", NotificationType: NotificationTypeBudgetAlert, Enabled: true},
		{Role: "manager", NotificationType: NotificationTypeDailyReport, Enabled: true},
		{Role: "manager", NotificationType: NotificationTypeTransactionCreated, Enabled: true},
		{Role: "manager", NotificationType: NotificationTypeApprovalResult, Enabled: true},

		// admin - budget_alert, daily_report, approval_result enabled
		{Role: "admin", NotificationType: NotificationTypeBudgetAlert, Enabled: true},
		{Role: "admin", NotificationType: NotificationTypeDailyReport, Enabled: true},
		{Role: "admin", NotificationType: NotificationTypeTransactionCreated, Enabled: false},
		{Role: "admin", NotificationType: NotificationTypeApprovalResult, Enabled: true},

		// dev - only approval_result enabled
		{Role: "dev", NotificationType: NotificationTypeBudgetAlert, Enabled: false},
		{Role: "dev", NotificationType: NotificationTypeDailyReport, Enabled: false},
		{Role: "dev", NotificationType: NotificationTypeTransactionCreated, Enabled: false},
		{Role: "dev", NotificationType: NotificationTypeApprovalResult, Enabled: true},
	}
}

// NotificationListResult holds paginated notification results
type NotificationListResult struct {
	Notifications []Notification `json:"notifications"`
	Total         int            `json:"total"`
	UnreadCount   int            `json:"unread_count"`
	Page          int            `json:"page"`
	PageSize      int            `json:"page_size"`
	HasMore       bool           `json:"has_more"`
}
