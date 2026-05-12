package main

import (
	"context"
	"log"
	"os"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/rachruby/ev-fleet-connect/internal/auth"
	"github.com/rachruby/ev-fleet-connect/internal/db"
	"github.com/rachruby/ev-fleet-connect/internal/handlers"
	redisclient "github.com/rachruby/ev-fleet-connect/internal/redis"
)

func main() {
	// Load environment variables
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found, using system env")
	}

	ctx := context.Background()

	// Init PostgreSQL
	pool, err := db.NewPool(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer pool.Close()

	// Run migrations
	if err := db.Migrate(ctx, pool); err != nil {
		log.Fatalf("Migration failed: %v", err)
	}

	// Init Redis
	rdb := redisclient.NewClient(os.Getenv("REDIS_URL"))
	defer rdb.Close()

	// Init JWT service
	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "dev-secret-change-in-production"
	}
	jwtSvc := auth.NewJWTService(jwtSecret)

	// Init handlers
	stationHandler := handlers.NewStationHandler(pool, rdb)
	sessionHandler := handlers.NewSessionHandler(pool, rdb)
	authHandler := handlers.NewAuthHandler(pool, jwtSvc)

	// Start pub/sub listener in background
	go redisclient.StartTelemetryListener(ctx, rdb)

	// Setup router
	r := gin.Default()
	r.Use(corsMiddleware())

	// Public routes
	api := r.Group("/api/v1")
	{
		api.POST("/auth/register", authHandler.Register)
		api.POST("/auth/login", authHandler.Login)
	}

	// Protected routes
	protected := api.Group("/")
	protected.Use(auth.Middleware(jwtSvc))
	{
		// Station routes
		protected.POST("/stations", stationHandler.Register)
		protected.GET("/stations", stationHandler.List)
		protected.GET("/stations/:id", stationHandler.Get)
		protected.PUT("/stations/:id/status", stationHandler.UpdateStatus)
		protected.DELETE("/stations/:id", stationHandler.Delete)

		// Telemetry (real-time via Redis)
		protected.GET("/stations/:id/telemetry", stationHandler.GetTelemetry)
		protected.POST("/stations/:id/telemetry", stationHandler.PublishTelemetry)

		// Charge session routes
		protected.POST("/stations/:id/sessions/start", sessionHandler.Start)
		protected.POST("/stations/:id/sessions/stop", sessionHandler.Stop)
		protected.GET("/stations/:id/sessions", sessionHandler.List)
		protected.GET("/sessions/:id", sessionHandler.Get)

		// Async command queue
		protected.POST("/stations/:id/commands", stationHandler.SendCommand)
		protected.GET("/stations/:id/commands/pending", stationHandler.GetPendingCommands)
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	log.Printf("EV Fleet Connect API running on :%s", port)
	if err := r.Run(":" + port); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}
		c.Next()
	}
}
