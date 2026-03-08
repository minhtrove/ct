package handler

import (
	"github.com/gofiber/fiber/v2"

	"github.com/minhtranin/ct/internal/cron"
)

// cronService holds the cron service instance
var cronService *cron.Service

// SetCronService sets the cron service for handlers
func SetCronService(s *cron.Service) {
	cronService = s
}

// TriggerDailyReport handles POST /api/reports/daily/generate
// Triggers the daily report generation manually (for testing)
func TriggerDailyReport(c *fiber.Ctx) error {
	if cronService == nil {
		return c.JSON(fiber.Map{"error": "Cron service not available"})
	}

	cronService.RunDailyReportNow()

	return c.JSON(fiber.Map{"success": true, "message": "Daily report generated"})
}
