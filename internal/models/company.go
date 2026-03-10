// Package models defines database models for the application
package models

import (
	"time"
)

// Company represents a company in the system
type Company struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Phone     string    `json:"phone"`
	Address   string    `json:"address"`
	Currency  string    `json:"currency"` // Default currency (USD, VND, etc.)
	Timezone  string    `json:"timezone"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// NewCompany creates a new company with defaults
func NewCompany(name string) *Company {
	now := time.Now()
	return &Company{
		Name:      name,
		Currency:  "VND",
		Timezone:  "UTC",
		IsActive:  true,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
