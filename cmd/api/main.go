package main

import (
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gofiber/fiber/v2"
	fiberLog "github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/joho/godotenv"
	"github.com/minhtranin/ct/internal/authz"
	"github.com/minhtranin/ct/internal/cron"
	"github.com/minhtranin/ct/internal/db"
	"github.com/minhtranin/ct/internal/handler"
	"github.com/minhtranin/ct/internal/logger"
	"github.com/minhtranin/ct/internal/notification"
	"github.com/minhtranin/ct/internal/router"
)

func main() {
	defer logger.Logger.Sync()

	// Load environment variables from .env file
	// Use Overload instead of Load to force .env values to override shell environment
	if err := godotenv.Overload(); err != nil {
		log.Println("No .env file found")
	}

	// Initialize logger
	if err := logger.InitLogger(); err != nil {
		log.Fatalf("Failed to initialize logger: %v", err)
	}

	// Connect to SQLite
	dbPath := os.Getenv("SQLITE_PATH")
	if dbPath == "" {
		dbPath = "./data/ct.db"
	}
	database, err := db.ConnectToSQLite(dbPath)
	if err != nil {
		logger.Error("Main", "Error connecting to SQLite: "+err.Error())
		log.Fatalf("Failed to connect to SQLite: %v", err)
	}
	defer database.Close()

	// Initialize Casbin enforcer for authorization
	if err := authz.InitEnforcer(database); err != nil {
		logger.Error("Main", "Failed to initialize Casbin: "+err.Error())
		log.Fatalf("Failed to initialize Casbin: %v", err)
	}

	// Seed default policies (only runs if no policies exist)
	if err := authz.SeedDefaultPolicies(); err != nil {
		logger.Warn("Main", "Policy seeding warning: "+err.Error())
	}

	// Initialize auth service
	handler.InitAuth(database)

	// Initialize notification service
	notificationService := notification.NewService(database)

	// Set notification service for handlers
	handler.SetNotificationService(notificationService)

	// Seed default notification policies (only runs if no policies exist)
	if err := notificationService.SeedDefaultPolicies(); err != nil {
		logger.Warn("Main", "Notification policy seeding warning: "+err.Error())
	}

	// Initialize and start cron service
	cronService, err := cron.NewService(database, notificationService)
	if err != nil {
		logger.Error("Main", "Failed to create cron service: "+err.Error())
		log.Fatalf("Failed to create cron service: %v", err)
	}
	if err := cronService.Start(); err != nil {
		logger.Error("Main", "Failed to start cron service: "+err.Error())
		log.Fatalf("Failed to start cron service: %v", err)
	}

	// Initialize Fiber app
	app := fiber.New(fiber.Config{
		AppName: "CT",
		// Increase body limit for larger requests
		BodyLimit: 4 * 1024 * 1024, // 4MB
	})

	// Serve static files from the "./static" directory
	app.Static("/static", "./static")

	// Middleware for logging HTTP requests
	app.Use(fiberLog.New(
		fiberLog.Config{
			Format:     "[${time}] ${status} ${latency} - ${method} ${path}\n",
			TimeFormat: "02-Jan-2006 15:04:05",
			TimeZone:   "Local",
		},
	))

	// Register routes
	router.Register(app)

	// Get port from environment or default to 3000
	port := os.Getenv("PORT")
	if port == "" {
		port = "3000"
	}

	// Setup graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		<-quit
		logger.Info("Main", "Shutting down server...")

		// Stop cron service
		if err := cronService.Stop(); err != nil {
			logger.Error("Main", "Error stopping cron service: "+err.Error())
		}

		// Shutdown Fiber app
		if err := app.Shutdown(); err != nil {
			logger.Error("Main", "Error shutting down server: "+err.Error())
		}
	}()

	log.Fatal(app.Listen(":" + port))
}
