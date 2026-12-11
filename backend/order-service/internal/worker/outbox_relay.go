package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

const (
	outboxInterval  = time.Second
	outboxBatchSize = 50
	outboxKeepSent  = 7 * 24 * time.Hour
	outboxPurgeEach = time.Hour
)

// OutboxRelay publishes events stored by the order service to RabbitMQ.
type OutboxRelay struct {
	repo      *repository.OutboxRepository
	publisher *messaging.Publisher
}

// NewOutboxRelay creates an OutboxRelay.
func NewOutboxRelay(repo *repository.OutboxRepository, publisher *messaging.Publisher) *OutboxRelay {
	return &OutboxRelay{repo: repo, publisher: publisher}
}

// Run publishes pending events until ctx is cancelled.
func (w *OutboxRelay) Run(ctx context.Context) error {
	ticker := time.NewTicker(outboxInterval)
	defer ticker.Stop()
	lastPurge := time.Now()

	for {
		w.flush(ctx)
		if time.Since(lastPurge) >= outboxPurgeEach {
			if n, err := w.repo.PurgeSent(ctx, outboxKeepSent); err != nil {
				slog.Warn("purge outbox", "error", err)
			} else if n > 0 {
				slog.Info("purged sent outbox events", "count", n)
			}
			lastPurge = time.Now()
		}

		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
}

func (w *OutboxRelay) flush(ctx context.Context) {
	for ctx.Err() == nil {
		sent, err := w.repo.Dispatch(ctx, outboxBatchSize, w.publisher.PublishRaw)
		if err != nil {
			slog.Warn("outbox dispatch failed, will retry", "sent", sent, "error", err)
			return
		}
		if sent < outboxBatchSize {
			return
		}
	}
}
