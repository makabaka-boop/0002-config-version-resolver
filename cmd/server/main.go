// Command server starts the config-version-resolver HTTP service.
package main

import (
	"log"
	"net/http"
	"time"

	"config-version-resolver/internal/approval"
	"config-version-resolver/internal/config"
	"config-version-resolver/internal/httpapi"
	"config-version-resolver/internal/notify"
	"config-version-resolver/internal/resolver"
	"config-version-resolver/internal/service"
	"config-version-resolver/internal/store"
	"config-version-resolver/internal/store/sqlite"
)

func main() {
	cfg := config.Load()

	db, err := sqlite.Open(cfg.SQLitePath)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()

	conn := db.Conn()
	requests := store.NewRequestStore(conn)
	results := store.NewResultStore(conn)
	conflicts := store.NewConflictStore(conn)
	audit := store.NewAuditStore(conn)

	r := resolver.New()
	svc := service.New(requests, results, conflicts, audit, r,
		approval.NewStore(conn),
		notify.New(cfg.WebhookURL))
	handler := httpapi.NewHandler(svc)

	srv := &http.Server{
		Addr:         cfg.Addr(),
		Handler:      httpapi.NewRouter(handler),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	log.Printf("config-version-resolver listening on %s", cfg.Addr())
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("server: %v", err)
	}
}
