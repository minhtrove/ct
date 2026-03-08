// Package report provides daily report generation
package report

import (
	"time"
)

// DailyReportData contains data for the daily report
type DailyReportData struct {
	CompanyID   int64
	CompanyName string
	ReportDate  time.Time
	DateRange   string // "Jan 2, 2006"
	GeneratedAt time.Time

	// Summary metrics
	TotalIncome      float64
	TotalExpenses    float64
	TotalTransfers   float64
	NetChange        float64
	TransactionCount int

	// Budget summary
	BudgetsExceeded int
	BudgetsWarning  int // > 80% spent
	BudgetsHealthy  int

	// Approved transactions list
	ApprovedTransactions []ApprovedTransaction

	// Budget details
	Budgets []BudgetStatus

	// Flag for no activity
	NoActivity bool
}

// ApprovedTransaction represents an approved transaction in the report
type ApprovedTransaction struct {
	ID              int64
	Type            string
	Amount          float64
	Description     string
	CategoryName    string
	FromAccountName string
	ToAccountName   string
	CreatedByName   string
	ApprovedByName  string
	ApprovedAt      time.Time
}

// BudgetStatus represents a budget's current status in the report
type BudgetStatus struct {
	ID           int64
	Name         string
	CategoryName string
	Amount       float64
	Spent        float64
	Remaining    float64
	PercentUsed  float64
	Status       string // "healthy", "warning", "exceeded"
}

// FormatAmount formats a float amount to VND currency string
func FormatAmount(amount float64) string {
	negative := amount < 0
	if negative {
		amount = -amount
	}
	intPart := int64(amount)
	if intPart == 0 {
		if negative {
			return "-0 ₫"
		}
		return "0 ₫"
	}
	// Add dot separators (Vietnamese style)
	result := ""
	for i := 0; intPart > 0; i++ {
		if i > 0 && i%3 == 0 {
			result = "." + result
		}
		result = string(rune('0'+intPart%10)) + result
		intPart /= 10
	}
	if negative {
		return "-" + result + " ₫"
	}
	return result + " ₫"
}
