package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"tshirt-platform/internal/auth"
	"tshirt-platform/internal/chat"
	"tshirt-platform/internal/config"
	"tshirt-platform/internal/job"
	"tshirt-platform/internal/middleware"
	"tshirt-platform/internal/order"
	"tshirt-platform/internal/payment"
	"tshirt-platform/internal/queue"
	"tshirt-platform/internal/user"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func main() {
	mode := flag.String("mode", "api", "Run mode: api or worker")
	flag.Parse()

	cfg := config.Load()

	// Connect to MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI(cfg.MongoURI))
	if err != nil {
		log.Fatalf("Failed to connect to MongoDB: %v", err)
	}
	defer mongoClient.Disconnect(context.Background())

	if err := mongoClient.Ping(ctx, nil); err != nil {
		log.Fatalf("Failed to ping MongoDB: %v", err)
	}
	log.Println("✅ Connected to MongoDB")

	db := mongoClient.Database(cfg.MongoDB)

	// Connect to Redis
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: "",
		DB:       0,
	})

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Failed to connect to Redis: %v", err)
	}
	log.Println("✅ Connected to Redis")

	// Graceful shutdown context
	shutdownCtx, shutdownCancel := context.WithCancel(context.Background())
	defer shutdownCancel()

	switch *mode {
	case "worker":
		runWorker(shutdownCtx, shutdownCancel, db, rdb, cfg)
	default:
		runAPI(shutdownCtx, shutdownCancel, db, rdb, cfg)
	}
}

func runAPI(ctx context.Context, cancel context.CancelFunc, db *mongo.Database, rdb *redis.Client, cfg *config.Config) {
	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}

	r := gin.New()
	r.Use(gin.Logger())
	r.Use(gin.Recovery())

	// CORS
	r.Use(cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:5173", "*"},
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	}))

	// Global rate limiting: 60 requests/min per IP
	r.Use(middleware.IPRateLimitMiddleware(60, time.Minute))

	// Health check
	r.GET("/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":  "ok",
			"service": "tshirt-api",
			"time":    time.Now().Format(time.RFC3339),
		})
	})

	// Initialize handlers
	authHandler := auth.NewHandler(db, cfg)
	userHandler := user.NewHandler(db)
	jobHandler := job.NewHandler(db, rdb, cfg)
	orderHandler := order.NewHandler(db)
	paymentHandler := payment.NewHandler(db, cfg)
	chatHandler := chat.NewHandler(db, rdb, cfg)

	// Public routes
	api := r.Group("/api/v1")
	{
		// Auth routes (public)
		authGroup := api.Group("/auth")
		{
			authGroup.POST("/send-otp", authHandler.SendOTP)
			authGroup.POST("/verify-otp", authHandler.VerifyOTP)
		}

		// T-shirt config (public)
		api.GET("/config", userHandler.GetConfig)

		// Payment webhook (public, verified by signature)
		api.POST("/payment/webhook", paymentHandler.Webhook)
	}

	// Protected routes
	protected := api.Group("")
	protected.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	{
		// User routes
		protected.GET("/user", userHandler.GetProfile)
		protected.GET("/user/credits", userHandler.GetCredits)

		// AI generation routes (stricter rate limit: 5/min per user)
		aiGroup := protected.Group("")
		aiGroup.Use(middleware.UserRateLimitMiddleware(5, time.Minute))
		{
			aiGroup.POST("/upload", jobHandler.Upload)
			aiGroup.POST("/generate", jobHandler.Generate)
			aiGroup.GET("/job/:id", jobHandler.GetJob)
			aiGroup.GET("/jobs", jobHandler.ListJobs)
		}

		// Order routes
		protected.POST("/order", orderHandler.CreateOrder)
		protected.GET("/order/:id", orderHandler.GetOrder)
		protected.GET("/orders", orderHandler.ListOrders)

		// Payment routes
		protected.POST("/payment/create", paymentHandler.CreatePayment)
		protected.POST("/payment/verify", paymentHandler.VerifyPayment)

		// Chat routes
		protected.POST("/chat", chatHandler.Chat)
		protected.GET("/chat/conversation", chatHandler.GetConversation)
		protected.POST("/chat/reset", chatHandler.ResetConversation)
	}

	// Admin routes
	admin := api.Group("/admin")
	admin.Use(middleware.AuthMiddleware(cfg.JWTSecret))
	admin.Use(middleware.AdminMiddleware())
	{
		admin.GET("/users", userHandler.ListUsers)
		admin.GET("/orders", orderHandler.ListAllOrders)
		admin.PUT("/order/:id/status", orderHandler.UpdateOrderStatus)
	}

	// Start server
	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      r,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 15 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	go func() {
		log.Printf("🚀 API server starting on port %s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Wait for interrupt
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down server...")
	cancel()

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutdownCancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Fatalf("Server forced to shutdown: %v", err)
	}

	log.Println("Server stopped")
}

func runWorker(ctx context.Context, cancel context.CancelFunc, db *mongo.Database, rdb *redis.Client, cfg *config.Config) {
	w := queue.NewWorker(db, rdb, cfg)

	go w.Start(ctx)

	// Wait for interrupt
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	fmt.Println("\nShutting down worker...")
	cancel()
	time.Sleep(2 * time.Second)
	log.Println("Worker stopped")
}
