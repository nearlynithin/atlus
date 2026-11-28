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

	relay := &worker.Relay{
		Store:     &store.OutboxStore{DB: pool},
		Publisher: client,
		BatchSize: worker.DefaultRelayBatch,
	}
	if err := relay.Run(ctx, time.Second); err != nil && !errors.Is(err, context.Canceled) {
		log.Fatal(err)
	}
}
