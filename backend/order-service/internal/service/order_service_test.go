package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/client"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

var errBoom = errors.New("boom")

type transitionCall struct {
	id          uuid.UUID
	allowedFrom []string
	to          string
	changedBy   string
	comment     string
	events      []repository.OutboxMessage
}

type createCall struct {
	order   *models.Order
	items   []models.OrderItem
	history *models.StatusHistory
	events  []repository.OutboxMessage
}

type fakeOrderStore struct {
	validate        func(ctx context.Context, customerID, addressID uuid.UUID, paymentTypeID int) error
	createOrder     func(ctx context.Context) error
	getOrder        func(ctx context.Context, id uuid.UUID) (*models.Order, error)
	items           func(ctx context.Context, orderID uuid.UUID) ([]models.OrderItem, error)
	itemsNamed      func(ctx context.Context, orderID uuid.UUID) ([]models.OrderItemWithName, error)
	history         func(ctx context.Context, orderID uuid.UUID) ([]models.StatusHistory, error)
	transition      func(ctx context.Context) error
	byCustomer      func(ctx context.Context, customerID uuid.UUID) ([]models.Order, error)
	byShop          func(ctx context.Context, shopID uuid.UUID) ([]models.OrderWithCustomer, error)
	itemsByCustomer func(ctx context.Context, customerID uuid.UUID) ([]models.OrderItemWithStatus, error)
	canReview       func(ctx context.Context, userID, productID uuid.UUID) (bool, error)
	customer        func(ctx context.Context, customerID uuid.UUID) (*repository.Customer, error)
	address         func(ctx context.Context, addressID uuid.UUID) (*models.DeliveryAddressInfo, error)
	shopID          func(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error)
	cancelUnpaid    func(ctx context.Context, before time.Time, limit int) ([]repository.ExpiredOrder, error)

	created     []createCall
	transitions []transitionCall
	unpaidLimit int
}

func (f *fakeOrderStore) ValidateCheckout(ctx context.Context, customerID, addressID uuid.UUID, paymentTypeID int) error {
	if f.validate != nil {
		return f.validate(ctx, customerID, addressID, paymentTypeID)
	}
	return nil
}

func (f *fakeOrderStore) CreateOrder(ctx context.Context, order *models.Order, items []models.OrderItem, history *models.StatusHistory, events ...repository.OutboxMessage) error {
	f.created = append(f.created, createCall{order, items, history, events})
	if f.createOrder != nil {
		return f.createOrder(ctx)
	}
	return nil
}

func (f *fakeOrderStore) GetOrderByID(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	return f.getOrder(ctx, id)
}

func (f *fakeOrderStore) GetOrderItems(ctx context.Context, orderID uuid.UUID) ([]models.OrderItem, error) {
	return f.items(ctx, orderID)
}

func (f *fakeOrderStore) GetOrderItemsWithNames(ctx context.Context, orderID uuid.UUID) ([]models.OrderItemWithName, error) {
	if f.itemsNamed != nil {
		return f.itemsNamed(ctx, orderID)
	}
	return []models.OrderItemWithName{{}}, nil
}

func (f *fakeOrderStore) GetStatusHistory(ctx context.Context, orderID uuid.UUID) ([]models.StatusHistory, error) {
	if f.history != nil {
		return f.history(ctx, orderID)
	}
	return []models.StatusHistory{{}}, nil
}

func (f *fakeOrderStore) TransitionStatus(ctx context.Context, orderID uuid.UUID, allowedFrom []string, to, changedBy, comment string, events ...repository.OutboxMessage) error {
	f.transitions = append(f.transitions, transitionCall{orderID, allowedFrom, to, changedBy, comment, events})
	if f.transition != nil {
		return f.transition(ctx)
	}
	return nil
}

func (f *fakeOrderStore) GetOrdersByCustomer(ctx context.Context, customerID uuid.UUID) ([]models.Order, error) {
	return f.byCustomer(ctx, customerID)
}

func (f *fakeOrderStore) GetOrdersByShopID(ctx context.Context, shopID uuid.UUID) ([]models.OrderWithCustomer, error) {
	return f.byShop(ctx, shopID)
}

func (f *fakeOrderStore) GetOrderItemsByCustomer(ctx context.Context, customerID uuid.UUID) ([]models.OrderItemWithStatus, error) {
	return f.itemsByCustomer(ctx, customerID)
}

func (f *fakeOrderStore) CanReview(ctx context.Context, userID, productID uuid.UUID) (bool, error) {
	return f.canReview(ctx, userID, productID)
}

func (f *fakeOrderStore) GetCustomer(ctx context.Context, customerID uuid.UUID) (*repository.Customer, error) {
	return f.customer(ctx, customerID)
}

func (f *fakeOrderStore) GetDeliveryAddress(ctx context.Context, addressID uuid.UUID) (*models.DeliveryAddressInfo, error) {
	return f.address(ctx, addressID)
}

func (f *fakeOrderStore) GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error) {
	return f.shopID(ctx, sellerID)
}

func (f *fakeOrderStore) CancelUnpaidOrders(ctx context.Context, before time.Time, limit int) ([]repository.ExpiredOrder, error) {
	f.unpaidLimit = limit
	return f.cancelUnpaid(ctx, before, limit)
}

type fakeCatalog struct {
	reserve  func(ctx context.Context, items []client.StockItem) ([]client.ReservedItem, error)
	restore  func(ctx context.Context, items []client.StockItem) error
	restored [][]client.StockItem
}

func (f *fakeCatalog) ReserveStock(ctx context.Context, items []client.StockItem) ([]client.ReservedItem, error) {
	return f.reserve(ctx, items)
}

func (f *fakeCatalog) RestoreStock(ctx context.Context, items []client.StockItem) error {
	f.restored = append(f.restored, items)
	if f.restore != nil {
		return f.restore(ctx, items)
	}
	return nil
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
	svc        *OrderService
	store      *fakeOrderStore
	catalog    *fakeCatalog
	events     *fakeEvents
	customerID uuid.UUID
	sellerID   uuid.UUID
	shopID     uuid.UUID
	order      *models.Order
	orderItems []models.OrderItem
}

func newEnv() *env {
	e := &env{customerID: uuid.New(), sellerID: uuid.New(), shopID: uuid.New()}
	e.order = &models.Order{
		ID: uuid.New(), CustomerID: e.customerID, ShopID: e.shopID, DeliveryAddressID: uuid.New(),
		CurrentStatus: models.StatusPending,
	}
	e.orderItems = []models.OrderItem{{ProductID: uuid.New(), Quantity: 2}, {ProductID: uuid.New(), Quantity: 1}}

	e.store = &fakeOrderStore{
		getOrder: func(context.Context, uuid.UUID) (*models.Order, error) { return e.order, nil },
		items:    func(context.Context, uuid.UUID) ([]models.OrderItem, error) { return e.orderItems, nil },
		customer: func(context.Context, uuid.UUID) (*repository.Customer, error) {
			return &repository.Customer{FirstName: "Анна", LastName: "Иванова", Email: "anna@example.com", Phone: "+375291234567"}, nil
		},
		address: func(context.Context, uuid.UUID) (*models.DeliveryAddressInfo, error) {
			return &models.DeliveryAddressInfo{}, nil
		},
		shopID: func(context.Context, uuid.UUID) (uuid.UUID, error) { return e.shopID, nil },
	}
	e.catalog = &fakeCatalog{reserve: func(_ context.Context, items []client.StockItem) ([]client.ReservedItem, error) {
		out := make([]client.ReservedItem, len(items))
		for i, it := range items {
			out[i] = client.ReservedItem{ProductID: it.ProductID, ShopID: e.shopID, Price: 12.5, Quantity: it.Quantity}
		}
		return out, nil
	}}
	e.events = &fakeEvents{}
	e.svc = NewOrderService(e.store, e.catalog, e.events, 0.1)
	return e
}

func (e *env) customerActor() Actor { return Actor{ID: e.customerID, Role: roleCustomer} }
func (e *env) sellerActor() Actor   { return Actor{ID: e.sellerID, Role: roleSeller} }
func (e *env) adminActor() Actor    { return Actor{ID: uuid.New(), Role: roleAdmin} }

func (e *env) emails() []models.EmailNotification {
	var out []models.EmailNotification
	for _, p := range e.events.published {
		if n, ok := p.event.(models.EmailNotification); ok && p.queue == messaging.QueueEmail {
			out = append(out, n)
		}
	}
	return out
}

func (e *env) createReq() *models.CreateOrderRequest {
	return &models.CreateOrderRequest{
		Items:             []models.OrderItemRequest{{ProductID: uuid.New(), Quantity: 2}},
		DeliveryAddressID: uuid.New(),
		PaymentTypeID:     1,
		Comment:           "  позвоните  ",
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

func TestCents(t *testing.T) {
	if got := toCents(19.99); got != 1999 {
		t.Fatalf("toCents = %d", got)
	}
	if got := fromCents(1999); got != 19.99 {
		t.Fatalf("fromCents = %v", got)
	}
}

func TestCreateOrder_Success(t *testing.T) {
	e := newEnv()
	req := e.createReq()

	order, err := e.svc.CreateOrder(context.Background(), e.customerID, req)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if order.TotalAmount != 25 || order.Commission != 2.5 || order.ShopID != e.shopID || order.CurrentStatus != models.StatusPending || order.Comment != "позвоните" {
		t.Fatalf("unexpected order: %+v", order)
	}
	if len(e.store.created) != 1 {
		t.Fatalf("stored orders = %d", len(e.store.created))
	}
	call := e.store.created[0]
	if len(call.items) != 1 || call.items[0].Price != 12.5 || call.items[0].Total != 25 {
		t.Fatalf("items: %+v", call.items)
	}
	if call.history.Status != models.StatusPending || call.history.ChangedBy != "system" {
		t.Fatalf("history: %+v", call.history)
	}
	if len(call.events) != 1 || call.events[0].Queue != messaging.QueueOrderCreated {
		t.Fatalf("events: %+v", call.events)
	}
	emails := e.emails()
	if len(emails) != 1 || emails[0].To != "anna@example.com" || emails[0].Type != "order_created" {
		t.Fatalf("emails: %+v", emails)
	}
	if len(e.catalog.restored) != 0 {
		t.Fatal("stock must stay reserved")
	}
}

func TestCreateOrder_MergesDuplicateProducts(t *testing.T) {
	e := newEnv()
	product := uuid.New()
	req := e.createReq()
	req.Items = []models.OrderItemRequest{{ProductID: product, Quantity: 2}, {ProductID: product, Quantity: 3}}

	var reserved []client.StockItem
	inner := e.catalog.reserve
	e.catalog.reserve = func(ctx context.Context, items []client.StockItem) ([]client.ReservedItem, error) {
		reserved = items
		return inner(ctx, items)
	}
	order, err := e.svc.CreateOrder(context.Background(), e.customerID, req)
	if err != nil {
		t.Fatalf("CreateOrder: %v", err)
	}
	if len(reserved) != 1 || reserved[0].ProductID != product || order.TotalAmount != 62.5 {
		t.Fatalf("reserved %+v, total %v", reserved, order.TotalAmount)
	}
}

func TestCreateOrder_InvalidRequests(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(r *models.CreateOrderRequest)
	}{
		{"no items", func(r *models.CreateOrderRequest) { r.Items = nil }},
		{"item without product", func(r *models.CreateOrderRequest) { r.Items[0].ProductID = uuid.Nil }},
		{"zero quantity", func(r *models.CreateOrderRequest) { r.Items[0].Quantity = 0 }},
		{"quantity too large", func(r *models.CreateOrderRequest) { r.Items[0].Quantity = 100 }},
		{"merged quantity too large", func(r *models.CreateOrderRequest) {
			p := r.Items[0].ProductID
			r.Items = []models.OrderItemRequest{{ProductID: p, Quantity: 60}, {ProductID: p, Quantity: 60}}
		}},
		{"too many products", func(r *models.CreateOrderRequest) {
			r.Items = nil
			for i := 0; i < maxOrderItems+1; i++ {
				r.Items = append(r.Items, models.OrderItemRequest{ProductID: uuid.New(), Quantity: 1})
			}
		}},
		{"comment too long", func(r *models.CreateOrderRequest) { r.Comment = strings.Repeat("я", maxCommentRunes+1) }},
		{"no address", func(r *models.CreateOrderRequest) { r.DeliveryAddressID = uuid.Nil }},
		{"no payment type", func(r *models.CreateOrderRequest) { r.PaymentTypeID = 0 }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			req := e.createReq()
			tt.mutate(req)
			_, err := e.svc.CreateOrder(context.Background(), e.customerID, req)
			wantKind(t, err, KindInvalid)
			if len(e.store.created) != 0 {
				t.Fatal("nothing must be stored")
			}
		})
	}
}

func TestCreateOrder_CheckoutAndCatalogErrors(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env)
		kind  Kind
		err   error
	}{
		{"address not found", func(e *env) {
			e.store.validate = func(context.Context, uuid.UUID, uuid.UUID, int) error { return repository.ErrAddressNotFound }
		}, KindInvalid, nil},
		{"payment type unavailable", func(e *env) {
			e.store.validate = func(context.Context, uuid.UUID, uuid.UUID, int) error { return repository.ErrPaymentTypeNotFound }
		}, KindInvalid, nil},
		{"checkout failure", func(e *env) {
			e.store.validate = func(context.Context, uuid.UUID, uuid.UUID, int) error { return errBoom }
		}, 0, errBoom},
		{"out of stock", func(e *env) {
			e.catalog.reserve = func(context.Context, []client.StockItem) ([]client.ReservedItem, error) {
				return nil, client.ErrOutOfStock
			}
		}, KindConflict, nil},
		{"product unavailable", func(e *env) {
			e.catalog.reserve = func(context.Context, []client.StockItem) ([]client.ReservedItem, error) {
				return nil, client.ErrProductUnavailable
			}
		}, KindConflict, nil},
		{"catalog unavailable", func(e *env) {
			e.catalog.reserve = func(context.Context, []client.StockItem) ([]client.ReservedItem, error) {
				return nil, client.ErrCatalogUnavailable
			}
		}, KindUnavailable, nil},
		{"catalog failure", func(e *env) {
			e.catalog.reserve = func(context.Context, []client.StockItem) ([]client.ReservedItem, error) { return nil, errBoom }
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			tt.setup(e)
			_, err := e.svc.CreateOrder(context.Background(), e.customerID, e.createReq())
			checkErr(t, err, tt.kind, tt.err)
			if len(e.store.created) != 0 {
				t.Fatal("nothing must be stored")
			}
		})
	}
}

func TestCreateOrder_ReservedStockIsReturnedOnFailure(t *testing.T) {
	otherShop := uuid.New()
	tests := []struct {
		name  string
		setup func(e *env)
		kind  Kind
		err   error
	}{
		{"catalog reserved the wrong number of lines", func(e *env) {
			e.catalog.reserve = func(context.Context, []client.StockItem) ([]client.ReservedItem, error) { return nil, nil }
		}, 0, nil},
		{"products from different shops", func(e *env) {
			e.catalog.reserve = func(_ context.Context, items []client.StockItem) ([]client.ReservedItem, error) {
				return []client.ReservedItem{
					{ProductID: items[0].ProductID, ShopID: e.shopID, Price: 10, Quantity: items[0].Quantity},
					{ProductID: items[1].ProductID, ShopID: otherShop, Price: 10, Quantity: items[1].Quantity},
				}, nil
			}
		}, KindInvalid, nil},
		{"invalid price", func(e *env) {
			e.catalog.reserve = func(_ context.Context, items []client.StockItem) ([]client.ReservedItem, error) {
				return []client.ReservedItem{{ProductID: items[0].ProductID, ShopID: e.shopID, Price: 0, Quantity: items[0].Quantity}}, nil
			}
		}, 0, nil},
		{"order cannot be saved", func(e *env) {
			e.store.createOrder = func(context.Context) error { return errBoom }
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			req := e.createReq()
			if tt.name == "products from different shops" {
				req.Items = append(req.Items, models.OrderItemRequest{ProductID: uuid.New(), Quantity: 1})
			}
			tt.setup(e)
			_, err := e.svc.CreateOrder(context.Background(), e.customerID, req)
			if err == nil {
				t.Fatal("expected an error")
			}
			if tt.kind != 0 || tt.err != nil {
				checkErr(t, err, tt.kind, tt.err)
			}
			if len(e.catalog.restored) != 1 {
				t.Fatalf("stock restorations = %d, want 1", len(e.catalog.restored))
			}
		})
	}

	t.Run("a failed restoration is only logged", func(t *testing.T) {
		e := newEnv()
		e.store.createOrder = func(context.Context) error { return errBoom }
		e.catalog.restore = func(context.Context, []client.StockItem) error { return errBoom }
		if _, err := e.svc.CreateOrder(context.Background(), e.customerID, e.createReq()); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestNotifyCustomer(t *testing.T) {
	t.Run("an anonymous customer gets a generic greeting", func(t *testing.T) {
		e := newEnv()
		e.store.customer = func(context.Context, uuid.UUID) (*repository.Customer, error) {
			return &repository.Customer{Email: "x@example.com"}, nil
		}
		if _, err := e.svc.CreateOrder(context.Background(), e.customerID, e.createReq()); err != nil {
			t.Fatal(err)
		}
		emails := e.emails()
		if len(emails) != 1 || !strings.Contains(emails[0].Body, "покупатель") {
			t.Fatalf("emails: %+v", emails)
		}
	})

	t.Run("a missing customer skips the email", func(t *testing.T) {
		e := newEnv()
		e.store.customer = func(context.Context, uuid.UUID) (*repository.Customer, error) { return nil, errBoom }
		if _, err := e.svc.CreateOrder(context.Background(), e.customerID, e.createReq()); err != nil {
			t.Fatal(err)
		}
		if len(e.events.published) != 0 {
			t.Fatal("no email expected")
		}
	})

	t.Run("a publish failure does not fail the order", func(t *testing.T) {
		e := newEnv()
		e.events.publish = func(context.Context, string, any) error { return errBoom }
		if _, err := e.svc.CreateOrder(context.Background(), e.customerID, e.createReq()); err != nil {
			t.Fatal(err)
		}
	})
}

func TestGetOrder_Access(t *testing.T) {
	ctx := context.Background()

	t.Run("order not found", func(t *testing.T) {
		e := newEnv()
		e.store.getOrder = func(context.Context, uuid.UUID) (*models.Order, error) { return nil, repository.ErrOrderNotFound }
		_, err := e.svc.GetOrder(ctx, e.customerActor(), e.order.ID)
		wantKind(t, err, KindNotFound)
	})

	t.Run("storage failure", func(t *testing.T) {
		e := newEnv()
		e.store.getOrder = func(context.Context, uuid.UUID) (*models.Order, error) { return nil, errBoom }
		if _, err := e.svc.GetOrder(ctx, e.customerActor(), e.order.ID); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("a stranger gets not found", func(t *testing.T) {
		e := newEnv()
		_, err := e.svc.GetOrder(ctx, Actor{ID: uuid.New(), Role: roleCustomer}, e.order.ID)
		wantKind(t, err, KindNotFound)
	})

	t.Run("a seller of another shop gets not found", func(t *testing.T) {
		e := newEnv()
		e.store.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.New(), nil }
		_, err := e.svc.GetOrder(ctx, e.sellerActor(), e.order.ID)
		wantKind(t, err, KindNotFound)
	})

	t.Run("a seller without a shop gets not found", func(t *testing.T) {
		e := newEnv()
		e.store.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
		_, err := e.svc.GetOrder(ctx, e.sellerActor(), e.order.ID)
		wantKind(t, err, KindNotFound)
	})

	t.Run("a shop lookup failure is returned", func(t *testing.T) {
		e := newEnv()
		e.store.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, errBoom }
		if _, err := e.svc.GetOrder(ctx, e.sellerActor(), e.order.ID); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("items and history failures are returned", func(t *testing.T) {
		e := newEnv()
		e.store.itemsNamed = func(context.Context, uuid.UUID) ([]models.OrderItemWithName, error) { return nil, errBoom }
		if _, err := e.svc.GetOrder(ctx, e.customerActor(), e.order.ID); !errors.Is(err, errBoom) {
			t.Fatalf("items: %v", err)
		}
		e = newEnv()
		e.store.history = func(context.Context, uuid.UUID) ([]models.StatusHistory, error) { return nil, errBoom }
		if _, err := e.svc.GetOrder(ctx, e.customerActor(), e.order.ID); !errors.Is(err, errBoom) {
			t.Fatalf("history: %v", err)
		}
	})
}

func TestGetOrder_Contacts(t *testing.T) {
	ctx := context.Background()
	tests := []struct {
		name        string
		actor       func(e *env) Actor
		status      string
		wantContact bool
	}{
		{"customer sees contacts of a pending order", (*env).customerActor, models.StatusPending, true},
		{"admin sees contacts of a pending order", (*env).adminActor, models.StatusPending, true},
		{"seller does not see contacts of a pending order", (*env).sellerActor, models.StatusPending, false},
		{"seller does not see contacts of a cancelled order", (*env).sellerActor, models.StatusCancelled, false},
		{"seller sees contacts of a paid order", (*env).sellerActor, models.StatusPaid, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			e.order.CurrentStatus = tt.status
			resp, err := e.svc.GetOrder(ctx, tt.actor(e), e.order.ID)
			if err != nil {
				t.Fatalf("GetOrder: %v", err)
			}
			if resp.CustomerEmail != "anna@example.com" || resp.CustomerFirstName != "Анна" {
				t.Fatalf("customer: %+v", resp)
			}
			if (resp.CustomerPhone != "") != tt.wantContact || (resp.DeliveryAddress != nil) != tt.wantContact {
				t.Fatalf("phone %q, address %v, want contacts = %v", resp.CustomerPhone, resp.DeliveryAddress, tt.wantContact)
			}
		})
	}

	t.Run("a missing customer and address are tolerated", func(t *testing.T) {
		e := newEnv()
		e.store.customer = func(context.Context, uuid.UUID) (*repository.Customer, error) { return nil, errBoom }
		e.store.address = func(context.Context, uuid.UUID) (*models.DeliveryAddressInfo, error) { return nil, errBoom }
		resp, err := e.svc.GetOrder(ctx, e.customerActor(), e.order.ID)
		if err != nil || resp.CustomerPhone != "" || resp.DeliveryAddress != nil {
			t.Fatalf("got %+v %v", resp, err)
		}
	})

	t.Run("an address failure is tolerated", func(t *testing.T) {
		e := newEnv()
		e.store.address = func(context.Context, uuid.UUID) (*models.DeliveryAddressInfo, error) { return nil, errBoom }
		resp, err := e.svc.GetOrder(ctx, e.customerActor(), e.order.ID)
		if err != nil || resp.DeliveryAddress != nil || resp.CustomerPhone == "" {
			t.Fatalf("got %+v %v", resp, err)
		}
	})
}

func TestCancelOrder_Roles(t *testing.T) {
	tests := []struct {
		name  string
		actor func(e *env) Actor
		role  string
		text  string
	}{
		{"customer", (*env).customerActor, roleCustomer, "Заказ отменён покупателем"},
		{"seller", (*env).sellerActor, roleSeller, "Заказ отменён продавцом"},
		{"admin", (*env).adminActor, roleAdmin, "Заказ отменён администратором"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			if err := e.svc.CancelOrder(context.Background(), tt.actor(e), e.order.ID); err != nil {
				t.Fatalf("CancelOrder: %v", err)
			}
			if len(e.store.transitions) != 1 {
				t.Fatalf("transitions = %d", len(e.store.transitions))
			}
			tr := e.store.transitions[0]
			if tr.to != models.StatusCancelled || tr.changedBy != tt.role || tr.comment != tt.text || len(tr.events) != 1 || tr.events[0].Queue != messaging.QueueOrderCancelled {
				t.Fatalf("transition: %+v", tr)
			}
			if len(tr.allowedFrom) != len(models.CancellableStatuses(tt.role)) {
				t.Fatalf("allowed from: %v", tr.allowedFrom)
			}
			if len(e.catalog.restored) != 1 || len(e.catalog.restored[0]) != len(e.orderItems) {
				t.Fatalf("stock restorations: %+v", e.catalog.restored)
			}
			if len(e.emails()) != 1 {
				t.Fatalf("emails: %d", len(e.emails()))
			}
		})
	}
}

func TestCancelOrder_Failures(t *testing.T) {
	tests := []struct {
		name  string
		setup func(e *env)
		kind  Kind
		err   error
	}{
		{"order not found", func(e *env) {
			e.store.getOrder = func(context.Context, uuid.UUID) (*models.Order, error) { return nil, repository.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"a stranger", func(e *env) { e.order.CustomerID = uuid.New() }, KindNotFound, nil},
		{"vanished during the transition", func(e *env) {
			e.store.transition = func(context.Context) error { return repository.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"status does not allow cancelling", func(e *env) {
			e.store.transition = func(context.Context) error { return repository.ErrStatusConflict }
		}, KindConflict, nil},
		{"storage failure", func(e *env) {
			e.store.transition = func(context.Context) error { return errBoom }
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			tt.setup(e)
			err := e.svc.CancelOrder(context.Background(), e.customerActor(), e.order.ID)
			checkErr(t, err, tt.kind, tt.err)
			if len(e.catalog.restored) != 0 || len(e.events.published) != 0 {
				t.Fatal("a failed cancellation must not restore stock or notify")
			}
		})
	}

	t.Run("lost order items are logged, not returned", func(t *testing.T) {
		e := newEnv()
		e.store.items = func(context.Context, uuid.UUID) ([]models.OrderItem, error) { return nil, errBoom }
		if err := e.svc.CancelOrder(context.Background(), e.customerActor(), e.order.ID); err != nil {
			t.Fatalf("got %v", err)
		}
		if len(e.catalog.restored) != 0 {
			t.Fatal("no stock can be restored without items")
		}
	})
}

func nextAfter(t *testing.T, status string) string {
	t.Helper()
	next, ok := models.NextSellerStatus(status)
	if !ok {
		t.Fatalf("status %q has no next seller status", status)
	}
	return next
}

func TestUpdateStatusBySeller(t *testing.T) {
	ctx := context.Background()

	t.Run("moves the order to the next status", func(t *testing.T) {
		e := newEnv()
		e.order.CurrentStatus = models.StatusPaid
		next := nextAfter(t, models.StatusPaid)
		err := e.svc.UpdateStatusBySeller(ctx, e.sellerID, e.order.ID, models.UpdateOrderStatusRequest{Status: next, Comment: "  собираем  "})
		if err != nil {
			t.Fatalf("UpdateStatusBySeller: %v", err)
		}
		tr := e.store.transitions[0]
		if tr.to != next || tr.changedBy != roleSeller || tr.comment != "собираем" || len(tr.allowedFrom) != 1 || tr.allowedFrom[0] != models.StatusPaid {
			t.Fatalf("transition: %+v", tr)
		}
		if len(e.emails()) != 1 {
			t.Fatalf("emails: %d", len(e.emails()))
		}
	})

	tests := []struct {
		name  string
		setup func(e *env, req *models.UpdateOrderStatusRequest)
		kind  Kind
		err   error
	}{
		{"comment too long", func(_ *env, r *models.UpdateOrderStatusRequest) { r.Comment = strings.Repeat("я", maxCommentRunes+1) }, KindInvalid, nil},
		{"seller without a shop", func(e *env, _ *models.UpdateOrderStatusRequest) {
			e.store.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
		}, KindForbidden, nil},
		{"shop lookup failure", func(e *env, _ *models.UpdateOrderStatusRequest) {
			e.store.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, errBoom }
		}, 0, errBoom},
		{"order not found", func(e *env, _ *models.UpdateOrderStatusRequest) {
			e.store.getOrder = func(context.Context, uuid.UUID) (*models.Order, error) { return nil, repository.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"order of another shop", func(e *env, _ *models.UpdateOrderStatusRequest) { e.order.ShopID = uuid.New() }, KindNotFound, nil},
		{"order not paid yet", func(e *env, _ *models.UpdateOrderStatusRequest) { e.order.CurrentStatus = models.StatusPending }, KindInvalid, nil},
		{"order already delivered", func(e *env, _ *models.UpdateOrderStatusRequest) { e.order.CurrentStatus = models.StatusDelivered }, KindInvalid, nil},
		{"order cancelled", func(e *env, _ *models.UpdateOrderStatusRequest) { e.order.CurrentStatus = models.StatusCancelled }, KindInvalid, nil},
		{"status skipped", func(e *env, r *models.UpdateOrderStatusRequest) {
			e.order.CurrentStatus = models.StatusPaid
			r.Status = models.StatusDelivered
		}, KindInvalid, nil},
		{"vanished during the transition", func(e *env, r *models.UpdateOrderStatusRequest) {
			e.order.CurrentStatus = models.StatusPaid
			r.Status = nextAfter(t, models.StatusPaid)
			e.store.transition = func(context.Context) error { return repository.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"status changed concurrently", func(e *env, r *models.UpdateOrderStatusRequest) {
			e.order.CurrentStatus = models.StatusPaid
			r.Status = nextAfter(t, models.StatusPaid)
			e.store.transition = func(context.Context) error { return repository.ErrStatusConflict }
		}, KindConflict, nil},
		{"storage failure", func(e *env, r *models.UpdateOrderStatusRequest) {
			e.order.CurrentStatus = models.StatusPaid
			r.Status = nextAfter(t, models.StatusPaid)
			e.store.transition = func(context.Context) error { return errBoom }
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			req := models.UpdateOrderStatusRequest{Status: models.StatusConfirmed}
			tt.setup(e, &req)
			err := e.svc.UpdateStatusBySeller(ctx, e.sellerID, e.order.ID, req)
			checkErr(t, err, tt.kind, tt.err)
			if len(e.emails()) != 0 {
				t.Fatal("a rejected update must not notify the customer")
			}
		})
	}
}

func TestMarkPaid(t *testing.T) {
	ctx := context.Background()

	t.Run("success", func(t *testing.T) {
		e := newEnv()
		if err := e.svc.MarkPaid(ctx, e.order.ID); err != nil {
			t.Fatalf("MarkPaid: %v", err)
		}
		tr := e.store.transitions[0]
		if tr.to != models.StatusPaid || tr.changedBy != "system" || len(tr.allowedFrom) != 1 || tr.allowedFrom[0] != models.StatusPending {
			t.Fatalf("transition: %+v", tr)
		}
		if len(e.emails()) != 1 {
			t.Fatalf("emails: %d", len(e.emails()))
		}
	})

	tests := []struct {
		name  string
		setup func(e *env)
		kind  Kind
		err   error
	}{
		{"order not found", func(e *env) {
			e.store.getOrder = func(context.Context, uuid.UUID) (*models.Order, error) { return nil, repository.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"vanished during the transition", func(e *env) {
			e.store.transition = func(context.Context) error { return repository.ErrOrderNotFound }
		}, KindNotFound, nil},
		{"order is not pending", func(e *env) {
			e.store.transition = func(context.Context) error { return repository.ErrStatusConflict }
		}, KindConflict, nil},
		{"storage failure", func(e *env) {
			e.store.transition = func(context.Context) error { return errBoom }
		}, 0, errBoom},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv()
			tt.setup(e)
			checkErr(t, e.svc.MarkPaid(ctx, e.order.ID), tt.kind, tt.err)
		})
	}
}

func TestGetOrderSummary(t *testing.T) {
	e := newEnv()
	e.order.TotalAmount = 99.5
	got, err := e.svc.GetOrderSummary(context.Background(), e.order.ID)
	if err != nil || got.ID != e.order.ID || got.CustomerID != e.customerID || got.ShopID != e.shopID || got.TotalAmount != 99.5 || got.CurrentStatus != models.StatusPending {
		t.Fatalf("got %+v %v", got, err)
	}

	e.store.getOrder = func(context.Context, uuid.UUID) (*models.Order, error) { return nil, repository.ErrOrderNotFound }
	_, err = e.svc.GetOrderSummary(context.Background(), e.order.ID)
	wantKind(t, err, KindNotFound)
}

func TestListings(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.store.byCustomer = func(context.Context, uuid.UUID) ([]models.Order, error) { return []models.Order{{}, {}}, nil }
	e.store.itemsByCustomer = func(context.Context, uuid.UUID) ([]models.OrderItemWithStatus, error) {
		return []models.OrderItemWithStatus{{}}, nil
	}
	e.store.canReview = func(context.Context, uuid.UUID, uuid.UUID) (bool, error) { return true, nil }

	if orders, err := e.svc.GetMyOrders(ctx, e.customerID); err != nil || len(orders) != 2 {
		t.Fatalf("GetMyOrders: %v %v", orders, err)
	}
	if items, err := e.svc.GetMyOrderItems(ctx, e.customerID); err != nil || len(items) != 1 {
		t.Fatalf("GetMyOrderItems: %v %v", items, err)
	}
	if ok, err := e.svc.CanReview(ctx, e.customerID, uuid.New()); err != nil || !ok {
		t.Fatalf("CanReview: %v %v", ok, err)
	}
}

func TestGetShopOrders(t *testing.T) {
	ctx := context.Background()

	withStatus := func(status string) models.OrderWithCustomer {
		var o models.OrderWithCustomer
		o.CurrentStatus = status
		o.CustomerPhone = "+375291234567"
		o.DeliveryAddress = "ул. Ленина, 1"
		return o
	}

	t.Run("hides contacts of unpaid orders only", func(t *testing.T) {
		e := newEnv()
		e.store.byShop = func(_ context.Context, shopID uuid.UUID) ([]models.OrderWithCustomer, error) {
			if shopID != e.shopID {
				t.Fatalf("shop id = %v", shopID)
			}
			return []models.OrderWithCustomer{
				withStatus(models.StatusPending), withStatus(models.StatusCancelled), withStatus(models.StatusPaid),
			}, nil
		}
		orders, err := e.svc.GetShopOrders(ctx, e.sellerID)
		if err != nil || len(orders) != 3 {
			t.Fatalf("got %v %v", orders, err)
		}
		for i, wantContacts := range []bool{false, false, true} {
			if (orders[i].CustomerPhone != "") != wantContacts || (orders[i].DeliveryAddress != "") != wantContacts {
				t.Fatalf("order %d: %q %q", i, orders[i].CustomerPhone, orders[i].DeliveryAddress)
			}
		}
	})

	t.Run("seller without a shop", func(t *testing.T) {
		e := newEnv()
		e.store.shopID = func(context.Context, uuid.UUID) (uuid.UUID, error) { return uuid.Nil, repository.ErrShopNotFound }
		_, err := e.svc.GetShopOrders(ctx, e.sellerID)
		wantKind(t, err, KindForbidden)
	})

	t.Run("storage failure", func(t *testing.T) {
		e := newEnv()
		e.store.byShop = func(context.Context, uuid.UUID) ([]models.OrderWithCustomer, error) { return nil, errBoom }
		if _, err := e.svc.GetShopOrders(ctx, e.sellerID); !errors.Is(err, errBoom) {
			t.Fatalf("got %v", err)
		}
	})
}

func TestCancelUnpaidOrders(t *testing.T) {
	ctx := context.Background()

	t.Run("releases stock and notifies every customer", func(t *testing.T) {
		e := newEnv()
		var before time.Time
		e.store.cancelUnpaid = func(_ context.Context, createdBefore time.Time, _ int) ([]repository.ExpiredOrder, error) {
			before = createdBefore
			return []repository.ExpiredOrder{
				{ID: uuid.New(), CustomerID: e.customerID},
				{ID: uuid.New(), CustomerID: e.customerID},
			}, nil
		}
		n, err := e.svc.CancelUnpaidOrders(ctx, 30*time.Minute)
		if err != nil || n != 2 {
			t.Fatalf("got %d %v", n, err)
		}
		if len(e.catalog.restored) != 2 || len(e.emails()) != 2 || e.store.unpaidLimit != unpaidCancelBatch {
			t.Fatalf("restored %d, emails %d, limit %d", len(e.catalog.restored), len(e.emails()), e.store.unpaidLimit)
		}
		if age := time.Since(before); age < 29*time.Minute || age > 31*time.Minute {
			t.Fatalf("cutoff is %v old", age)
		}
	})

	t.Run("storage failure", func(t *testing.T) {
		e := newEnv()
		e.store.cancelUnpaid = func(context.Context, time.Time, int) ([]repository.ExpiredOrder, error) { return nil, errBoom }
		n, err := e.svc.CancelUnpaidOrders(ctx, time.Minute)
		if n != 0 || !errors.Is(err, errBoom) {
			t.Fatalf("got %d %v", n, err)
		}
	})
}
