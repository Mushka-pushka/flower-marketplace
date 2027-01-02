package messaging

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/tracing"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	reconnectMin = time.Second
	reconnectMax = 30 * time.Second
)

// dial connects to RabbitMQ with a bounded connect timeout and heartbeats,
// so a dead connection is noticed within seconds.
func dial(url string) (*amqp.Connection, error) {
	return amqp.DialConfig(url, amqp.Config{
		Heartbeat: 10 * time.Second,
		Locale:    "en_US",
		Dial:      amqp.DefaultDial(5 * time.Second),
	})
}

// RunConsumer consumes queue until ctx ends. After a lost connection, a closed channel
// or a failed connect it waits with growing delay and starts again.
func RunConsumer(ctx context.Context, url, queue string, prefetch int, handle func(context.Context, amqp.Delivery)) error {
	delay := reconnectMin
	for ctx.Err() == nil {
		started, err := consumeOnce(ctx, url, queue, prefetch, handle)
		if ctx.Err() != nil {
			return nil
		}
		if started {
			delay = reconnectMin
		}
		slog.Warn("consumer stopped, reconnecting", "queue", queue, "error", err, "retry_in", delay.String())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, reconnectMax)
	}
	return nil
}

// consumeOnce reports whether consuming started and why it ended.
func consumeOnce(ctx context.Context, url, queue string, prefetch int, handle func(context.Context, amqp.Delivery)) (bool, error) {
	conn, err := dial(url)
	if err != nil {
		return false, fmt.Errorf("connect to RabbitMQ: %w", err)
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return false, fmt.Errorf("open channel: %w", err)
	}
	if err := DeclareQueues(ch); err != nil {
		return false, err
	}
	if err := ch.Qos(prefetch, 0, false); err != nil {
		return false, fmt.Errorf("set qos: %w", err)
	}
	msgs, err := ch.Consume(queue, "", false, false, false, false, nil)
	if err != nil {
		return false, fmt.Errorf("consume %s: %w", queue, err)
	}
	slog.Info("consumer started", "queue", queue)

	for {
		select {
		case <-ctx.Done():
			return true, nil
		case msg, ok := <-msgs:
			if !ok {
				return true, errors.New("delivery channel closed")
			}
			msgCtx, span := tracing.StartConsume(ctx, queue, msg)
			handle(msgCtx, msg)
			span.End()
		}
	}
}
