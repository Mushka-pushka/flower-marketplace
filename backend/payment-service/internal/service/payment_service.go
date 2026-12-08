package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/client"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/provider"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/repository"
)

const (
	roleAdmin          = "admin"
	orderStatusPending = "pending"

	// maxAttempts is the number of declined attempts after which a payment is closed as failed.
	maxAttempts = 3

	sideEffectTimeout = 15 * time.Second
	republishAfter    = 10 * time.Second
	republishBatch    = 50
)

// Actor is the authenticated user performing a request.
type Actor struct {
	ID   uuid.UUID
	Role string
}

type orderLookup interface {
	GetOrder(ctx context.Context, id uuid.UUID) (*client.OrderSummary, error)
}

type gateway interface {
	Charge(ctx context.Context, req provider.ChargeRequest) (provider.ChargeResult, error)
	Refund(ctx context.Context, transactionID string, amount float64) (string, error)
}

type eventPublisher interface {
	Publish(ctx context.Context, queue string, event any) error
}

// OrderCreatedEvent is the payload of the order.created event.
type OrderCreatedEvent struct {
	OrderID    string  `json:"order_id"`
	CustomerID string  `json:"customer_id"`
	Total      float64 `json:"total"`
	Status     string  `json:"status"`
}

// OrderCancelledEvent is the payload of the order.cancelled event.
type OrderCancelledEvent struct {
	OrderID string `json:"order_id"`
}

// PaymentService implements payments on top of a payment gateway.
type PaymentService struct {
	payments *repository.PaymentRepository
	orders   orderLookup
	gateway  gateway
	events   eventPublisher
	ttl      time.Duration
	now      func() time.Time
}

// NewPaymentService creates a PaymentService. ttl is how long a payment waits to be paid.
func NewPaymentService(payments *repository.PaymentRepository, orders orderLookup, gw gateway, events eventPublisher, ttl time.Duration) *PaymentService {
	return &PaymentService{payments: payments, orders: orders, gateway: gw, events: events, ttl: ttl, now: time.Now}
}

// CreatePayment starts a payment for the actor's order. The amount comes from the order.
// An order has at most one open payment: repeating the call returns it (created is false).
// Paying "cash" is accepted at once; "card" waits for Pay.
func (s *PaymentService) CreatePayment(ctx context.Context, actor Actor, req models.CreatePaymentRequest) (payment *models.Payment, created bool, err error) {
	if req.OrderID == uuid.Nil {
		return nil, false, invalid("order_id is required")
	}
	if req.PaymentMethod != models.MethodCard && req.PaymentMethod != models.MethodCash {
		return nil, false, invalid("payment_method must be card or cash")
	}

	order, err := s.loadOrder(ctx, req.OrderID)
	if err != nil {
		return nil, false, err
	}
	if order.CustomerID != actor.ID {
		return nil, false, notFound("order not found")
	}

	existing, err := s.payments.GetByOrderID(ctx, order.ID)
	switch {
	case err == nil:
		switch existing.Status {
		case models.StatusCompleted:
			return nil, false, conflict("order is already paid")
		case models.StatusPending:
			if existing.PaymentMethod == req.PaymentMethod {
				return existing, false, nil
			}
			if _, err := s.payments.CancelPendingByOrder(ctx, order.ID); err != nil {
				return nil, false, err
			}
		}
	case !errors.Is(err, repository.ErrPaymentNotFound):
		return nil, false, err
	}

	if order.CurrentStatus != orderStatusPending {
		return nil, false, conflict(fmt.Sprintf("an order in status %q cannot be paid", order.CurrentStatus))
	}

	payment, err = s.payments.Create(ctx, s.newPayment(order.ID, order.CustomerID, order.TotalAmount, req.PaymentMethod))
	if errors.Is(err, repository.ErrActivePaymentExists) {
		// A concurrent request created the payment first.
		existing, getErr := s.payments.GetByOrderID(ctx, order.ID)
		return existing, false, getErr
	}
	if err != nil {
		return nil, false, err
	}
	if payment.Status == models.StatusCompleted {
		s.notifyOrderPaid(ctx, payment)
	}
	return payment, true, nil
}

// Pay charges the card for a pending card payment. A decline by the bank is a normal outcome:
// the payment is returned with its failure details and may be retried until maxAttempts.
func (s *PaymentService) Pay(ctx context.Context, actor Actor, paymentID uuid.UUID, req models.PayRequest) (*models.Payment, error) {
	payment, err := s.payments.GetByID(ctx, paymentID)
	if errors.Is(err, repository.ErrPaymentNotFound) {
		return nil, notFound("payment not found")
	}
	if err != nil {
		return nil, err
	}
	if payment.CustomerID != actor.ID {
		return nil, notFound("payment not found")
	}
	if payment.PaymentMethod != models.MethodCard {
		return nil, conflict("this payment is not paid by card")
	}
	if payment.Status != models.StatusPending {
		return nil, conflict(fmt.Sprintf("a payment in status %q cannot be paid", payment.Status))
	}
	if payment.ExpiresAt != nil && !s.now().Before(*payment.ExpiresAt) {
		return nil, conflict("the payment has expired, start a new one")
	}

	order, err := s.loadOrder(ctx, payment.OrderID)
	if err != nil {
		return nil, err
	}
	if order.CurrentStatus != orderStatusPending {
		if _, err := s.payments.CancelPendingByOrder(ctx, payment.OrderID); err != nil {
			return nil, err
		}
		return nil, conflict(fmt.Sprintf("an order in status %q cannot be paid", order.CurrentStatus))
	}

	card := provider.Card{Number: req.CardNumber, ExpMonth: req.ExpMonth, ExpYear: req.ExpYear, CVC: req.CVC}
	if err := provider.ValidateCard(card, s.now()); err != nil {
		var cardErr *provider.CardError
		if errors.As(err, &cardErr) {
			return nil, invalid(cardErr.Message)
		}
		return nil, err
	}

	result, err := s.gateway.Charge(ctx, provider.ChargeRequest{
		Reference: payment.ID.String(), Amount: payment.Amount, Currency: payment.Currency, Card: card,
	})
	if err != nil {
		return nil, unavailable("the payment gateway is unavailable, try again later")
	}

	// From here on the bookkeeping must finish even if the client disconnects.
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()

	if !result.Approved {
		failed, err := s.payments.RecordFailedAttempt(ctx, payment.ID, result.FailureCode, result.FailureMessage, maxAttempts)
		if errors.Is(err, repository.ErrStatusConflict) {
			return nil, conflict("the payment is no longer pending")
		}
		return failed, err
	}

	completed, err := s.payments.MarkCompleted(ctx, payment.ID, result.TransactionID, result.CardBrand, result.CardLast4)
	if err != nil {
		// The card was charged but the payment cannot be completed (cancelled or paid by a
		// concurrent request, or a database failure): give the money back.
		s.reverseCharge(ctx, payment, result.TransactionID)
		if errors.Is(err, repository.ErrStatusConflict) {
			return nil, conflict("the payment is no longer pending, the charge was reversed")
		}
		return nil, err
	}

	s.notifyOrderPaid(ctx, completed)
	return completed, nil
}

// GetPayment returns a payment to its customer or an admin.
func (s *PaymentService) GetPayment(ctx context.Context, actor Actor, id uuid.UUID) (*models.Payment, error) {
	payment, err := s.payments.GetByID(ctx, id)
	if errors.Is(err, repository.ErrPaymentNotFound) {
		return nil, notFound("payment not found")
	}
	if err != nil {
		return nil, err
	}
	return payment, authorize(actor, payment)
}

// GetPaymentByOrder returns the most relevant payment of an order to its customer or an admin.
func (s *PaymentService) GetPaymentByOrder(ctx context.Context, actor Actor, orderID uuid.UUID) (*models.Payment, error) {
	payment, err := s.payments.GetByOrderID(ctx, orderID)
	if errors.Is(err, repository.ErrPaymentNotFound) {
		return nil, notFound("payment not found")
	}
	if err != nil {
		return nil, err
	}
	return payment, authorize(actor, payment)
}

// HandleOrderCreated opens a pending card payment for a new order, so the checkout can start at once.
// The event only identifies the order: its state and amount come from the order service, so a stale
// or reordered event cannot open a payment for a cancelled order.
func (s *PaymentService) HandleOrderCreated(ctx context.Context, e OrderCreatedEvent) error {
	orderID, err := uuid.Parse(e.OrderID)
	if err != nil {
		return invalid("malformed order.created event")
	}

	order, err := s.orders.GetOrder(ctx, orderID)
	switch {
	case errors.Is(err, client.ErrOrderNotFound):
		return nil
	case errors.Is(err, client.ErrOrderServiceUnavailable):
		return unavailable("the order service is unavailable")
	case err != nil:
		return err
	}
	if order.CurrentStatus != orderStatusPending {
		return nil
	}

	_, err = s.payments.Create(ctx, s.newPayment(order.ID, order.CustomerID, order.TotalAmount, models.MethodCard))
	if errors.Is(err, repository.ErrActivePaymentExists) {
		return nil
	}
	return err
}

// HandleOrderCancelled cancels an unpaid payment or refunds a paid one.
func (s *PaymentService) HandleOrderCancelled(ctx context.Context, e OrderCancelledEvent) error {
	orderID, err := uuid.Parse(e.OrderID)
	if err != nil {
		return invalid("malformed order.cancelled event")
	}

	cancelled, err := s.payments.CancelPendingByOrder(ctx, orderID)
	if err != nil || cancelled {
		return err
	}

	payment, err := s.payments.GetByOrderID(ctx, orderID)
	if errors.Is(err, repository.ErrPaymentNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if payment.Status != models.StatusCompleted {
		return nil
	}

	if payment.PaymentMethod == models.MethodCard {
		if _, err := s.gateway.Refund(ctx, payment.TransactionID, payment.Amount); err != nil {
			return fmt.Errorf("refund payment %s: %w", payment.ID, err)
		}
	}
	if _, err := s.payments.MarkRefunded(ctx, payment.ID); err != nil && !errors.Is(err, repository.ErrStatusConflict) {
		return err
	}
	slog.InfoContext(ctx, "payment refunded", "payment_id", payment.ID, "order_id", orderID)
	return nil
}

// Maintain expires payments nobody paid and redelivers payment events the order service has not received.
func (s *PaymentService) Maintain(ctx context.Context) {
	if n, err := s.payments.ExpirePending(ctx); err != nil {
		slog.ErrorContext(ctx, "expire payments", "error", err)
	} else if n > 0 {
		slog.InfoContext(ctx, "payments expired", "count", n)
	}

	unnotified, err := s.payments.ListUnnotified(ctx, republishAfter, republishBatch)
	if err != nil {
		slog.ErrorContext(ctx, "list undelivered payment events", "error", err)
		return
	}
	for _, payment := range unnotified {
		s.notifyOrderPaid(ctx, payment)
	}
}

func (s *PaymentService) newPayment(orderID, customerID uuid.UUID, amount float64, method string) *models.Payment {
	id := uuid.New()
	p := &models.Payment{
		ID: id, OrderID: orderID, CustomerID: customerID, Amount: amount,
		Currency: models.CurrencyBYN, PaymentMethod: method,
	}
	if method == models.MethodCash {
		// Cash is paid on delivery; the sandbox accepts it at once.
		p.Status = models.StatusCompleted
		p.Provider = "cash"
		p.TransactionID = "cash_" + id.String()[:8]
		return p
	}
	expiresAt := s.now().Add(s.ttl)
	p.Status = models.StatusPending
	p.Provider = "sandbox"
	p.PaymentURL = "/payment/checkout/" + id.String()
	p.ExpiresAt = &expiresAt
	return p
}

func (s *PaymentService) loadOrder(ctx context.Context, id uuid.UUID) (*client.OrderSummary, error) {
	order, err := s.orders.GetOrder(ctx, id)
	switch {
	case errors.Is(err, client.ErrOrderNotFound):
		return nil, notFound("order not found")
	case errors.Is(err, client.ErrOrderServiceUnavailable):
		return nil, unavailable("the order service is temporarily unavailable, try again later")
	case err != nil:
		return nil, err
	}
	return order, nil
}

// notifyOrderPaid tells the order service about a completed payment. If that fails, Maintain retries.
func (s *PaymentService) notifyOrderPaid(ctx context.Context, p *models.Payment) {
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()

	err := s.events.Publish(ctx, messaging.QueuePaymentCompleted, messaging.PaymentCompletedEvent{
		Event:         messaging.EventPaymentCompleted,
		OrderID:       p.OrderID.String(),
		PaymentID:     p.ID.String(),
		Amount:        p.Amount,
		TransactionID: p.TransactionID,
		Timestamp:     time.Now().Unix(),
	})
	if err != nil {
		slog.WarnContext(ctx, "publish payment event, it will be retried", "payment_id", p.ID, "error", err)
		return
	}
	if err := s.payments.MarkNotified(ctx, p.ID); err != nil {
		slog.WarnContext(ctx, "mark payment event delivered", "payment_id", p.ID, "error", err)
	}
}

// reverseCharge gives the money of a charge back; a failure needs manual attention.
func (s *PaymentService) reverseCharge(ctx context.Context, p *models.Payment, transactionID string) {
	if _, err := s.gateway.Refund(ctx, transactionID, p.Amount); err != nil {
		slog.ErrorContext(ctx, "CHARGE NOT REVERSED, fix manually",
			"payment_id", p.ID, "transaction_id", transactionID, "error", err)
	}
}

// authorize allows the payment's customer and admins; others get "not found" so IDs cannot be probed.
func authorize(actor Actor, p *models.Payment) error {
	if actor.Role == roleAdmin || p.CustomerID == actor.ID {
		return nil
	}
	return notFound("payment not found")
}

func sideEffectContext(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), sideEffectTimeout)
}
