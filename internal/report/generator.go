// Package report provides daily report generation
package report

import (
	"database/sql"
	"fmt"
	"html/template"
	"os"
	"path/filepath"
	"time"

	"github.com/minhtranin/ct/internal/logger"
)

// Generator generates daily reports
type Generator struct {
	db *sql.DB
}

// NewGenerator creates a new report generator
func NewGenerator(db *sql.DB) *Generator {
	return &Generator{db: db}
}

// GenerateDailyReport generates a daily report for a company
func (g *Generator) GenerateDailyReport(companyID int64, reportDate time.Time) (*DailyReportData, string, error) {
	// Define the time range for the report day
	startOfDay := time.Date(reportDate.Year(), reportDate.Month(), reportDate.Day(), 0, 0, 0, 0, reportDate.Location())
	endOfDay := time.Date(reportDate.Year(), reportDate.Month(), reportDate.Day(), 23, 59, 59, 999999999, reportDate.Location())

	// Get company name
	var companyName string
	err := g.db.QueryRow(`SELECT name FROM companies WHERE id = ?`, companyID).Scan(&companyName)
	if err != nil {
		companyName = fmt.Sprintf("Company #%d", companyID)
	}

	data := &DailyReportData{
		CompanyID:   companyID,
		CompanyName: companyName,
		ReportDate:  reportDate,
		DateRange:   reportDate.Format("Jan 2, 2006"),
		GeneratedAt: time.Now(),
	}

	// Get approved transactions for the day
	rows, err := g.db.Query(`
		SELECT 
			t.id, t.type, t.amount, COALESCE(t.description, ''),
			COALESCE(c.name, ''), 
			COALESCE(fa.name, ''),
			COALESCE(ta.name, ''),
			COALESCE(t.created_by_name, ''),
			COALESCE(u.name, ''),
			t.approved_at
		FROM transactions t
		LEFT JOIN categories c ON t.category_id = c.id
		LEFT JOIN accounts fa ON t.from_account_id = fa.id
		LEFT JOIN accounts ta ON t.to_account_id = ta.id
		LEFT JOIN users u ON t.approved_by_id = u.id
		WHERE t.company_id = ? 
		  AND t.status = 'approved'
		  AND t.approved_at >= ? 
		  AND t.approved_at <= ?
		ORDER BY t.approved_at DESC
	`, companyID, startOfDay, endOfDay)
	if err != nil {
		return nil, "", fmt.Errorf("failed to query transactions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var txn ApprovedTransaction
		var approvedAt sql.NullTime
		if err := rows.Scan(
			&txn.ID, &txn.Type, &txn.Amount, &txn.Description,
			&txn.CategoryName, &txn.FromAccountName, &txn.ToAccountName,
			&txn.CreatedByName, &txn.ApprovedByName, &approvedAt,
		); err != nil {
			continue
		}
		if approvedAt.Valid {
			txn.ApprovedAt = approvedAt.Time
		}

		data.ApprovedTransactions = append(data.ApprovedTransactions, txn)

		// Calculate totals
		switch txn.Type {
		case "income":
			data.TotalIncome += txn.Amount
		case "expense":
			data.TotalExpenses += txn.Amount
		case "transfer":
			data.TotalTransfers += txn.Amount
		}
		data.TransactionCount++
	}

	data.NetChange = data.TotalIncome - data.TotalExpenses

	// Get budget status
	budgetRows, err := g.db.Query(`
		SELECT b.id, b.name, COALESCE(c.name, ''), b.amount, b.spent
		FROM budgets b
		LEFT JOIN categories c ON b.category_id = c.id
		WHERE b.company_id = ? AND b.is_active = 1
		ORDER BY b.name
	`, companyID)
	if err == nil {
		defer budgetRows.Close()
		for budgetRows.Next() {
			var budget BudgetStatus
			if err := budgetRows.Scan(&budget.ID, &budget.Name, &budget.CategoryName, &budget.Amount, &budget.Spent); err != nil {
				continue
			}

			budget.Remaining = budget.Amount - budget.Spent
			if budget.Amount > 0 {
				budget.PercentUsed = (budget.Spent / budget.Amount) * 100
			}

			if budget.Spent > budget.Amount {
				budget.Status = "exceeded"
				data.BudgetsExceeded++
			} else if budget.PercentUsed >= 80 {
				budget.Status = "warning"
				data.BudgetsWarning++
			} else {
				budget.Status = "healthy"
				data.BudgetsHealthy++
			}

			data.Budgets = append(data.Budgets, budget)
		}
	}

	// Check if there was any activity
	if data.TransactionCount == 0 && len(data.Budgets) == 0 {
		data.NoActivity = true
	}

	// Generate HTML report
	reportPath, err := g.generateHTMLReport(data)
	if err != nil {
		return data, "", fmt.Errorf("failed to generate HTML report: %w", err)
	}

	return data, reportPath, nil
}

// generateHTMLReport creates an HTML file for the report
func (g *Generator) generateHTMLReport(data *DailyReportData) (string, error) {
	// Create report directory
	reportDir := "static/reports/daily"
	if err := os.MkdirAll(reportDir, 0755); err != nil {
		return "", fmt.Errorf("failed to create report directory: %w", err)
	}

	// Generate filename
	filename := fmt.Sprintf("report_%d_%s.html", data.CompanyID, data.ReportDate.Format("2006-01-02"))
	reportPath := filepath.Join(reportDir, filename)

	// Create file
	file, err := os.Create(reportPath)
	if err != nil {
		return "", fmt.Errorf("failed to create report file: %w", err)
	}
	defer file.Close()

	// Generate HTML using template
	tmpl := template.Must(template.New("report").Funcs(template.FuncMap{
		"formatAmount": FormatAmount,
		"formatDate":   func(t time.Time) string { return t.Format("Jan 2, 2006 3:04 PM") },
		"formatTime":   func(t time.Time) string { return t.Format("3:04 PM") },
	}).Parse(reportTemplate))

	if err := tmpl.Execute(file, data); err != nil {
		return "", fmt.Errorf("failed to execute template: %w", err)
	}

	logger.Info("Report", "Generated daily report: "+reportPath)
	return "/" + reportPath, nil
}

// reportTemplate is the HTML template for daily reports
const reportTemplate = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Daily Financial Report - {{.DateRange}}</title>
    <style>
        * { box-sizing: border-box; margin: 0; padding: 0; }
        body { font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif; line-height: 1.6; color: #1f2937; background: #f9fafb; }
        .container { max-width: 900px; margin: 0 auto; padding: 24px; }
        .header { background: linear-gradient(135deg, #5D5CFF 0%, #4B5563 100%); color: white; padding: 32px; border-radius: 12px 12px 0 0; }
        .header h1 { font-size: 28px; font-weight: 700; margin-bottom: 8px; }
        .header p { opacity: 0.9; }
        .content { background: white; padding: 32px; border-radius: 0 0 12px 12px; box-shadow: 0 4px 6px rgba(0,0,0,0.05); }
        .section { margin-bottom: 32px; }
        .section-title { font-size: 18px; font-weight: 600; color: #374151; margin-bottom: 16px; padding-bottom: 8px; border-bottom: 2px solid #e5e7eb; }
        .summary-grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: 16px; }
        .summary-card { background: #f9fafb; padding: 20px; border-radius: 8px; }
        .summary-card.income { border-left: 4px solid #10b981; }
        .summary-card.expense { border-left: 4px solid #ef4444; }
        .summary-card.transfer { border-left: 4px solid #3b82f6; }
        .summary-card.net { border-left: 4px solid #8b5cf6; }
        .summary-label { font-size: 13px; color: #6b7280; text-transform: uppercase; letter-spacing: 0.5px; }
        .summary-value { font-size: 24px; font-weight: 700; color: #1f2937; }
        .summary-value.positive { color: #10b981; }
        .summary-value.negative { color: #ef4444; }
        table { width: 100%; border-collapse: collapse; }
        th, td { padding: 12px; text-align: left; border-bottom: 1px solid #e5e7eb; }
        th { background: #f9fafb; font-weight: 600; color: #374151; font-size: 13px; text-transform: uppercase; }
        tr:hover { background: #f9fafb; }
        .badge { display: inline-block; padding: 4px 10px; border-radius: 9999px; font-size: 12px; font-weight: 500; }
        .badge.income { background: #d1fae5; color: #065f46; }
        .badge.expense { background: #fee2e2; color: #991b1b; }
        .badge.transfer { background: #dbeafe; color: #1e40af; }
        .badge.healthy { background: #d1fae5; color: #065f46; }
        .badge.warning { background: #fef3c7; color: #92400e; }
        .badge.exceeded { background: #fee2e2; color: #991b1b; }
        .progress-bar { height: 8px; background: #e5e7eb; border-radius: 4px; overflow: hidden; }
        .progress-fill { height: 100%; border-radius: 4px; transition: width 0.3s; }
        .progress-fill.healthy { background: #10b981; }
        .progress-fill.warning { background: #f59e0b; }
        .progress-fill.exceeded { background: #ef4444; }
        .no-activity { text-align: center; padding: 48px; color: #6b7280; }
        .no-activity svg { width: 64px; height: 64px; margin-bottom: 16px; opacity: 0.5; }
        .footer { text-align: center; padding: 24px; color: #9ca3af; font-size: 13px; }
        .amount { font-family: 'SF Mono', Consolas, monospace; }
    </style>
</head>
<body>
    <div class="container">
        <div class="header">
            <h1>Daily Financial Report</h1>
            <p>{{.CompanyName}} • {{.DateRange}}</p>
        </div>
        <div class="content">
            {{if .NoActivity}}
            <div class="no-activity">
                <svg xmlns="http://www.w3.org/2000/svg" fill="none" viewBox="0 0 24 24" stroke="currentColor">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z" />
                </svg>
                <h3>No Activity</h3>
                <p>There were no approved transactions on {{.DateRange}}.</p>
            </div>
            {{else}}
            <!-- Summary Section -->
            <div class="section">
                <h2 class="section-title">Summary</h2>
                <div class="summary-grid">
                    <div class="summary-card income">
                        <div class="summary-label">Total Income</div>
                        <div class="summary-value positive amount">{{formatAmount .TotalIncome}}</div>
                    </div>
                    <div class="summary-card expense">
                        <div class="summary-label">Total Expenses</div>
                        <div class="summary-value negative amount">{{formatAmount .TotalExpenses}}</div>
                    </div>
                    <div class="summary-card transfer">
                        <div class="summary-label">Transfers</div>
                        <div class="summary-value amount">{{formatAmount .TotalTransfers}}</div>
                    </div>
                    <div class="summary-card net">
                        <div class="summary-label">Net Change</div>
                        <div class="summary-value {{if ge .NetChange 0.0}}positive{{else}}negative{{end}} amount">{{formatAmount .NetChange}}</div>
                    </div>
                </div>
            </div>

            <!-- Approved Transactions -->
            {{if .ApprovedTransactions}}
            <div class="section">
                <h2 class="section-title">Approved Transactions ({{.TransactionCount}})</h2>
                <table>
                    <thead>
                        <tr>
                            <th>Type</th>
                            <th>Amount</th>
                            <th>Description</th>
                            <th>Category</th>
                            <th>Approved By</th>
                            <th>Time</th>
                        </tr>
                    </thead>
                    <tbody>
                        {{range .ApprovedTransactions}}
                        <tr>
                            <td><span class="badge {{.Type}}">{{.Type}}</span></td>
                            <td class="amount">{{formatAmount .Amount}}</td>
                            <td>{{if .Description}}{{.Description}}{{else}}-{{end}}</td>
                            <td>{{if .CategoryName}}{{.CategoryName}}{{else}}-{{end}}</td>
                            <td>{{if .ApprovedByName}}{{.ApprovedByName}}{{else}}-{{end}}</td>
                            <td>{{formatTime .ApprovedAt}}</td>
                        </tr>
                        {{end}}
                    </tbody>
                </table>
            </div>
            {{end}}

            <!-- Budget Status -->
            {{if .Budgets}}
            <div class="section">
                <h2 class="section-title">Budget Status</h2>
                <table>
                    <thead>
                        <tr>
                            <th>Budget</th>
                            <th>Category</th>
                            <th>Spent / Limit</th>
                            <th>Progress</th>
                            <th>Status</th>
                        </tr>
                    </thead>
                    <tbody>
                        {{range .Budgets}}
                        <tr>
                            <td>{{.Name}}</td>
                            <td>{{if .CategoryName}}{{.CategoryName}}{{else}}-{{end}}</td>
                            <td class="amount">{{formatAmount .Spent}} / {{formatAmount .Amount}}</td>
                            <td style="width: 150px;">
                                <div class="progress-bar">
                                    <div class="progress-fill {{.Status}}" style="width: {{if gt .PercentUsed 100.0}}100{{else}}{{printf "%.0f" .PercentUsed}}{{end}}%;"></div>
                                </div>
                            </td>
                            <td><span class="badge {{.Status}}">{{.Status}}</span></td>
                        </tr>
                        {{end}}
                    </tbody>
                </table>
            </div>
            {{end}}
            {{end}}
        </div>
        <div class="footer">
            <p>Generated on {{formatDate .GeneratedAt}}</p>
        </div>
    </div>
</body>
</html>`
