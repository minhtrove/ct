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

// NotificationListResult holds paginated notification results
type NotificationListResult struct {
	Notifications []Notification `json:"notifications"`
	Total         int            `json:"total"`
	UnreadCount   int            `json:"unread_count"`
	Page          int            `json:"page"`
	PageSize      int            `json:"page_size"`
	HasMore       bool           `json:"has_more"`
}
