// Package worker contains RabbitMQ consumers of the order service.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

const (
	prefetchCount = 10
	retryDelay    = 2 * time.Second
)

// PaymentWorker applies successful payments reported by the payment service to orders.
type PaymentWorker struct {
	orders *service.OrderService
	ch     *amqp.Channel
}

// NewPaymentWorker creates a PaymentWorker consuming from the given channel.
func NewPaymentWorker(orders *service.OrderService, ch *amqp.Channel) *PaymentWorker {
	return &PaymentWorker{orders: orders, ch: ch}
}

// Run consumes payment events until ctx is cancelled or the channel closes.
func (w *PaymentWorker) Run(ctx context.Context) error {
	if err := w.ch.Qos(prefetchCount, 0, false); err != nil {
		return fmt.Errorf("set qos: %w", err)
	}
	msgs, err := w.ch.Consume(messaging.QueuePaymentCompleted, "", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", messaging.QueuePaymentCompleted, err)
	}
	slog.Info("payment worker started", "queue", messaging.QueuePaymentCompleted)

	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-msgs:
			if !ok {
				return errors.New("payment consumer channel closed")
			}
			w.handle(ctx, msg)
		}
	}
}

func (w *PaymentWorker) handle(ctx context.Context, msg amqp.Delivery) {
	var event struct {
		OrderID string `json:"order_id"`
	}
	orderID, err := uuid.Parse("")
	if jsonErr := json.Unmarshal(msg.Body, &event); jsonErr == nil {
		orderID, err = uuid.Parse(event.OrderID)
	} else {
		err = jsonErr
	}
	if err != nil {
		slog.Warn("drop malformed payment event", "error", err)
		_ = msg.Nack(false, false)
		return
	}

	err = w.orders.MarkPaid(ctx, orderID)
	if err == nil {
		slog.Info("order marked as paid", "order_id", orderID)
		_ = msg.Ack(false)
		return
	}

	// A missing order or a status that cannot become "paid" will not change by retrying.
	if kind, ok := service.KindOf(err); ok && (kind == service.KindNotFound || kind == service.KindConflict) {
		slog.Warn("payment event not applied", "order_id", orderID, "reason", err.Error())
		_ = msg.Ack(false)
		return
	}

	slog.Error("apply payment event, will retry", "order_id", orderID, "error", err)
	sleep(ctx, retryDelay)
	_ = msg.Nack(false, true)
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-time.After(d):
	case <-ctx.Done():
	}
}
