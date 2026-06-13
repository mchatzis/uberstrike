package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"shoot-backend/internal/config"
	"shoot-backend/internal/game"
	"shoot-backend/internal/server"
)

func main() {
	cfg := config.FromEnv()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	runtime := game.StartRuntime(ctx, game.NewRoom(game.DefaultArena()))
	srv := &http.Server{
		Addr: cfg.Addr,
		Handler: server.New(runtime, server.Options{
			AllowedOrigins: cfg.AllowedOrigins,
			DebugEnabled:   &cfg.DebugEnabled,
			ClientIdle:     cfg.ClientIdle,
		}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()

	log.Printf("robot sniper backend listening on %s", cfg.Addr)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
