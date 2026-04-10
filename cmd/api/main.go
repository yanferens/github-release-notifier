package main

import (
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
	"github.com/yanferens/github-release-notifier.git/internal/handler"
	"github.com/yanferens/github-release-notifier.git/internal/notifier"
	"github.com/yanferens/github-release-notifier.git/internal/repository"
	"github.com/yanferens/github-release-notifier.git/internal/scanner"
	"github.com/yanferens/github-release-notifier.git/internal/service"
)

func main() {

	if err := godotenv.Load(); err != nil {
		log.Println("Warning: .env file not found, using system variables")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		log.Fatal("Error: DATABASE_URL is not set in .env")
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to open database connection: %v", err)
	}
	defer func(db *sql.DB) {
		err := db.Close()
		if err != nil {
			log.Printf("Error closing database: %v", err)
		}
	}(db)

	if err := db.Ping(); err != nil {
		log.Fatalf("Database is not responding (Ping failed): %v", err)
	}
	fmt.Println("✅ Successfully connected to the database!")

	runMigrations(db)

	dbRepo := repository.NewPostgresRepo(db)
	githubClient := service.NewGithubClient()
	emailNotifier := notifier.NewEmailNotifier()

	releaseScanner := scanner.NewScanner(dbRepo, githubClient, emailNotifier)
	releaseScanner.Start(5 * time.Minute)

	apiHandler := handler.NewHandler(dbRepo, githubClient, emailNotifier)

	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir("./static")))
	mux.HandleFunc("POST /api/subscribe", apiHandler.Subscribe)
	mux.HandleFunc("GET /api/confirm/{token}", apiHandler.Confirm)
	mux.HandleFunc("GET /api/unsubscribe/{token}", apiHandler.Unsubscribe)
	mux.HandleFunc("GET /api/subscriptions", apiHandler.GetSubscriptions)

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

	fmt.Println("✅ Database migrations successfully applied (or already up-to-date)!")
}
