// Package repository contains PostgreSQL data access code of the payment service.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/models"
)

// Errors returned by the repository.
var (
	ErrPaymentNotFound = errors.New("payment not found")
	// ErrActivePaymentExists means the order already has a pending or completed payment.
	ErrActivePaymentExists = errors.New("order already has an active payment")
	// ErrStatusConflict means the payment is not in the status the change requires.
	ErrStatusConflict = errors.New("payment status does not allow this change")
)

const paymentColumns = `id, order_id, customer_id, amount, currency, status, payment_method, provider,
	COALESCE(transaction_id, ''), COALESCE(card_brand, ''), COALESCE(card_last4, ''),
	COALESCE(failure_code, ''), COALESCE(failure_message, ''), attempts, COALESCE(payment_url, ''),
	expires_at, completed_at, refunded_at, created_at, updated_at`

// PaymentRepository provides access to payments.
type PaymentRepository struct {
	db *pgxpool.Pool
}

// NewPaymentRepository creates a PaymentRepository.
func NewPaymentRepository(db *pgxpool.Pool) *PaymentRepository {
	return &PaymentRepository{db: db}
}

// Create stores a new payment. A payment created as completed (cash) gets its completion time.
// It returns ErrActivePaymentExists if the order already has a pending or completed payment.
func (r *PaymentRepository) Create(ctx context.Context, p *models.Payment) (*models.Payment, error) {
	row := r.db.QueryRow(ctx, `
		INSERT INTO payments (id, order_id, customer_id, amount, currency, status, payment_method,
			provider, transaction_id, payment_url, expires_at, completed_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, NULLIF($9::text, ''), NULLIF($10::text, ''), $11,
			CASE WHEN $12::boolean THEN NOW() END)
		RETURNING `+paymentColumns,
		p.ID, p.OrderID, p.CustomerID, p.Amount, p.Currency, p.Status, p.PaymentMethod,
		p.Provider, p.TransactionID, p.PaymentURL, p.ExpiresAt, p.Status == models.StatusCompleted)

	created, err := scanPayment(row)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return nil, ErrActivePaymentExists
		}
		return nil, fmt.Errorf("insert payment: %w", err)
	}
	return created, nil
}

// GetByID returns a payment or ErrPaymentNotFound.
func (r *PaymentRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, `SELECT `+paymentColumns+` FROM payments WHERE id = $1`, id))
	return p, mapNoRows(err, ErrPaymentNotFound)
}

// GetByOrderID returns the most relevant payment of an order: the open or completed one if
// there is any, otherwise the latest.
func (r *PaymentRepository) GetByOrderID(ctx context.Context, orderID uuid.UUID) (*models.Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, `
		SELECT `+paymentColumns+` FROM payments WHERE order_id = $1
		ORDER BY (status IN ('pending', 'completed')) DESC, created_at DESC LIMIT 1`, orderID))
	return p, mapNoRows(err, ErrPaymentNotFound)
}

// RecordFailedAttempt stores a declined attempt of a pending payment and marks the payment as
// failed once maxAttempts is reached. It returns ErrStatusConflict if the payment is not pending.
func (r *PaymentRepository) RecordFailedAttempt(ctx context.Context, id uuid.UUID, code, message string, maxAttempts int) (*models.Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, `
		UPDATE payments
		SET attempts = attempts + 1, failure_code = $2, failure_message = $3,
		    status = CASE WHEN attempts + 1 >= $4 THEN 'failed' ELSE status END,
		    updated_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING `+paymentColumns, id, code, message, maxAttempts))
	return p, mapNoRows(err, ErrStatusConflict)
}

// MarkCompleted marks a pending payment as paid. It returns ErrStatusConflict if the payment
// is not pending, so a payment can only be completed once.
func (r *PaymentRepository) MarkCompleted(ctx context.Context, id uuid.UUID, transactionID, brand, last4 string) (*models.Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, `
		UPDATE payments
		SET status = 'completed', transaction_id = $2, card_brand = $3, card_last4 = $4,
		    failure_code = NULL, failure_message = NULL, attempts = attempts + 1,
		    completed_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'pending'
		RETURNING `+paymentColumns, id, transactionID, brand, last4))
	return p, mapNoRows(err, ErrStatusConflict)
}

// MarkRefunded marks a completed payment as refunded. It returns ErrStatusConflict otherwise.
func (r *PaymentRepository) MarkRefunded(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	p, err := scanPayment(r.db.QueryRow(ctx, `
		UPDATE payments SET status = 'refunded', refunded_at = NOW(), updated_at = NOW()
		WHERE id = $1 AND status = 'completed'
		RETURNING `+paymentColumns, id))
	return p, mapNoRows(err, ErrStatusConflict)
}

// CancelPendingByOrder cancels the pending payment of an order, if any, and reports whether one was cancelled.
func (r *PaymentRepository) CancelPendingByOrder(ctx context.Context, orderID uuid.UUID) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE payments SET status = 'cancelled', failure_code = 'order_cancelled', updated_at = NOW()
		WHERE order_id = $1 AND status = 'pending'`, orderID)
	if err != nil {
		return false, fmt.Errorf("cancel pending payment: %w", err)
	}
	return tag.RowsAffected() > 0, nil
}

// ExpirePending cancels pending payments whose time to pay has run out and returns their number.
func (r *PaymentRepository) ExpirePending(ctx context.Context) (int64, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE payments SET status = 'cancelled', failure_code = 'expired', updated_at = NOW()
		WHERE status = 'pending' AND expires_at < NOW()`)
	if err != nil {
		return 0, fmt.Errorf("expire pending payments: %w", err)
	}
	return tag.RowsAffected(), nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPayment(row rowScanner) (*models.Payment, error) {
	var (
		p                                  models.Payment
		expiresAt, completedAt, refundedAt *time.Time
	)
	err := row.Scan(&p.ID, &p.OrderID, &p.CustomerID, &p.Amount, &p.Currency, &p.Status, &p.PaymentMethod,
		&p.Provider, &p.TransactionID, &p.CardBrand, &p.CardLast4, &p.FailureCode, &p.FailureMessage,
		&p.Attempts, &p.PaymentURL, &expiresAt, &completedAt, &refundedAt, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	p.ExpiresAt, p.CompletedAt, p.RefundedAt = expiresAt, completedAt, refundedAt
	return &p, nil
}

func mapNoRows(err, notFound error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return notFound
	}
	return err
}

// MarkNotified records that the order service was told about a completed payment.
func (r *PaymentRepository) MarkNotified(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE payments SET order_notified_at = NOW() WHERE id = $1`, id)
	return err
}

// ListUnnotified returns completed payments older than minAge whose event was not delivered yet.
func (r *PaymentRepository) ListUnnotified(ctx context.Context, minAge time.Duration, limit int) ([]*models.Payment, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+paymentColumns+` FROM payments
		WHERE status = 'completed' AND order_notified_at IS NULL
		  AND completed_at < NOW() - make_interval(secs => $1::double precision)
		ORDER BY completed_at LIMIT $2`, minAge.Seconds(), limit)
	if err != nil {
		return nil, fmt.Errorf("query unnotified payments: %w", err)
	}
	defer rows.Close()

	var payments []*models.Payment
	for rows.Next() {
		p, err := scanPayment(rows)
		if err != nil {
			return nil, fmt.Errorf("scan payment: %w", err)
		}
		payments = append(payments, p)
	}
	return payments, rows.Err()
}
