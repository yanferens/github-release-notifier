package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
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
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/scanner"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

func authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		apiKey := r.Header.Get("X-API-Key")
		expectedKey := os.Getenv("ADMIN_API_KEY")

		if expectedKey != "" && apiKey != expectedKey {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error": "Unauthorized: Invalid or missing X-API-Key"}`))
			return
		}
		next.ServeHTTP(w, r)
	}
}

func main() {
	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system variables")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("Error: DATABASE_URL is not set")
	}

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

	redisURL := os.Getenv("REDIS_URL")
	var rdb *redis.Client
	if redisURL != "" {
		opts, err := redis.ParseURL(redisURL)
		if err != nil {
			log.Printf("Warning: Failed to parse Redis URL: %v", err)
		} else {
			rdb = redis.NewClient(opts)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := rdb.Ping(ctx).Err(); err != nil {
				log.Printf("Warning: Redis is not responding: %v", err)
				rdb = nil
			} else {
				fmt.Println("✅ Successfully connected to Redis!")
			}
		}
	} else {
		log.Println("Warning: REDIS_URL not set, running without cache")
	}

	dbRepo := repository.NewPostgresRepo(db)

	ghService := service.NewGitHubService(rdb)

	emailNotifier := notifier.NewEmailNotifier()

	releaseScanner := scanner.NewScanner(dbRepo, ghService, emailNotifier)
	releaseScanner.Start(10 * time.Minute)

	apiHandler := handler.NewHandler(dbRepo, ghService, emailNotifier)

	mux := http.NewServeMux()

	mux.Handle("/", http.FileServer(http.Dir("./static")))
	mux.Handle("GET /metrics", promhttp.Handler())
	mux.HandleFunc("POST /api/subscribe", apiHandler.Subscribe)
	mux.HandleFunc("GET /api/confirm/{token}", apiHandler.Confirm)
	mux.HandleFunc("GET /api/unsubscribe/{token}", apiHandler.Unsubscribe)

	mux.HandleFunc("GET /api/subscriptions", authMiddleware(apiHandler.GetSubscriptions))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	fmt.Printf("🚀 Starting API server on port %s...\n", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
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
