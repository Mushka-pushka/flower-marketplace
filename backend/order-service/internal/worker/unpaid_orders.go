package worker

import (
	"context"
	"log/slog"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/service"
)

// RunUnpaidOrderSweeper cancels orders that stayed unpaid longer than ttl, until ctx ends.
// It also runs once at start to catch up after a downtime.
func RunUnpaidOrderSweeper(ctx context.Context, orders *service.OrderService, ttl, every time.Duration) error {
	sweep := func() {
		cancelled, err := orders.CancelUnpaidOrders(ctx, ttl)
		if err != nil {
			slog.Error("cancel unpaid orders", "error", err)
			return
		}
		if cancelled > 0 {
			slog.Info("unpaid orders cancelled", "count", cancelled)
		}
	}

	sweep()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			sweep()
		}
	}
}
