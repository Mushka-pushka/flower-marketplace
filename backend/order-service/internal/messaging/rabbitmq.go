// Package messaging contains the RabbitMQ publisher and the queue and event definitions.
package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/tracing"
	amqp "github.com/rabbitmq/amqp091-go"
)

// Queues used by the order service.
const (
	QueueOrderCreated     = "order.created"
	QueueOrderCancelled   = "order.cancelled"
	QueuePaymentCompleted = "order.payment_completed"
	QueueEmail            = "notification.email"
	QueueEmailDLQ         = "notification.email.dlq"
)

// Event names stored in OrderEvent.Event.
const (
	EventOrderCreated   = "order.created"
	EventOrderCancelled = "order.cancelled"
)

// DeclareQueues declares the durable queues used by the order service.
func DeclareQueues(ch *amqp.Channel) error {
	for _, name := range []string{
		QueueOrderCreated, QueueOrderCancelled, QueuePaymentCompleted, QueueEmail, QueueEmailDLQ,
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

// Publisher publishes JSON messages to queues. It owns its RabbitMQ connection and
// reconnects on the next publish after a failure. It is safe for concurrent use.
type Publisher struct {
	mu   sync.Mutex
	url  string
	conn *amqp.Connection
	ch   *amqp.Channel
}

// NewPublisher creates a Publisher. It connects on the first publish and reconnects after failures.
func NewPublisher(url string) *Publisher {
	return &Publisher{url: url}
}

// connect opens a connection and a channel. The caller holds p.mu.
func (p *Publisher) connect() error {
	conn, err := dial(p.url)
	if err != nil {
		return fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	ch, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("open publisher channel: %w", err)
	}
	if err := ch.Confirm(false); err != nil {
		_ = conn.Close()
		return fmt.Errorf("enable publisher confirms: %w", err)
	}
	if err := DeclareQueues(ch); err != nil {
		_ = conn.Close()
		return err
	}
	p.conn, p.ch = conn, ch
	return nil
}

func (p *Publisher) closeLocked() {
	if p.conn != nil {
		_ = p.conn.Close()
	}
	p.conn, p.ch = nil, nil
}

// Close closes the connection.
func (p *Publisher) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.closeLocked()
}

// Publish encodes the event as JSON and sends it to the queue.
func (p *Publisher) Publish(ctx context.Context, queue string, event any) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}
	return p.PublishRaw(ctx, queue, body)
}

// PublishRaw sends a ready JSON body as a persistent message and waits for the broker's confirmation.
func (p *Publisher) PublishRaw(ctx context.Context, queue string, body []byte) error {
	ctx, span, headers := tracing.StartPublish(ctx, queue)
	err := p.publish(ctx, queue, body, headers)
	tracing.End(span, err)
	return err
}

func (p *Publisher) publish(ctx context.Context, queue string, body []byte, headers amqp.Table) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.ch == nil || p.ch.IsClosed() {
		p.closeLocked()
		if err := p.connect(); err != nil {
			return err
		}
	}

	confirmation, err := p.ch.PublishWithDeferredConfirmWithContext(ctx, "", queue, false, false, amqp.Publishing{
		ContentType:  "application/json",
		DeliveryMode: amqp.Persistent,
		Headers:      headers,
		Timestamp:    time.Now(),
		Body:         body,
	})
	if err != nil {
		p.closeLocked()
		return fmt.Errorf("publish to %s: %w", queue, err)
	}
	acked, err := confirmation.WaitContext(ctx)
	if err != nil {
		p.closeLocked()
		return fmt.Errorf("confirm publish to %s: %w", queue, err)
	}
	if !acked {
		return fmt.Errorf("publish to %s: broker rejected the message", queue)
	}
	return nil
}
