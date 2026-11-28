package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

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

	binary := os.Getenv("GAWKER_SANDBOX_BIN")
	if binary == "" {
		binary = "./third_party/gawker/build/sandbox"
	}
	runner := &worker.GawkerRunner{Binary: binary}
	assignments := &store.WorkerStore{DB: pool}

	deliveries, err := client.Consume(2)
	if err != nil {
		log.Fatal(err)
	}

	for {
		select {
		case <-ctx.Done():
			return
		case msg, ok := <-deliveries:
			if !ok {
				log.Fatal("rabbitmq delivery channel closed")
			}
			handle(ctx, msg.Body, assignments, runner, msg.Ack, msg.Nack)
		}
	}
}

func handle(
	ctx context.Context,
	body []byte,
	store worker.AssignmentStore,
	runner worker.Runner,
	ack func(multiple bool) error,
	nack func(multiple, requeue bool) error,
) {
	var message struct {
		AssignmentID int64 `json:"assignment_id"`
	}
	if err := json.Unmarshal(body, &message); err != nil || message.AssignmentID <= 0 {
		log.Printf("discarding malformed assignment message: %v", err)
		_ = nack(false, false)
		return
	}

	err := worker.Process(ctx, message.AssignmentID, store, runner)
	switch {
	case err == nil,
		errors.Is(err, worker.ErrAlreadyReady),
		errors.Is(err, worker.ErrLeaseHeld),
		errors.Is(err, worker.ErrRetryScheduled),
		errors.Is(err, worker.ErrAssignmentNotFound),
		errors.Is(err, worker.ErrStaleAttempt):
		_ = ack(false)
	default:
		log.Printf("assignment %d failed, requeueing: %v", message.AssignmentID, err)
		_ = nack(false, true)
	}
}
