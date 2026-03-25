package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jonioliveira/currywurst/internal/api"
	"github.com/jonioliveira/currywurst/internal/register"
)

func main() {
	loadEnvFile(".env")

	logLevel := slog.LevelInfo
	if raw := os.Getenv("LOG_LEVEL"); raw != "" {
		if err := logLevel.UnmarshalText([]byte(raw)); err != nil {
			fmt.Fprintf(os.Stderr, "invalid LOG_LEVEL %q: %v\n", raw, err)
			os.Exit(1)
		}
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: logLevel,
	}))

	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = ":8080"
	}

	initialCount := 10
	if raw := os.Getenv("REGISTER_INITIAL_COUNT"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 {
			fmt.Fprintf(os.Stderr, "invalid REGISTER_INITIAL_COUNT %q\n", raw)
			os.Exit(1)
		}
		initialCount = n
	}

	readTimeout := 5 * time.Second
	if raw := os.Getenv("READ_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid READ_TIMEOUT %q: %v\n", raw, err)
			os.Exit(1)
		}
		readTimeout = d
	}

	writeTimeout := 10 * time.Second
	if raw := os.Getenv("WRITE_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid WRITE_TIMEOUT %q: %v\n", raw, err)
			os.Exit(1)
		}
		writeTimeout = d
	}

	idleTimeout := 60 * time.Second
	if raw := os.Getenv("IDLE_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "invalid IDLE_TIMEOUT %q: %v\n", raw, err)
			os.Exit(1)
		}
		idleTimeout = d
	}

	reg := register.New(initialCount)
	handler := api.Handler(reg, logger)

	srv := &http.Server{
		Addr:         addr,
		Handler:      handler,
		ReadTimeout:  readTimeout,
		WriteTimeout: writeTimeout,
		IdleTimeout:  idleTimeout,
	}

	go func() {
		logger.Info("server starting", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			os.Exit(1)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("shutdown error", "error", err)
	}
}

// loadEnvFile reads a .env file and sets any key=value pairs as environment
// variables, skipping blank lines and comments. Existing env vars are not
// overwritten so shell-level overrides always win.
func loadEnvFile(path string) {
	f, err := os.Open(path)
	if err != nil {
		return // file is optional
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), `"'`)
		if key != "" && os.Getenv(key) == "" {
			if err := os.Setenv(key, value); err != nil {
				fmt.Fprintf(os.Stderr, "setenv %s: %v\n", key, err)
			}
		}
	}
}
