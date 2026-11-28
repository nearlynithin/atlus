package queue_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/sceptix-club/atlus/Backend/queue"
)

func TestPublishAndConsume(t *testing.T) {
	url := os.Getenv("AMQP_URL")
	if url == "" {
		t.Skip("AMQP_URL is not set")
	}

	name := fmt.Sprintf("atlus.generation.test.%d", time.Now().UnixNano())
	client, err := queue.Connect(url, name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = client.Channel.QueueDelete(name, false, false, false)
		client.Close()
	})

	if err := client.Publish(context.Background(), 123, 9); err != nil {
		t.Fatal(err)
	}

	messages, err := client.Consume(1)
	if err != nil {
		t.Fatal(err)
	}

	select {
	case msg := <-messages:
		var body struct {
			AssignmentID int64 `json:"assignment_id"`
		}
		if err := json.Unmarshal(msg.Body, &body); err != nil {
			t.Fatal(err)
		}
		if body.AssignmentID != 123 {
			t.Fatalf("assignment_id = %d, want 123", body.AssignmentID)
		}
		if err := msg.Ack(false); err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for message")
	}
}
