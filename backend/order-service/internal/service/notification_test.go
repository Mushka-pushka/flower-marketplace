package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

// savedNotification remembers who a notification was saved for.
type savedNotification struct {
	userID uuid.UUID // set for a customer
	shopID uuid.UUID // set for a seller
	kind   string
}

type fakeNotificationStore struct {
	err   error
	saved []savedNotification
}

func (f *fakeNotificationStore) Create(_ context.Context, n *models.Notification) error {
	f.saved = append(f.saved, savedNotification{userID: n.UserID, kind: n.Type})
	return f.err
}

func (f *fakeNotificationStore) CreateForShop(_ context.Context, shopID uuid.UUID, n *models.Notification) error {
	f.saved = append(f.saved, savedNotification{shopID: shopID, kind: n.Type})
	return f.err
}

func (f *fakeNotificationStore) List(context.Context, uuid.UUID) ([]models.Notification, error) {
	return []models.Notification{{Title: "Новый заказ"}}, f.err
}

func (f *fakeNotificationStore) CountUnread(context.Context, uuid.UUID) (int, error) {
	return 3, f.err
}

func (f *fakeNotificationStore) MarkRead(context.Context, uuid.UUID, uuid.UUID) error { return f.err }

func (f *fakeNotificationStore) MarkAllRead(context.Context, uuid.UUID) error { return f.err }

func TestOrderNotifications(t *testing.T) {
	ctx := context.Background()
	seller := func(e *env, kind string) []savedNotification {
		return []savedNotification{{shopID: e.shopID, kind: kind}}
	}
	customer := func(e *env, kind string) []savedNotification {
		return []savedNotification{{userID: e.customerID, kind: kind}}
	}

	tests := []struct {
		name string
		act  func(e *env) error
		want func(e *env) []savedNotification
	}{
		{"new order goes to the seller", func(e *env) error {
			_, err := e.svc.CreateOrder(ctx, e.customerID, e.createReq())
			return err
		}, func(e *env) []savedNotification { return seller(e, models.NotificationOrderCreated) }},
		{"payment goes to the seller", func(e *env) error {
			return e.svc.MarkPaid(ctx, e.order.ID)
		}, func(e *env) []savedNotification { return seller(e, models.NotificationOrderPaid) }},
		{"cancellation by the customer goes to the seller", func(e *env) error {
			return e.svc.CancelOrder(ctx, e.customerActor(), e.order.ID)
		}, func(e *env) []savedNotification { return seller(e, models.NotificationOrderCancelled) }},
		{"cancellation by the seller goes to the customer", func(e *env) error {
			return e.svc.CancelOrder(ctx, e.sellerActor(), e.order.ID)
		}, func(e *env) []savedNotification { return customer(e, models.NotificationOrderCancelled) }},
		{"cancellation by the admin notifies nobody", func(e *env) error {
			return e.svc.CancelOrder(ctx, e.adminActor(), e.order.ID)
		}, func(*env) []savedNotification { return nil }},
		{"new status goes to the customer", func(e *env) error {
			e.order.CurrentStatus = models.StatusPaid
			return e.svc.UpdateStatusBySeller(ctx, e.sellerID, e.order.ID,
				models.UpdateOrderStatusRequest{Status: models.StatusConfirmed})
		}, func(e *env) []savedNotification { return customer(e, models.NotificationOrderStatusChanged) }},
		{"automatic cancellation goes to the seller", func(e *env) error {
			e.store.cancelUnpaid = func(context.Context, time.Time, int) ([]repository.ExpiredOrder, error) {
				return []repository.ExpiredOrder{{ID: e.order.ID, CustomerID: e.customerID, ShopID: e.shopID}}, nil
			}
			_, err := e.svc.CancelUnpaidOrders(ctx, time.Minute)
			return err
		}, func(e *env) []savedNotification { return seller(e, models.NotificationOrderCancelled) }},
	}

	for _, tt := range tests {
		// A failing notification store must not break the order operation.
		for _, storeErr := range []error{nil, errBoom} {
			e := newEnv()
			store := &fakeNotificationStore{err: storeErr}
			e.svc.WithNotifications(store)

			if err := tt.act(e); err != nil {
				t.Fatalf("%s: %v", tt.name, err)
			}
			want := tt.want(e)
			if len(store.saved) != len(want) {
				t.Fatalf("%s: saved %+v, want %+v", tt.name, store.saved, want)
			}
			for i := range want {
				if store.saved[i] != want[i] {
					t.Fatalf("%s: saved %+v, want %+v", tt.name, store.saved[i], want[i])
				}
			}
		}
	}
}

func TestInboxService(t *testing.T) {
	ctx := context.Background()
	userID, id := uuid.New(), uuid.New()

	t.Run("success", func(t *testing.T) {
		svc := NewInboxService(&fakeNotificationStore{})

		list, err := svc.List(ctx, userID)
		if err != nil || len(list) != 1 {
			t.Fatalf("List: %v %v", list, err)
		}
		count, err := svc.UnreadCount(ctx, userID)
		if err != nil || count.Count != 3 {
			t.Fatalf("UnreadCount: %v %v", count, err)
		}
		checkErr(t, svc.MarkRead(ctx, userID, id), 0, nil)
		checkErr(t, svc.MarkAllRead(ctx, userID), 0, nil)
	})

	t.Run("storage failure", func(t *testing.T) {
		svc := NewInboxService(&fakeNotificationStore{err: errBoom})

		if _, err := svc.List(ctx, userID); !errors.Is(err, errBoom) {
			t.Fatalf("List: %v", err)
		}
		if _, err := svc.UnreadCount(ctx, userID); !errors.Is(err, errBoom) {
			t.Fatalf("UnreadCount: %v", err)
		}
		checkErr(t, svc.MarkRead(ctx, userID, id), 0, errBoom)
		checkErr(t, svc.MarkAllRead(ctx, userID), 0, errBoom)
	})

	t.Run("foreign or missing notification", func(t *testing.T) {
		svc := NewInboxService(&fakeNotificationStore{err: repository.ErrNotificationNotFound})
		checkErr(t, svc.MarkRead(ctx, userID, id), KindNotFound, nil)
	})
}
