package main

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"
	"github.com/yanferens/github-release-notifier.git/internal/handler"
	"github.com/yanferens/github-release-notifier.git/internal/notifier"
	"github.com/yanferens/github-release-notifier.git/internal/outbox"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/scanner"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

const (
	scanInterval   = 10 * time.Minute
	outboxInterval = 5 * time.Second
)

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system variables")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("Error: DATABASE_URL is not set")
	}
	port := envOr("PORT", "8080")

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to open database: %v", err)
	}
	defer db.Close()

	if err := db.Ping(); err != nil {
		log.Fatalf("Database is not responding: %v", err)
	}
	fmt.Println("✅ Successfully connected to the database!")
	runMigrations(db)

	emailNotifier, err := notifier.NewEmailNotifier(notifier.Config{
		Host:    os.Getenv("SMTP_HOST"),
		Port:    os.Getenv("SMTP_PORT"),
		User:    os.Getenv("SMTP_USER"),
		Pass:    os.Getenv("SMTP_PASS"),
		From:    os.Getenv("SMTP_FROM"),
		BaseURL: strings.TrimRight(envOr("BASE_URL", "http://localhost:"+port), "/"),
	})
	if err != nil {
		log.Fatalf("Failed to configure email: %v", err)
	}

	dbRepo := repository.NewPostgresRepo(db)
	ghService := service.NewGitHubService(connectRedis())
	apiHandler := handler.NewHandler(dbRepo, ghService)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var background sync.WaitGroup
	background.Go(func() { scanner.NewScanner(dbRepo, ghService).Run(ctx, scanInterval) })
	background.Go(func() { outbox.NewDispatcher(dbRepo, emailNotifier).Run(ctx, outboxInterval) })

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir("./static")))
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("POST /api/subscribe", apiHandler.Subscribe)
	mux.HandleFunc("GET /api/confirm/{token}", apiHandler.Confirm)
	mux.HandleFunc("GET /api/unsubscribe/{token}", apiHandler.Unsubscribe)
	// Mail clients unsubscribe with POST when the user presses their own button (RFC 8058).
	mux.HandleFunc("POST /api/unsubscribe/{token}", apiHandler.Unsubscribe)
	mux.HandleFunc("GET /api/subscriptions", requireAPIKey(os.Getenv("ADMIN_API_KEY"), apiHandler.GetSubscriptions))

	server := &http.Server{Addr: ":" + port, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		log.Println("Shutting down...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("Server shutdown error: %v", err)
		}
	}()

	fmt.Printf("🚀 Starting API server on port %s...\n", port)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("Server failed: %v", err)
	}
	background.Wait()
}

// requireAPIKey keeps the endpoint closed until a key is configured.
func requireAPIKey(key string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		given := r.Header.Get("X-API-Key")
		if key == "" || subtle.ConstantTimeCompare([]byte(given), []byte(key)) != 1 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error": "Unauthorized: Invalid or missing X-API-Key"}`))
			return
		}
		next(w, r)
	}
}

// connectRedis returns nil when Redis is not available: the service works without the cache.
func connectRedis() *redis.Client {
	redisURL := os.Getenv("REDIS_URL")
	if redisURL == "" {
		log.Println("Warning: REDIS_URL not set, running without cache")
		return nil
	}
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Printf("Warning: Failed to parse Redis URL: %v", err)
		return nil
	}

	rdb := redis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Printf("Warning: Redis is not responding: %v", err)
		return nil
	}
	fmt.Println("✅ Successfully connected to Redis!")
	return rdb
}

func runMigrations(db *sql.DB) {
	driver, err := postgres.WithInstance(db, &postgres.Config{})
	if err != nil {
		log.Fatalf("Failed to create DB driver for migrations: %v", err)
	}

	m, err := migrate.NewWithDatabaseInstance("file://migrations", "postgres", driver)
	if err != nil {
		log.Fatalf("Failed to initialize migrations: %v", err)
	}

	if err := m.Up(); err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatalf("Error during migration execution: %v", err)
	}

	fmt.Println("✅ Database migrations successfully applied!")
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
