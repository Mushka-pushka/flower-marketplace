package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/client"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/provider"
	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/repository"
)

var errBoom = errors.New("boom")

type fakePayments struct {
	create         func(ctx context.Context, p *models.Payment) (*models.Payment, error)
	getByID        func(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	getByOrder     func(ctx context.Context, orderID uuid.UUID) (*models.Payment, error)
	recordFailed   func(ctx context.Context, id uuid.UUID, code, message string, maxAttempts int) (*models.Payment, error)
	markCompleted  func(ctx context.Context, id uuid.UUID, tx, brand, last4 string) (*models.Payment, error)
	markRefunded   func(ctx context.Context, id uuid.UUID) (*models.Payment, error)
	cancelPending  func(ctx context.Context, orderID uuid.UUID) (bool, error)
	expire         func(ctx context.Context) (int64, error)
	markNotified   func(ctx context.Context, id uuid.UUID) error
	listUnnotified func(ctx context.Context, minAge time.Duration, limit int) ([]*models.Payment, error)

	created        []*models.Payment
	cancelCalls    int
	refundedMarks  int
	notified       []uuid.UUID
	maxAttemptsArg int
}

func (f *fakePayments) Create(ctx context.Context, p *models.Payment) (*models.Payment, error) {
	f.created = append(f.created, p)
	if f.create != nil {
		return f.create(ctx, p)
	}
	return p, nil
}

func (f *fakePayments) GetByID(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	if f.getByID != nil {
		return f.getByID(ctx, id)
	}
	return nil, repository.ErrPaymentNotFound
}

func (f *fakePayments) GetByOrderID(ctx context.Context, orderID uuid.UUID) (*models.Payment, error) {
	if f.getByOrder != nil {
		return f.getByOrder(ctx, orderID)
	}
	return nil, repository.ErrPaymentNotFound
}

func (f *fakePayments) RecordFailedAttempt(ctx context.Context, id uuid.UUID, code, message string, maxAttempts int) (*models.Payment, error) {
	f.maxAttemptsArg = maxAttempts
	if f.recordFailed != nil {
		return f.recordFailed(ctx, id, code, message, maxAttempts)
	}
	return &models.Payment{ID: id, Status: models.StatusFailed, FailureCode: code, FailureMessage: message, Attempts: 1}, nil
}

func (f *fakePayments) MarkCompleted(ctx context.Context, id uuid.UUID, tx, brand, last4 string) (*models.Payment, error) {
	if f.markCompleted != nil {
		return f.markCompleted(ctx, id, tx, brand, last4)
	}
	return &models.Payment{ID: id, Status: models.StatusCompleted, TransactionID: tx, CardBrand: brand, CardLast4: last4}, nil
}

func (f *fakePayments) MarkRefunded(ctx context.Context, id uuid.UUID) (*models.Payment, error) {
	f.refundedMarks++
	if f.markRefunded != nil {
		return f.markRefunded(ctx, id)
	}
	return &models.Payment{ID: id, Status: models.StatusRefunded}, nil
}

func (f *fakePayments) CancelPendingByOrder(ctx context.Context, orderID uuid.UUID) (bool, error) {
	f.cancelCalls++
	if f.cancelPending != nil {
		return f.cancelPending(ctx, orderID)
	}
	return false, nil
}

func (f *fakePayments) ExpirePending(ctx context.Context) (int64, error) {
	if f.expire != nil {
		return f.expire(ctx)
	}
	return 0, nil
}

func (f *fakePayments) MarkNotified(ctx context.Context, id uuid.UUID) error {
	f.notified = append(f.notified, id)
	if f.markNotified != nil {
		return f.markNotified(ctx, id)
	}
	return nil
}

func (f *fakePayments) ListUnnotified(ctx context.Context, minAge time.Duration, limit int) ([]*models.Payment, error) {
	if f.listUnnotified != nil {
		return f.listUnnotified(ctx, minAge, limit)
	}
	return nil, nil
}

type fakeOrders struct {
	get func(ctx context.Context, id uuid.UUID) (*client.OrderSummary, error)
}

func (f *fakeOrders) GetOrder(ctx context.Context, id uuid.UUID) (*client.OrderSummary, error) {
	return f.get(ctx, id)
}

type refundCall struct {
	transactionID string
	amount        float64
}

type fakeGateway struct {
	charge  func(ctx context.Context, req provider.ChargeRequest) (provider.ChargeResult, error)
	refund  func(ctx context.Context, tx string, amount float64) (string, error)
	charged []provider.ChargeRequest
	refunds []refundCall
}

func (f *fakeGateway) Charge(ctx context.Context, req provider.ChargeRequest) (provider.ChargeResult, error) {
	f.charged = append(f.charged, req)
	if f.charge != nil {
		return f.charge(ctx, req)
	}
	return provider.ChargeResult{Approved: true, TransactionID: "txn_1", CardBrand: "visa", CardLast4: "4242"}, nil
}

func (f *fakeGateway) Refund(ctx context.Context, tx string, amount float64) (string, error) {
	f.refunds = append(f.refunds, refundCall{tx, amount})
	if f.refund != nil {
		return f.refund(ctx, tx, amount)
	}
	return "re_1", nil
}

type publishedEvent struct {
	queue string
	event any
}

type fakeEvents struct {
	publish   func(ctx context.Context, queue string, event any) error
	published []publishedEvent
}

func (f *fakeEvents) Publish(ctx context.Context, queue string, event any) error {
	f.published = append(f.published, publishedEvent{queue, event})
	if f.publish != nil {
		return f.publish(ctx, queue, event)
	}
	return nil
}

type env struct {
	svc      *PaymentService
	payments *fakePayments
	orders   *fakeOrders
	gw       *fakeGateway
	events   *fakeEvents
	actor    Actor
	order    *client.OrderSummary
	now      time.Time
}

func newEnv() *env {
	e := &env{now: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	e.actor = Actor{ID: uuid.New(), Role: "customer"}
	e.order = &client.OrderSummary{ID: uuid.New(), CustomerID: e.actor.ID, TotalAmount: 50, CurrentStatus: orderStatusPending}
	e.payments = &fakePayments{}
	e.orders = &fakeOrders{get: func(context.Context, uuid.UUID) (*client.OrderSummary, error) { return e.order, nil }}
	e.gw = &fakeGateway{}
	e.events = &fakeEvents{}
	e.svc = NewPaymentService(e.payments, e.orders, e.gw, e.events, 30*time.Minute)
	e.svc.now = func() time.Time { return e.now }
	return e
}

func (e *env) pendingCardPayment() *models.Payment {
	expires := e.now.Add(10 * time.Minute)
	return &models.Payment{
		ID: uuid.New(), OrderID: e.order.ID, CustomerID: e.actor.ID, Amount: 50, Currency: models.CurrencyBYN,
		PaymentMethod: models.MethodCard, Status: models.StatusPending, ExpiresAt: &expires,
	}
}

func wantKind(t *testing.T, err error, want Kind) {
	t.Helper()
	got, ok := KindOf(err)
	if !ok || got != want {
		t.Fatalf("err = %v, want kind %v", err, want)
	}
}

func checkErr(t *testing.T, err error, kind Kind, want error) {
	t.Helper()
	switch {
	case kind != 0:
		wantKind(t, err, kind)
	case want != nil:
		if !errors.Is(err, want) {
			t.Fatalf("err = %v, want %v", err, want)
		}
	default:
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	}
}

func validPayRequest() models.PayRequest {
	return models.PayRequest{CardNumber: "4242 4242 4242 4242", ExpMonth: 12, ExpYear: 2030, CVC: "123"}
}

func TestCreatePayment_Rejections(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env, req *models.CreatePaymentRequest)
		kind  Kind
		err   error
	}{
		{"missing order id", func(_ *env, r *models.CreatePaymentRequest) { r.OrderID = uuid.Nil }, KindInvalid, nil},
		{"unknown method", func(_ *env, r *models.CreatePaymentRequest) { r.PaymentMethod = "bitcoin" }, KindInvalid, nil},
		{"order not found", func(e *env, _ *models.CreatePaymentRequest) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) { return nil, client.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"order service unavailable", func(e *env, _ *models.CreatePaymentRequest) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) {
				return nil, client.ErrOrderServiceUnavailable
			}
		}, KindUnavailable, nil},
		{"order lookup failure", func(e *env, _ *models.CreatePaymentRequest) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) { return nil, errBoom }
		}, 0, errBoom},
		{"someone else's order", func(e *env, _ *models.CreatePaymentRequest) { e.order.CustomerID = uuid.New() }, KindNotFound, nil},
		{"already paid", func(e *env, _ *models.CreatePaymentRequest) {
			e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
				return &models.Payment{Status: models.StatusCompleted}, nil
			}
		}, KindConflict, nil},
		{"payment lookup failure", func(e *env, _ *models.CreatePaymentRequest) {
			e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) { return nil, errBoom }
		}, 0, errBoom},
		{"cannot cancel the previous pending payment", func(e *env, r *models.CreatePaymentRequest) {
			r.PaymentMethod = models.MethodCash
			e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
				return e.pendingCardPayment(), nil
			}
			e.payments.cancelPending = func(context.Context, uuid.UUID) (bool, error) { return false, errBoom }
		}, 0, errBoom},
		{"order is not pending", func(e *env, _ *models.CreatePaymentRequest) { e.order.CurrentStatus = "cancelled" }, KindConflict, nil},
		{"storage failure", func(e *env, _ *models.CreatePaymentRequest) {
			e.payments.create = func(context.Context, *models.Payment) (*models.Payment, error) { return nil, errBoom }
		}, 0, errBoom},
		{"concurrent creation, then lookup fails", func(e *env, _ *models.CreatePaymentRequest) {
			e.payments.create = func(context.Context, *models.Payment) (*models.Payment, error) {
				return nil, repository.ErrActivePaymentExists
			}
			calls := 0
			e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
				calls++
				if calls == 1 {
					return nil, repository.ErrPaymentNotFound
				}
				return nil, errBoom
			}
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			req := models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCard}
			tt.setup(e, &req)
			p, created, err := e.svc.CreatePayment(context.Background(), e.actor, req)
			checkErr(t, err, tt.kind, tt.err)
			if err == nil || p != nil || created {
				if err != nil && (p != nil || created) {
					t.Fatalf("a rejected request must return no payment, got %v %v", p, created)
				}
			}
		})
	}
}

func TestCreatePayment_Card(t *testing.T) {
	e := newEnv()
	p, created, err := e.svc.CreatePayment(context.Background(), e.actor, models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCard})
	if err != nil || !created {
		t.Fatalf("got %v %v", created, err)
	}
	if p.Status != models.StatusPending || p.Amount != 50 || p.Currency != models.CurrencyBYN || p.Provider != "sandbox" {
		t.Fatalf("unexpected payment: %+v", p)
	}
	if p.PaymentURL != "/payment/checkout/"+p.ID.String() {
		t.Fatalf("payment url = %q", p.PaymentURL)
	}
	if p.ExpiresAt == nil || !p.ExpiresAt.Equal(e.now.Add(30*time.Minute)) {
		t.Fatalf("expires at = %v", p.ExpiresAt)
	}
	if len(e.events.published) != 0 {
		t.Fatal("a pending payment must not publish events")
	}
}

func TestCreatePayment_Cash(t *testing.T) {
	e := newEnv()
	p, created, err := e.svc.CreatePayment(context.Background(), e.actor, models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCash})
	if err != nil || !created {
		t.Fatalf("got %v %v", created, err)
	}
	if p.Status != models.StatusCompleted || p.Provider != "cash" || p.TransactionID != "cash_"+p.ID.String()[:8] {
		t.Fatalf("unexpected payment: %+v", p)
	}
	if len(e.events.published) != 1 || e.events.published[0].queue != messaging.QueuePaymentCompleted {
		t.Fatalf("published: %+v", e.events.published)
	}
	event, ok := e.events.published[0].event.(messaging.PaymentCompletedEvent)
	if !ok || event.PaymentID != p.ID.String() || event.TransactionID != p.TransactionID || event.Amount != 50 {
		t.Fatalf("event: %+v", e.events.published[0].event)
	}
	if len(e.payments.notified) != 1 || e.payments.notified[0] != p.ID {
		t.Fatalf("notified: %v", e.payments.notified)
	}
}

func TestCreatePayment_EventFailuresDoNotFailTheCall(t *testing.T) {
	req := func(e *env) models.CreatePaymentRequest {
		return models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCash}
	}

	t.Run("publish failure is retried later", func(t *testing.T) {
		e := newEnv()
		e.events.publish = func(context.Context, string, any) error { return errBoom }
		if _, created, err := e.svc.CreatePayment(context.Background(), e.actor, req(e)); err != nil || !created {
			t.Fatalf("got %v %v", created, err)
		}
		if len(e.payments.notified) != 0 {
			t.Fatal("an undelivered event must not be marked as notified")
		}
	})

	t.Run("mark notified failure", func(t *testing.T) {
		e := newEnv()
		e.payments.markNotified = func(context.Context, uuid.UUID) error { return errBoom }
		if _, created, err := e.svc.CreatePayment(context.Background(), e.actor, req(e)); err != nil || !created {
			t.Fatalf("got %v %v", created, err)
		}
	})
}

func TestCreatePayment_ExistingPayments(t *testing.T) {
	ctx := context.Background()

	t.Run("a pending payment with the same method is returned", func(t *testing.T) {
		e := newEnv()
		existing := e.pendingCardPayment()
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) { return existing, nil }
		p, created, err := e.svc.CreatePayment(ctx, e.actor, models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCard})
		if err != nil || created || p != existing || len(e.payments.created) != 0 {
			t.Fatalf("got %v %v %v", p, created, err)
		}
	})

	t.Run("a pending payment with another method is replaced", func(t *testing.T) {
		e := newEnv()
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) { return e.pendingCardPayment(), nil }
		p, created, err := e.svc.CreatePayment(ctx, e.actor, models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCash})
		if err != nil || !created || p.PaymentMethod != models.MethodCash || e.payments.cancelCalls != 1 {
			t.Fatalf("got %v %v %v cancels=%d", p, created, err, e.payments.cancelCalls)
		}
	})

	t.Run("a failed payment does not block a new one", func(t *testing.T) {
		e := newEnv()
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
			return &models.Payment{Status: models.StatusFailed}, nil
		}
		_, created, err := e.svc.CreatePayment(ctx, e.actor, models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCard})
		if err != nil || !created {
			t.Fatalf("got %v %v", created, err)
		}
	})

	t.Run("a concurrent request wins the race", func(t *testing.T) {
		e := newEnv()
		winner := e.pendingCardPayment()
		e.payments.create = func(context.Context, *models.Payment) (*models.Payment, error) {
			return nil, repository.ErrActivePaymentExists
		}
		calls := 0
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
			calls++
			if calls == 1 {
				return nil, repository.ErrPaymentNotFound
			}
			return winner, nil
		}
		p, created, err := e.svc.CreatePayment(ctx, e.actor, models.CreatePaymentRequest{OrderID: e.order.ID, PaymentMethod: models.MethodCard})
		if err != nil || created || p != winner {
			t.Fatalf("got %v %v %v", p, created, err)
		}
	})
}

func TestPay_Rejections(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env, p *models.Payment, req *models.PayRequest)
		kind  Kind
		err   error
	}{
		{"payment not found", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return nil, repository.ErrPaymentNotFound }
		}, KindNotFound, nil},
		{"payment lookup failure", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return nil, errBoom }
		}, 0, errBoom},
		{"someone else's payment", func(_ *env, p *models.Payment, _ *models.PayRequest) { p.CustomerID = uuid.New() }, KindNotFound, nil},
		{"cash payment", func(_ *env, p *models.Payment, _ *models.PayRequest) { p.PaymentMethod = models.MethodCash }, KindConflict, nil},
		{"not pending", func(_ *env, p *models.Payment, _ *models.PayRequest) { p.Status = models.StatusCompleted }, KindConflict, nil},
		{"expired", func(e *env, p *models.Payment, _ *models.PayRequest) {
			past := e.now.Add(-time.Second)
			p.ExpiresAt = &past
		}, KindConflict, nil},
		{"expires exactly now", func(e *env, p *models.Payment, _ *models.PayRequest) {
			now := e.now
			p.ExpiresAt = &now
		}, KindConflict, nil},
		{"order not found", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) { return nil, client.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"order no longer pending", func(e *env, _ *models.Payment, _ *models.PayRequest) { e.order.CurrentStatus = "cancelled" }, KindConflict, nil},
		{"order no longer pending and cancel fails", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.order.CurrentStatus = "cancelled"
			e.payments.cancelPending = func(context.Context, uuid.UUID) (bool, error) { return false, errBoom }
		}, 0, errBoom},
		{"invalid card number", func(_ *env, _ *models.Payment, r *models.PayRequest) { r.CardNumber = "1234" }, KindInvalid, nil},
		{"gateway unavailable", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.gw.charge = func(context.Context, provider.ChargeRequest) (provider.ChargeResult, error) {
				return provider.ChargeResult{}, errBoom
			}
		}, KindUnavailable, nil},
		{"declined, payment closed meanwhile", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.gw.charge = func(context.Context, provider.ChargeRequest) (provider.ChargeResult, error) {
				return provider.ChargeResult{Approved: false, FailureCode: "declined"}, nil
			}
			e.payments.recordFailed = func(context.Context, uuid.UUID, string, string, int) (*models.Payment, error) {
				return nil, repository.ErrStatusConflict
			}
		}, KindConflict, nil},
		{"declined, bookkeeping fails", func(e *env, _ *models.Payment, _ *models.PayRequest) {
			e.gw.charge = func(context.Context, provider.ChargeRequest) (provider.ChargeResult, error) {
				return provider.ChargeResult{Approved: false}, nil
			}
			e.payments.recordFailed = func(context.Context, uuid.UUID, string, string, int) (*models.Payment, error) {
				return nil, errBoom
			}
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			p := e.pendingCardPayment()
			e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return p, nil }
			req := validPayRequest()
			tt.setup(e, p, &req)
			_, err := e.svc.Pay(context.Background(), e.actor, p.ID, req)
			checkErr(t, err, tt.kind, tt.err)
			if len(e.events.published) != 0 {
				t.Fatal("a rejected payment must not publish events")
			}
		})
	}
}

func TestPay_OrderNoLongerPendingCancelsPayment(t *testing.T) {
	e := newEnv()
	p := e.pendingCardPayment()
	e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return p, nil }
	e.order.CurrentStatus = "cancelled"
	if _, err := e.svc.Pay(context.Background(), e.actor, p.ID, validPayRequest()); err == nil {
		t.Fatal("expected an error")
	}
	if e.payments.cancelCalls != 1 || len(e.gw.charged) != 0 {
		t.Fatalf("cancel calls = %d, charges = %d", e.payments.cancelCalls, len(e.gw.charged))
	}
}

func TestPay_Approved(t *testing.T) {
	e := newEnv()
	p := e.pendingCardPayment()
	e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return p, nil }

	got, err := e.svc.Pay(context.Background(), e.actor, p.ID, validPayRequest())
	if err != nil {
		t.Fatalf("Pay: %v", err)
	}
	if got.Status != models.StatusCompleted || got.TransactionID != "txn_1" || got.CardLast4 != "4242" {
		t.Fatalf("unexpected payment: %+v", got)
	}
	if len(e.gw.charged) != 1 || e.gw.charged[0].Amount != 50 || e.gw.charged[0].Currency != models.CurrencyBYN || e.gw.charged[0].Reference != p.ID.String() {
		t.Fatalf("charge request: %+v", e.gw.charged)
	}
	if len(e.events.published) != 1 || len(e.payments.notified) != 1 {
		t.Fatalf("published=%d notified=%d", len(e.events.published), len(e.payments.notified))
	}
}

func TestPay_Declined(t *testing.T) {
	e := newEnv()
	p := e.pendingCardPayment()
	e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return p, nil }
	e.gw.charge = func(context.Context, provider.ChargeRequest) (provider.ChargeResult, error) {
		return provider.ChargeResult{Approved: false, FailureCode: "insufficient_funds", FailureMessage: "no money"}, nil
	}

	got, err := e.svc.Pay(context.Background(), e.actor, p.ID, validPayRequest())
	if err != nil {
		t.Fatalf("a decline is a normal outcome, got %v", err)
	}
	if got.Status != models.StatusFailed || got.FailureCode != "insufficient_funds" {
		t.Fatalf("unexpected payment: %+v", got)
	}
	if e.payments.maxAttemptsArg != maxAttempts || len(e.events.published) != 0 {
		t.Fatalf("max attempts = %d, events = %d", e.payments.maxAttemptsArg, len(e.events.published))
	}
}

func TestPay_ChargedButNotCompleted(t *testing.T) {
	tests := []struct {
		name       string
		completeEr error
		refundEr   error
		kind       Kind
		err        error
	}{
		{"payment cancelled meanwhile", repository.ErrStatusConflict, nil, KindConflict, nil},
		{"database failure", errBoom, nil, 0, errBoom},
		{"reversal also fails", repository.ErrStatusConflict, errBoom, KindConflict, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			p := e.pendingCardPayment()
			e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) { return p, nil }
			e.payments.markCompleted = func(context.Context, uuid.UUID, string, string, string) (*models.Payment, error) {
				return nil, tt.completeEr
			}
			e.gw.refund = func(context.Context, string, float64) (string, error) { return "", tt.refundEr }

			_, err := e.svc.Pay(context.Background(), e.actor, p.ID, validPayRequest())
			checkErr(t, err, tt.kind, tt.err)
			if len(e.gw.refunds) != 1 || e.gw.refunds[0].transactionID != "txn_1" || e.gw.refunds[0].amount != 50 {
				t.Fatalf("the charge must be reversed: %+v", e.gw.refunds)
			}
			if len(e.events.published) != 0 {
				t.Fatal("no event for an uncompleted payment")
			}
		})
	}
}

func TestGetPayment(t *testing.T) {
	ctx := context.Background()
	owner := uuid.New()
	payment := &models.Payment{ID: uuid.New(), CustomerID: owner}

	tests := []struct {
		name  string
		actor Actor
		repo  error
		kind  Kind
		err   error
	}{
		{"owner", Actor{ID: owner}, nil, 0, nil},
		{"admin", Actor{ID: uuid.New(), Role: roleAdmin}, nil, 0, nil},
		{"stranger", Actor{ID: uuid.New()}, nil, KindNotFound, nil},
		{"not found", Actor{ID: owner}, repository.ErrPaymentNotFound, KindNotFound, nil},
		{"storage failure", Actor{ID: owner}, errBoom, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run("by id/"+tt.name, func(t *testing.T) {
			e := newEnv()
			e.payments.getByID = func(context.Context, uuid.UUID) (*models.Payment, error) {
				if tt.repo != nil {
					return nil, tt.repo
				}
				return payment, nil
			}
			_, err := e.svc.GetPayment(ctx, tt.actor, payment.ID)
			checkErr(t, err, tt.kind, tt.err)
		})
		t.Run("by order/"+tt.name, func(t *testing.T) {
			e := newEnv()
			e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
				if tt.repo != nil {
					return nil, tt.repo
				}
				return payment, nil
			}
			_, err := e.svc.GetPaymentByOrder(ctx, tt.actor, uuid.New())
			checkErr(t, err, tt.kind, tt.err)
		})
	}
}

func TestHandleOrderCreated(t *testing.T) {
	ctx := context.Background()
	event := func(e *env) OrderCreatedEvent { return OrderCreatedEvent{OrderID: e.order.ID.String()} }

	t.Run("opens a pending card payment", func(t *testing.T) {
		e := newEnv()
		if err := e.svc.HandleOrderCreated(ctx, event(e)); err != nil {
			t.Fatalf("HandleOrderCreated: %v", err)
		}
		if len(e.payments.created) != 1 {
			t.Fatalf("created = %d", len(e.payments.created))
		}
		p := e.payments.created[0]
		if p.OrderID != e.order.ID || p.CustomerID != e.actor.ID || p.Amount != 50 || p.PaymentMethod != models.MethodCard || p.Status != models.StatusPending {
			t.Fatalf("unexpected payment: %+v", p)
		}
	})

	t.Run("malformed event", func(t *testing.T) {
		e := newEnv()
		wantKind(t, e.svc.HandleOrderCreated(ctx, OrderCreatedEvent{OrderID: "nope"}), KindInvalid)
	})

	tests := []struct {
		name  string
		setup func(e *env)
		kind  Kind
		err   error
	}{
		{"order is gone", func(e *env) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) { return nil, client.ErrOrderNotFound }
		}, 0, nil},
		{"order is not pending", func(e *env) { e.order.CurrentStatus = "cancelled" }, 0, nil},
		{"payment already exists", func(e *env) {
			e.payments.create = func(context.Context, *models.Payment) (*models.Payment, error) {
				return nil, repository.ErrActivePaymentExists
			}
		}, 0, nil},
		{"order service unavailable", func(e *env) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) {
				return nil, client.ErrOrderServiceUnavailable
			}
		}, KindUnavailable, nil},
		{"order lookup failure", func(e *env) {
			e.orders.get = func(context.Context, uuid.UUID) (*client.OrderSummary, error) { return nil, errBoom }
		}, 0, errBoom},
		{"storage failure", func(e *env) {
			e.payments.create = func(context.Context, *models.Payment) (*models.Payment, error) { return nil, errBoom }
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			tt.setup(e)
			checkErr(t, e.svc.HandleOrderCreated(ctx, event(e)), tt.kind, tt.err)
		})
	}
}

func TestHandleOrderCancelled(t *testing.T) {
	ctx := context.Background()
	orderID := uuid.New()
	event := OrderCancelledEvent{OrderID: orderID.String()}

	completed := func(method string) *models.Payment {
		return &models.Payment{ID: uuid.New(), OrderID: orderID, Status: models.StatusCompleted, PaymentMethod: method, Amount: 50, TransactionID: "txn_9"}
	}
	withPayment := func(e *env, p *models.Payment) {
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) { return p, nil }
	}

	t.Run("malformed event", func(t *testing.T) {
		wantKind(t, newEnv().svc.HandleOrderCancelled(ctx, OrderCancelledEvent{OrderID: "x"}), KindInvalid)
	})

	t.Run("cancel failure", func(t *testing.T) {
		e := newEnv()
		e.payments.cancelPending = func(context.Context, uuid.UUID) (bool, error) { return false, errBoom }
		if err := e.svc.HandleOrderCancelled(ctx, event); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a pending payment is simply cancelled", func(t *testing.T) {
		e := newEnv()
		e.payments.cancelPending = func(context.Context, uuid.UUID) (bool, error) { return true, nil }
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) {
			t.Fatal("no lookup expected after a cancellation")
			return nil, nil
		}
		if err := e.svc.HandleOrderCancelled(ctx, event); err != nil || len(e.gw.refunds) != 0 {
			t.Fatalf("got %v, refunds %d", err, len(e.gw.refunds))
		}
	})

	t.Run("no payment at all", func(t *testing.T) {
		if err := newEnv().svc.HandleOrderCancelled(ctx, event); err != nil {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("payment lookup failure", func(t *testing.T) {
		e := newEnv()
		e.payments.getByOrder = func(context.Context, uuid.UUID) (*models.Payment, error) { return nil, errBoom }
		if err := e.svc.HandleOrderCancelled(ctx, event); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a payment that was never completed needs nothing", func(t *testing.T) {
		e := newEnv()
		withPayment(e, &models.Payment{Status: models.StatusFailed})
		if err := e.svc.HandleOrderCancelled(ctx, event); err != nil || e.payments.refundedMarks != 0 {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a paid card order is refunded", func(t *testing.T) {
		e := newEnv()
		withPayment(e, completed(models.MethodCard))
		if err := e.svc.HandleOrderCancelled(ctx, event); err != nil {
			t.Fatalf("got %v", err)
		}
		if len(e.gw.refunds) != 1 || e.gw.refunds[0].transactionID != "txn_9" || e.gw.refunds[0].amount != 50 || e.payments.refundedMarks != 1 {
			t.Fatalf("refunds %+v, marks %d", e.gw.refunds, e.payments.refundedMarks)
		}
	})

	t.Run("a refund failure keeps the payment completed", func(t *testing.T) {
		e := newEnv()
		withPayment(e, completed(models.MethodCard))
		e.gw.refund = func(context.Context, string, float64) (string, error) { return "", errBoom }
		if err := e.svc.HandleOrderCancelled(ctx, event); !errors.Is(err, errBoom) || e.payments.refundedMarks != 0 {
			t.Fatalf("got %v, marks %d", err, e.payments.refundedMarks)
		}
	})

	t.Run("cash is marked refunded without the gateway", func(t *testing.T) {
		e := newEnv()
		withPayment(e, completed(models.MethodCash))
		if err := e.svc.HandleOrderCancelled(ctx, event); err != nil || len(e.gw.refunds) != 0 || e.payments.refundedMarks != 1 {
			t.Fatalf("got %v, refunds %d, marks %d", err, len(e.gw.refunds), e.payments.refundedMarks)
		}
	})

	t.Run("a concurrent refund is not an error", func(t *testing.T) {
		e := newEnv()
		withPayment(e, completed(models.MethodCash))
		e.payments.markRefunded = func(context.Context, uuid.UUID) (*models.Payment, error) { return nil, repository.ErrStatusConflict }
		if err := e.svc.HandleOrderCancelled(ctx, event); err != nil {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("mark refunded failure", func(t *testing.T) {
		e := newEnv()
		withPayment(e, completed(models.MethodCash))
		e.payments.markRefunded = func(context.Context, uuid.UUID) (*models.Payment, error) { return nil, errBoom }
		if err := e.svc.HandleOrderCancelled(ctx, event); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestMaintain(t *testing.T) {
	ctx := context.Background()
	unpublished := func() []*models.Payment {
		return []*models.Payment{{ID: uuid.New(), OrderID: uuid.New()}, {ID: uuid.New(), OrderID: uuid.New()}}
	}

	t.Run("expires payments and redelivers events", func(t *testing.T) {
		e := newEnv()
		e.payments.expire = func(context.Context) (int64, error) { return 3, nil }
		e.payments.listUnnotified = func(_ context.Context, minAge time.Duration, limit int) ([]*models.Payment, error) {
			if minAge != republishAfter || limit != republishBatch {
				t.Fatalf("minAge=%v limit=%d", minAge, limit)
			}
			return unpublished(), nil
		}
		e.svc.Maintain(ctx)
		if len(e.events.published) != 2 || len(e.payments.notified) != 2 {
			t.Fatalf("published=%d notified=%d", len(e.events.published), len(e.payments.notified))
		}
	})

	t.Run("an expiry failure does not stop the redelivery", func(t *testing.T) {
		e := newEnv()
		e.payments.expire = func(context.Context) (int64, error) { return 0, errBoom }
		e.payments.listUnnotified = func(context.Context, time.Duration, int) ([]*models.Payment, error) { return unpublished(), nil }
		e.svc.Maintain(ctx)
		if len(e.events.published) != 2 {
			t.Fatalf("published=%d", len(e.events.published))
		}
	})

	t.Run("a listing failure stops quietly", func(t *testing.T) {
		e := newEnv()
		e.payments.listUnnotified = func(context.Context, time.Duration, int) ([]*models.Payment, error) { return nil, errBoom }
		e.svc.Maintain(ctx)
		if len(e.events.published) != 0 {
			t.Fatal("nothing should be published")
		}
	})
}
