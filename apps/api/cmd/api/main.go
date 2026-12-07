package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	"github.com/mmcenti/stash/apps/api/internal/stash"
	"github.com/mmcenti/stash/apps/api/internal/webui"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	_ = godotenv.Load()
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}
	if command != "serve" && command != "migrate" {
		return errors.New("usage: stash [serve|migrate]")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	path := env("DATABASE_URL", ".data/stash.db")
	if command == "migrate" {
		db, err := stash.Open(ctx, path)
		if err != nil {
			return err
		}
		return db.Close()
	}
	dev := os.Getenv("APP_ENV") == "development"
	sender, err := stash.ConfigureMailer(dev)
	if err != nil {
		return err
	}
	port := env("PORT", "8080")
	origin := strings.TrimSpace(os.Getenv("PUBLIC_ORIGIN"))
	if origin == "" && dev {
		origin = "http://localhost:" + port
	}
	baseURL, err := url.Parse(strings.TrimSuffix(origin, "/"))
	if err != nil || baseURL.Hostname() == "" || baseURL.User != nil || baseURL.Path != "" ||
		baseURL.RawQuery != "" || baseURL.ForceQuery || baseURL.Fragment != "" ||
		(baseURL.Scheme != "https" && !(dev && baseURL.Scheme == "http")) {
		return errors.New("PUBLIC_ORIGIN must be an HTTPS origin (HTTP is allowed in development)")
	}
	secret := []byte(os.Getenv("SESSION_SIGNING_KEY"))
	if dev && len(secret) == 0 {
		secret = make([]byte, 32)
		if _, err := rand.Read(secret); err != nil {
			return err
		}
	}
	if len(secret) < 32 {
		return errors.New("SESSION_SIGNING_KEY must contain at least 32 bytes")
	}
	db, err := stash.Open(ctx, path)
	if err != nil {
		return err
	}
	defer db.Close()
	app := stash.New(db, baseURL, secret, sender)
	if err := app.Seed(ctx, os.Getenv("ADMIN_EMAILS")); err != nil {
		return err
	}
	server := &http.Server{Addr: net.JoinHostPort("", port), Handler: app.Routes(webui.Handler()),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() {
		log.Printf("Stash listening on port %s", port)
		done <- server.ListenAndServe()
	}()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}

func env(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
