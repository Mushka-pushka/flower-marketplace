// Package messaging contains the RabbitMQ publisher and the queue and event definitions.
package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

// Queues used by the payment service.
const (
	QueueOrderCreated     = "order.created"           // consumed
	QueueOrderCancelled   = "order.cancelled"         // consumed
	QueuePaymentCompleted = "order.payment_completed" // published, consumed by the order service
)

// EventPaymentCompleted is the name of the event sent to the order service.
const EventPaymentCompleted = "order.payment_completed"

// DeclareQueues declares the durable queues used by the payment service.
func DeclareQueues(ch *amqp.Channel) error {
	for _, name := range []string{QueueOrderCreated, QueueOrderCancelled, QueuePaymentCompleted} {
		if _, err := ch.QueueDeclare(name, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare queue %s: %w", name, err)
		}
	}
	return nil
}

// PaymentCompletedEvent tells the order service that an order has been paid.
type PaymentCompletedEvent struct {
	Event         string  `json:"event"`
	OrderID       string  `json:"order_id"`
	PaymentID     string  `json:"payment_id"`
	Amount        float64 `json:"amount"`
	TransactionID string  `json:"transaction_id,omitempty"`
	Timestamp     int64   `json:"timestamp"`
}

// Publisher publishes JSON messages to queues. It is safe for concurrent use.
type Publisher struct {
	mu sync.Mutex
	ch *amqp.Channel
}

// NewPublisher creates a Publisher on the given channel.
func NewPublisher(ch *amqp.Channel) *Publisher {
	return &Publisher{ch: ch}
}

// Publish sends the event to the queue as a persistent message.
func (p *Publisher) Publish(ctx context.Context, queue string, event any) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	err = p.ch.PublishWithContext(ctx, "", queue, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Timestamp:    time.Now(),
		Body:         body,
	})
	if err != nil {
		return fmt.Errorf("publish to %s: %w", queue, err)
	}
	return nil
}
