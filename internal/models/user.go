// Package models defines database models for the application
package models

import (
	"time"
)

// User represents a user in the system
type User struct {
	ID           int64     `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Name         string    `json:"name"`
	Role         string    `json:"role"` // RBAC role
	CompanyID    int64     `json:"company_id"`
	AvatarFileID int64     `json:"avatar_file_id,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	LastLoginAt  time.Time `json:"last_login_at"`
	// Email verification
	EmailVerified   bool      `json:"email_verified"`
	VerifyToken     string    `json:"-"`
	VerifyExpiresAt time.Time `json:"-"`
	LastEmailSentAt time.Time `json:"-"`
	// Password reset
	ResetToken     string    `json:"-"`
	ResetExpiresAt time.Time `json:"-"`
}
