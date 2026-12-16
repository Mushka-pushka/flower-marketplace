package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/repository"
)

// PaymentStore is the storage the payment service depends on.
type PaymentStore interface {
	Create(ctx context.Context, p *models.Payment) (*models.Payment, error)
	GetByID(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	GetByOrderID(ctx context.Context, orderID uuid.UUID) (*models.Payment, error)
	RecordFailedAttempt(ctx context.Context, id uuid.UUID, code, message string, maxAttempts int) (*models.Payment, error)
	MarkCompleted(ctx context.Context, id uuid.UUID, transactionID, brand, last4 string) (*models.Payment, error)
	MarkRefunded(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	CancelPendingByOrder(ctx context.Context, orderID uuid.UUID) (bool, error)
	ExpirePending(ctx context.Context) (int64, error)
	MarkNotified(ctx context.Context, id uuid.UUID) error
	ListUnnotified(ctx context.Context, minAge time.Duration, limit int) ([]*models.Payment, error)
}

var _ PaymentStore = (*repository.PaymentRepository)(nil)
