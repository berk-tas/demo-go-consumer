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

	contracts "github.com/demo/config-contracts-go/config"

	"github.com/berk-tas/demo-go-consumer/internal/config"
	"github.com/berk-tas/demo-go-consumer/internal/consul"
	"github.com/berk-tas/demo-go-consumer/internal/httpapi"
)

func main() {
	consulAddr := envOr("CONSUL_ADDR", "http://127.0.0.1:8500")
	httpAddr := envOr("HTTP_ADDR", ":8080")

	log.Printf("starting demo-go-consumer (contractVersion=%s consul=%s http=%s)", contracts.ContractVersion, consulAddr, httpAddr)

	rootCtx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	store := config.NewStore()
	client := consul.New(consulAddr, &http.Client{Timeout: 10 * time.Minute})
	watcher := config.NewWatcher(client, store)

	go watcher.Run(rootCtx)

	select {
	case <-watcher.Ready():
	case <-rootCtx.Done():
		log.Printf("shutting down before first snapshot loaded")
		return
	}

	srv := httpapi.NewServer(httpAddr, store)
	serverErr := make(chan error, 1)
	go func() {
		log.Printf("http server listening on %s", httpAddr)
		serverErr <- srv.ListenAndServe()
	}()

	select {
	case <-rootCtx.Done():
		log.Printf("signal received, shutting down")
	case err := <-serverErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server error: %v", err)
		}
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutdownCancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown error: %v", err)
	}
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}
