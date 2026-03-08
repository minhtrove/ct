// Package cron provides scheduled job management using gocron
package cron

import (
	"database/sql"
	"time"

	"github.com/go-co-op/gocron/v2"

	"github.com/minhtranin/ct/internal/logger"
	"github.com/minhtranin/ct/internal/notification"
	"github.com/minhtranin/ct/internal/report"
)

// Service manages scheduled jobs
type Service struct {
	scheduler           gocron.Scheduler
	db                  *sql.DB
	notificationService *notification.Service
	reportGenerator     *report.Generator
}

// NewService creates a new cron service
func NewService(db *sql.DB, notificationService *notification.Service) (*Service, error) {
	scheduler, err := gocron.NewScheduler()
	if err != nil {
		return nil, err
	}

	return &Service{
		scheduler:           scheduler,
		db:                  db,
		notificationService: notificationService,
		reportGenerator:     report.NewGenerator(db),
	}, nil
}

// Start begins running scheduled jobs
func (s *Service) Start() error {
	// Daily report job - runs at 23:59:59 every day
	_, err := s.scheduler.NewJob(
		gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(23, 59, 59))),
		gocron.NewTask(s.generateDailyReports),
		gocron.WithName("daily-report"),
	)
	if err != nil {
		logger.Error("Cron", "Failed to create daily report job: "+err.Error())
		return err
	}

	// Notification cleanup job - runs at 00:00:00 every day (clean 30+ day old notifications)
	_, err = s.scheduler.NewJob(
		gocron.DailyJob(1, gocron.NewAtTimes(gocron.NewAtTime(0, 0, 0))),
		gocron.NewTask(s.cleanupOldNotifications),
		gocron.WithName("notification-cleanup"),
	)
	if err != nil {
		logger.Error("Cron", "Failed to create notification cleanup job: "+err.Error())
		return err
	}

	// Start the scheduler
	s.scheduler.Start()
	logger.Info("Cron", "Scheduler started with daily report job at 23:59:59 and cleanup job at 00:00:00")

	return nil
}

// Stop stops the scheduler
func (s *Service) Stop() error {
	return s.scheduler.Shutdown()
}

// generateDailyReports generates daily reports for all companies
func (s *Service) generateDailyReports() {
	logger.Info("Cron", "Starting daily report generation...")

	// Get all active companies
	rows, err := s.db.Query(`SELECT id FROM companies WHERE is_active = 1`)
	if err != nil {
		logger.Error("Cron", "Failed to get companies: "+err.Error())
		return
	}
	defer rows.Close()

	today := time.Now()
	generatedCount := 0

	for rows.Next() {
		var companyID int64
		if err := rows.Scan(&companyID); err != nil {
			continue
		}

		// Generate report for this company
		_, reportPath, err := s.reportGenerator.GenerateDailyReport(companyID, today)
		if err != nil {
			logger.Error("Cron", "Failed to generate report for company "+string(rune(companyID))+": "+err.Error())
			continue
		}

		// Send notification to users about the report
		if s.notificationService != nil && reportPath != "" {
			s.notificationService.NotifyDailyReportReady(companyID, today, reportPath)
		}

		generatedCount++
	}

	logger.Info("Cron", "Daily report generation complete. Generated "+string(rune('0'+generatedCount))+" reports.")
}

// cleanupOldNotifications removes notifications older than 30 days
func (s *Service) cleanupOldNotifications() {
	logger.Info("Cron", "Starting notification cleanup...")

	if s.notificationService == nil {
		logger.Error("Cron", "Notification service not available")
		return
	}

	deleted, err := s.notificationService.DeleteOldNotifications(30)
	if err != nil {
		logger.Error("Cron", "Failed to cleanup notifications: "+err.Error())
		return
	}

	logger.Info("Cron", "Notification cleanup complete. Deleted "+string(rune('0'+deleted))+" old notifications.")
}

// RunDailyReportNow triggers the daily report job immediately (for testing)
func (s *Service) RunDailyReportNow() {
	s.generateDailyReports()
}

// RunCleanupNow triggers the cleanup job immediately (for testing)
func (s *Service) RunCleanupNow() {
	s.cleanupOldNotifications()
}
