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

// Queues used by the order service.
const (
	QueueOrderCreated       = "order.created"
	QueueOrderCancelled     = "order.cancelled"
	QueueOrderStatusChanged = "order.status_changed"
	QueuePaymentCompleted   = "order.payment_completed"
	QueueEmail              = "notification.email"
)

// Event names stored in OrderEvent.Event.
const (
	EventOrderCreated       = "order.created"
	EventOrderCancelled     = "order.cancelled"
	EventOrderStatusChanged = "order.status_changed"
)

// DeclareQueues declares the durable queues used by the order service.
func DeclareQueues(ch *amqp.Channel) error {
	for _, name := range []string{
		QueueOrderCreated, QueueOrderCancelled, QueueOrderStatusChanged, QueuePaymentCompleted, QueueEmail,
	} {
		if _, err := ch.QueueDeclare(name, true, false, false, false, nil); err != nil {
			return fmt.Errorf("declare queue %s: %w", name, err)
		}
	}
	return nil
}

// OrderEvent is the payload of order events.
type OrderEvent struct {
	Event      string  `json:"event"`
	OrderID    string  `json:"order_id"`
	CustomerID string  `json:"customer_id,omitempty"`
	Total      float64 `json:"total,omitempty"`
	Commission float64 `json:"commission,omitempty"`
	Status     string  `json:"status,omitempty"`
	Timestamp  int64   `json:"timestamp"`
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
