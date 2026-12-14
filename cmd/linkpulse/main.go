// Command linkpulse runs the link shortener: JSON API, redirects and web UI in one process.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/SAMUKANINJA/link-shortener-go/internal/httpapi"
	"github.com/SAMUKANINJA/link-shortener-go/internal/links"
	"github.com/SAMUKANINJA/link-shortener-go/internal/store"
	"github.com/SAMUKANINJA/link-shortener-go/web"
)

func env(name, def string) string {
	if v, ok := os.LookupEnv(name); ok && v != "" {
		return v
	}
	return def
}

func envBool(name string) bool {
	v, _ := strconv.ParseBool(os.Getenv(name))
	return v
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "linkpulse:", err)
		os.Exit(1)
	}
}

func run() error {
	addr := flag.String("addr", env("ADDR", "127.0.0.1:8080"), "address to listen on (env ADDR)")
	dbPath := flag.String("db", env("DB_PATH", "linkpulse.db"), "SQLite file (env DB_PATH)")
	baseURL := flag.String("base-url", env("BASE_URL", ""), "public base URL for short links, e.g. https://sho.rt (env BASE_URL)")
	trustProxy := flag.Bool("trust-proxy", envBool("TRUST_PROXY"), "read client IP from X-Forwarded-For; only behind your own proxy (env TRUST_PROXY)")
	allowPrivate := flag.Bool("allow-private", envBool("ALLOW_PRIVATE_TARGETS"), "allow links to private/local hosts (env ALLOW_PRIVATE_TARGETS)")
	jsonLogs := flag.Bool("json-logs", envBool("JSON_LOGS"), "log as JSON (env JSON_LOGS)")
	flag.Parse()

	var handler slog.Handler = slog.NewTextHandler(os.Stdout, nil)
	if *jsonLogs {
		handler = slog.NewJSONHandler(os.Stdout, nil)
	}
	logger := slog.New(handler)

	policy := links.Policy{AllowPrivate: *allowPrivate}
	if *baseURL != "" {
		u, err := url.Parse(*baseURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("BASE_URL must look like https://example.com")
		}
		policy.SelfHosts = append(policy.SelfHosts, u.Hostname())
	}

	apiKey := os.Getenv("API_KEY") // read from the environment only, so it never shows in the process list
	if apiKey != "" && len(apiKey) < 16 {
		return errors.New("API_KEY must have at least 16 characters")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(ctx, *dbPath)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	defer st.Close()

	srv := &http.Server{
		Addr: *addr,
		Handler: httpapi.New(httpapi.Config{
			Store:      st,
			Policy:     policy,
			APIKey:     apiKey,
			BaseURL:    *baseURL,
			TrustProxy: *trustProxy,
			Web:        web.FS(),
			Logger:     logger,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	errs := make(chan error, 1)
	go func() { errs <- srv.ListenAndServe() }()
	shown := *addr
	if strings.HasPrefix(shown, ":") {
		shown = "localhost" + shown
	}
	logger.Info("linkpulse is running", "ui", "http://"+shown, "db", *dbPath, "api_key", apiKey != "")

	select {
	case err := <-errs:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return err
		}
	}
	return nil
}
