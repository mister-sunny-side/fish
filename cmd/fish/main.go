// Command fish runs the Fish web server.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sunny-side-tech/fish/internal/server"
	"github.com/sunny-side-tech/fish/internal/store"
	"github.com/sunny-side-tech/fish/internal/views"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("fish stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	addr := flag.String("addr", defaultAddr(), "address to listen on (env FISH_ADDR, or PORT for the port alone)")
	dev := flag.Bool("dev", os.Getenv("FISH_DEV") != "", "reload templates and static files from disk on every request (env FISH_DEV)")
	seed := flag.Bool("seed", true, "start with demo stories")
	flag.Parse()

	st := store.NewMemory(nil)
	if *seed {
		st.Seed()
	}

	v, err := views.New(views.Options{Dev: *dev})
	if err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              *addr,
		Handler:           server.New(st, v, log).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	serveErr := make(chan error, 1)
	go func() { serveErr <- srv.ListenAndServe() }()
	log.Info("fish is listening", "addr", *addr, "dev", *dev)

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// defaultAddr honours FISH_ADDR, then the PORT convention used by most
// hosting platforms, then falls back to :8080.
func defaultAddr() string {
	if addr := os.Getenv("FISH_ADDR"); addr != "" {
		return addr
	}
	if port := os.Getenv("PORT"); port != "" {
		return ":" + port
	}
	return ":8080"
}
