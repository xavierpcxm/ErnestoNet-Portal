package main

import (
	"context"
	"database/sql"
	"embed"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"ernestonet/backend/internal/api"
	"ernestonet/backend/internal/store"
)

//go:embed migrations/*.sql
var migrations embed.FS

func main() {
	addr := env("LISTEN_ADDR", ":8080")
	dbPath := env("ERNESTONET_DB", "/var/lib/ernestonet/ernestonet.db")
	staticDir := env("ERNESTONET_STATIC", "/app/public")

	if err := os.MkdirAll(filepath.Dir(dbPath), 0750); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("sqlite", dbPath+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)
	if err := store.Migrate(db, migrations); err != nil {
		log.Fatal(err)
	}

	backend, err := api.New(db, staticDir)
	if err != nil {
		log.Fatal(err)
	}
	backend.StartExpirationWorker(context.Background(), time.Minute)
	server := &http.Server{
		Addr:              addr,
		Handler:           backend,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	log.Printf("ErnestoNet listening on %s; database=%s", addr, dbPath)
	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
