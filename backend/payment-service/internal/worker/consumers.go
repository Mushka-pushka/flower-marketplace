// Package worker contains the RabbitMQ consumers and background jobs of the payment service.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/service"
)

const (
	prefetchCount = 10
	retryDelay    = 2 * time.Second
)

var errMalformed = errors.New("malformed event")

type handler func(ctx context.Context, body []byte) error

// ConsumeOrderCreated opens a pending payment for every new order.
func ConsumeOrderCreated(ctx context.Context, url string, payments *service.PaymentService) error {
	return consume(ctx, url, messaging.QueueOrderCreated, func(ctx context.Context, body []byte) error {
		var event service.OrderCreatedEvent
		if err := json.Unmarshal(body, &event); err != nil {
			return fmt.Errorf("%w: %v", errMalformed, err)
		}
		return payments.HandleOrderCreated(ctx, event)
	})
}

// ConsumeOrderCancelled cancels or refunds the payment of a cancelled order.
func ConsumeOrderCancelled(ctx context.Context, url string, payments *service.PaymentService) error {
	return consume(ctx, url, messaging.QueueOrderCancelled, func(ctx context.Context, body []byte) error {
		var event service.OrderCancelledEvent
		if err := json.Unmarshal(body, &event); err != nil {
			return fmt.Errorf("%w: %v", errMalformed, err)
		}
		return payments.HandleOrderCancelled(ctx, event)
	})
}

// RunMaintenance periodically expires unpaid payments and redelivers payment events.
func RunMaintenance(ctx context.Context, payments *service.PaymentService, every time.Duration) error {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			payments.Maintain(ctx)
		}
	}
}

// consume runs the consumer loop via messaging.RunConsumer, reconnecting on failure.
func consume(ctx context.Context, url, queue string, handle handler) error {
	return messaging.RunConsumer(ctx, url, queue, prefetchCount, func(ctx context.Context, msg amqp.Delivery) {
		process(ctx, queue, msg, handle)
	})
}

func process(ctx context.Context, queue string, msg amqp.Delivery, handle handler) {
	err := handle(ctx, msg.Body)
	if err == nil {
		_ = msg.Ack(false)
		return
	}
	if isPermanent(err) {
		slog.Warn("event not applied", "queue", queue, "reason", err.Error())
		_ = msg.Ack(false)
		return
	}

	slog.Error("handle event, will retry", "queue", queue, "error", err)
	select {
	case <-time.After(retryDelay):
	case <-ctx.Done():
	}
	_ = msg.Nack(false, true)
}

// isPermanent reports whether retrying the event cannot help.
func isPermanent(err error) bool {
	if errors.Is(err, errMalformed) {
		return true
	}
	kind, ok := service.KindOf(err)
	return ok && kind != service.KindUnavailable
}
