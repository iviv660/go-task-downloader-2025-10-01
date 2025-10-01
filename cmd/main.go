package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"app/internal/httpapi"
	"app/internal/queue"
	"app/internal/storage"
	"app/internal/usecase"
	"app/internal/worker "
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	dataDir := flag.String("data-dir", "./data/tasks", "root data directory for tasks")
	workers := flag.Int("workers", 4, "number of download workers")
	httpTimeout := flag.Duration("http-timeout", 0, "per-request HTTP timeout for downloads (0 = no overall timeout)")
	flag.Parse()

	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatalf("mkdir %s: %v", *dataDir, err)
	}

	repo := storage.NewFSRepo(filepath.Clean(*dataDir))
	q := queue.NewInMemory(256)
	svc := usecase.NewService(repo, q)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if n, err := svc.RecoverInProgress(ctx); err != nil {
		log.Printf("recover error: %v", err)
	} else if n > 0 {
		log.Printf("recovered %d items", n)
	}

	pool := worker.NewPool(svc, q, *dataDir, worker.Config{
		Workers:     *workers,
		HTTPTimeout: *httpTimeout,
	})
	pool.Start(ctx)

	server := httpapi.New(*addr, svc)
	go func() {
		log.Printf("listening on %s", *addr)
		if err := server.Start(); err != nil {
			log.Printf("http server: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down...")

	q.Close()
	pool.Wait()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Printf("http shutdown: %v", err)
	}

	time.Sleep(200 * time.Millisecond)
	log.Println("bye")
}
