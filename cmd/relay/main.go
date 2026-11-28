package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
	"github.com/sceptix-club/atlus/Backend/health"
	"github.com/sceptix-club/atlus/Backend/queue"
	"github.com/sceptix-club/atlus/Backend/store"
	"github.com/sceptix-club/atlus/Backend/worker"
)

func main() {
	_ = godotenv.Load()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()

	client, err := queue.Connect(os.Getenv("AMQP_URL"), os.Getenv("QUEUE_NAME"))
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	go health.Serve(func(ctx context.Context) error {
		if err := pool.Ping(ctx); err != nil {
			return err
		}
		if client.Conn.IsClosed() {
			return errors.New("rabbitmq connection closed")
		}
		return nil
	})

	outbox := &store.OutboxStore{DB: pool}
	go runMaintenance(ctx, pool, outbox)

	relay := &worker.Relay{
		Store:     outbox,
		Publisher: client,
		BatchSize: worker.DefaultRelayBatch,
	}
	if err := relay.Run(ctx, time.Second); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}

func runMaintenance(ctx context.Context, pool *pgxpool.Pool, outbox *store.OutboxStore) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()

	for {
		if _, err := worker.RecoverExpiredLeases(ctx, pool); err != nil {
			log.Printf("recover expired leases: %v", err)
		}
		if _, err := worker.ReconcileAssignments(ctx, pool); err != nil {
			log.Printf("reconcile assignments: %v", err)
		}
		if _, err := outbox.RecoverPublishingOutbox(ctx, 2*time.Minute); err != nil {
			log.Printf("recover publishing outbox: %v", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
