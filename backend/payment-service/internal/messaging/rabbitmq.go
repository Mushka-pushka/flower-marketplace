// Package messaging contains the RabbitMQ publisher and the queue and event definitions.
package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/tracing"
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

// Publish sends the event to the queue as a persistent message and waits for the broker's confirmation.
func (p *Publisher) Publish(ctx context.Context, queue string, event any) error {
	ctx, span, headers := tracing.StartPublish(ctx, queue)
	err := p.publish(ctx, queue, event, headers)
	tracing.End(span, err)
	return err
}

func (p *Publisher) publish(ctx context.Context, queue string, event any, headers amqp.Table) error {
	body, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode event: %w", err)
	}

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
