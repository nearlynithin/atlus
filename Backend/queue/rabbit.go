package queue

import (
	"context"
	"encoding/json"
	"fmt"

	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	DefaultQueue = "atlus.generation"
	DeadQueue    = "atlus.generation.dead"
	DeadExchange = "atlus.generation.dlx"
	DeadRouteKey = "dead"
	maxPriority  = 10
)

type Client struct {
	Conn    *amqp.Connection
	Channel *amqp.Channel
	Queue   string
}

type assignmentMessage struct {
	AssignmentID int64 `json:"assignment_id"`
}

func Connect(url, queueName string) (*Client, error) {
	if queueName == "" {
		queueName = DefaultQueue
	}

	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("connect rabbitmq: %w", err)
	}

	ch, err := conn.Channel()
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("open rabbitmq channel: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		conn.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}

	if err := ch.ExchangeDeclare(DeadExchange, "direct", true, false, false, false, nil); err != nil {
		conn.Close()
		return nil, fmt.Errorf("declare dead-letter exchange: %w", err)
	}
	if _, err := ch.QueueDeclare(DeadQueue, true, false, false, false, nil); err != nil {
		conn.Close()
		return nil, fmt.Errorf("declare dead-letter queue: %w", err)
	}
	if err := ch.QueueBind(DeadQueue, DeadRouteKey, DeadExchange, false, nil); err != nil {
		conn.Close()
		return nil, fmt.Errorf("bind dead-letter queue: %w", err)
	}

	if _, err := ch.QueueDeclare(queueName, true, false, false, false, amqp.Table{
		"x-max-priority":            int32(maxPriority),
		"x-dead-letter-exchange":    DeadExchange,
		"x-dead-letter-routing-key": DeadRouteKey,
	}); err != nil {
		conn.Close()
		return nil, fmt.Errorf("declare generation queue: %w", err)
	}

	return &Client{Conn: conn, Channel: ch, Queue: queueName}, nil
}

func (c *Client) Publish(ctx context.Context, assignmentID int64, priority uint8) error {
	body, err := json.Marshal(assignmentMessage{AssignmentID: assignmentID})
	if err != nil {
		return err
	}

	confirmation, err := c.Channel.PublishWithDeferredConfirmWithContext(ctx, "", c.Queue, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Priority:     priority,
		Body:         body,
	})
	if err != nil {
		return fmt.Errorf("publish assignment %d: %w", assignmentID, err)
	}
	if confirmation == nil {
		return fmt.Errorf("publish assignment %d: publisher confirms unavailable", assignmentID)
	}
	confirmed, err := confirmation.WaitContext(ctx)
	if err != nil {
		return fmt.Errorf("wait for assignment %d confirmation: %w", assignmentID, err)
	}
	if !confirmed {
		return fmt.Errorf("assignment %d was not confirmed", assignmentID)
	}
	return nil
}

func (c *Client) Consume(prefetch int) (<-chan amqp.Delivery, error) {
	if err := c.Channel.Qos(prefetch, 0, false); err != nil {
		return nil, fmt.Errorf("set consumer prefetch: %w", err)
	}
	return c.Channel.Consume(c.Queue, "", false, false, false, false, nil)
}

func (c *Client) Close() error {
	if c.Channel != nil {
		c.Channel.Close()
	}
	if c.Conn != nil {
		return c.Conn.Close()
	}
	return nil
}
