package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/client"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

const (
	roleCustomer = "customer"
	roleSeller   = "seller"
	roleAdmin    = "admin"

	maxOrderItems   = 50
	maxItemQuantity = 99
	maxCommentRunes = 500

	// sideEffectTimeout bounds stock restoration, event publishing and notifications that
	// must complete even if the client has already disconnected.
	sideEffectTimeout = 15 * time.Second
	// unpaidCancelBatch limits how many orders are cancelled in one sweep.
	unpaidCancelBatch = 100
)

// Actor is the authenticated user performing a request.
type Actor struct {
	ID   uuid.UUID
	Role string
}

type stockCatalog interface {
	ReserveStock(ctx context.Context, items []client.StockItem) ([]client.ReservedItem, error)
	RestoreStock(ctx context.Context, items []client.StockItem) error
}

type eventPublisher interface {
	Publish(ctx context.Context, queue string, event any) error
}

// OrderService implements order placement, access and status management.
type OrderService struct {
	orders         OrderStore
	catalog        stockCatalog
	events         eventPublisher
	commissionRate float64
	notifications  NotificationStore
}

// NewOrderService creates an OrderService.
func NewOrderService(orders OrderStore, catalog stockCatalog, events eventPublisher, commissionRate float64) *OrderService {
	return &OrderService{orders: orders, catalog: catalog, events: events, commissionRate: commissionRate}
}

// WithNotifications turns on the notifications on the site.
func (s *OrderService) WithNotifications(store NotificationStore) *OrderService {
	s.notifications = store
	return s
}

// CreateOrder reserves the products in the catalog and stores an order for the customer.
// The shop and the prices come from the catalog, never from the client.
func (s *OrderService) CreateOrder(ctx context.Context, customerID uuid.UUID, req *models.CreateOrderRequest) (*models.Order, error) {
	lines, err := normalizeItems(req.Items)
	if err != nil {
		return nil, err
	}
	comment := strings.TrimSpace(req.Comment)
	if utf8.RuneCountInString(comment) > maxCommentRunes {
		return nil, invalid(fmt.Sprintf("comment must not exceed %d characters", maxCommentRunes))
	}
	if req.DeliveryAddressID == uuid.Nil {
		return nil, invalid("delivery_address_id is required")
	}
	if req.PaymentTypeID <= 0 {
		return nil, invalid("payment_type_id is required")
	}

	err = s.orders.ValidateCheckout(ctx, customerID, req.DeliveryAddressID, req.PaymentTypeID)
	switch {
	case errors.Is(err, repository.ErrAddressNotFound):
		return nil, invalid("delivery address not found")
	case errors.Is(err, repository.ErrPaymentTypeNotFound):
		return nil, invalid("payment type is not available")
	case err != nil:
		return nil, err
	}

	stock := make([]client.StockItem, len(lines))
	for i, l := range lines {
		stock[i] = client.StockItem{ProductID: l.ProductID, Quantity: l.Quantity}
	}

	reserved, err := s.catalog.ReserveStock(ctx, stock)
	if err != nil {
		return nil, mapCatalogError(err)
	}

	orderID := uuid.New()
	order, items, err := s.buildOrder(orderID, customerID, req, comment, reserved, len(lines))
	if err != nil {
		s.restoreStock(ctx, orderID, stock, "order rejected")
		return nil, err
	}

	history := &models.StatusHistory{
		ID: uuid.New(), OrderID: orderID, Status: models.StatusPending, ChangedBy: "system", Comment: "Заказ создан",
	}
	if err := s.orders.CreateOrder(ctx, order, items, history, createdEvent(order)); err != nil {
		s.restoreStock(ctx, orderID, stock, "order was not saved")
		return nil, fmt.Errorf("create order: %w", err)
	}

	s.notifyCustomer(ctx, order.CustomerID, order.ID, models.StatusPending, "order_created")
	s.notifyShop(ctx, order.ShopID, newOrderNotification(order))
	return order, nil
}

// buildOrder prices the reserved lines in cents and builds the order with its lines.
func (s *OrderService) buildOrder(orderID, customerID uuid.UUID, req *models.CreateOrderRequest, comment string,
	reserved []client.ReservedItem, wantLines int) (*models.Order, []models.OrderItem, error) {

	if len(reserved) != wantLines {
		return nil, nil, fmt.Errorf("catalog reserved %d lines, want %d", len(reserved), wantLines)
	}
	shopID := reserved[0].ShopID
	now := time.Now()

	var totalCents int64
	items := make([]models.OrderItem, 0, len(reserved))
	for _, line := range reserved {
		if line.ShopID != shopID {
			return nil, nil, invalid("all products in an order must belong to the same shop")
		}
		priceCents := toCents(line.Price)
		if priceCents <= 0 {
			return nil, nil, fmt.Errorf("product %s has an invalid price %v", line.ProductID, line.Price)
		}
		lineCents := priceCents * int64(line.Quantity)
		totalCents += lineCents
		items = append(items, models.OrderItem{
			ID: uuid.New(), OrderID: orderID, ProductID: line.ProductID, Quantity: line.Quantity,
			Price: fromCents(priceCents), Total: fromCents(lineCents), Packaging: line.Packaging, CreatedAt: now,
		})
	}
	commissionCents := int64(math.Round(float64(totalCents) * s.commissionRate))

	order := &models.Order{
		ID:                orderID,
		CustomerID:        customerID,
		ShopID:            shopID,
		DeliveryAddressID: req.DeliveryAddressID,
		PaymentTypeID:     req.PaymentTypeID,
		TotalAmount:       fromCents(totalCents),
		Commission:        fromCents(commissionCents),
		Comment:           comment,
		CurrentStatus:     models.StatusPending,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	return order, items, nil
}

// GetOrder returns an order with lines, history and customer contacts if the actor may see it.
// A seller gets the phone and the delivery address only for paid orders.
func (s *OrderService) GetOrder(ctx context.Context, actor Actor, id uuid.UUID) (*models.OrderResponse, error) {
	order, err := s.getOrder(ctx, id)
	if err != nil {
		return nil, err
	}
	role, err := s.actingRole(ctx, actor, order)
	if err != nil {
		return nil, err
	}

	items, err := s.orders.GetOrderItemsWithNames(ctx, id)
	if err != nil {
		return nil, err
	}
	statuses, err := s.orders.GetStatusHistory(ctx, id)
	if err != nil {
		return nil, err
	}

	resp := &models.OrderResponse{Order: *order, Items: items, Statuses: statuses}
	customer, err := s.orders.GetCustomer(ctx, order.CustomerID)
	if err != nil {
		slog.WarnContext(ctx, "load order customer", "order_id", id, "error", err)
	} else {
		resp.CustomerFirstName = customer.FirstName
		resp.CustomerLastName = customer.LastName
		resp.CustomerEmail = customer.Email
	}

	if canSeeDeliveryContacts(role, order.CurrentStatus) {
		if customer != nil {
			resp.CustomerPhone = customer.Phone
		}
		addr, err := s.orders.GetDeliveryAddress(ctx, order.DeliveryAddressID)
		if err != nil {
			slog.WarnContext(ctx, "load order delivery address", "order_id", id, "error", err)
		} else {
			resp.DeliveryAddress = addr
		}
	}
	return resp, nil
}

// canSeeDeliveryContacts hides the phone and the address from a seller until the order is paid.
func canSeeDeliveryContacts(role, status string) bool {
	if role != roleSeller {
		return true
	}
	return status != models.StatusPending && status != models.StatusCancelled
}

// GetMyOrders returns the user's own orders.
func (s *OrderService) GetMyOrders(ctx context.Context, userID uuid.UUID) ([]models.Order, error) {
	return s.orders.GetOrdersByCustomer(ctx, userID)
}

// GetMyOrderItems returns all lines of the user's own orders.
func (s *OrderService) GetMyOrderItems(ctx context.Context, userID uuid.UUID) ([]models.OrderItemWithStatus, error) {
	return s.orders.GetOrderItemsByCustomer(ctx, userID)
}

// GetShopOrders returns the orders of the seller's shop.
func (s *OrderService) GetShopOrders(ctx context.Context, sellerID uuid.UUID) ([]models.OrderWithCustomer, error) {
	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return nil, err
	}
	orders, err := s.orders.GetOrdersByShopID(ctx, shopID)
	if err != nil {
		return nil, err
	}
	for i := range orders {
		if !canSeeDeliveryContacts(roleSeller, orders[i].CurrentStatus) {
			orders[i].CustomerPhone = ""
			orders[i].DeliveryAddress = ""
		}
	}
	return orders, nil
}

// CanReview tells whether the user bought and received the product.
func (s *OrderService) CanReview(ctx context.Context, userID, productID uuid.UUID) (bool, error) {
	return s.orders.CanReview(ctx, userID, productID)
}

// CancelOrder cancels an order if the actor may do so in its current status and returns
// the reserved products to stock.
func (s *OrderService) CancelOrder(ctx context.Context, actor Actor, orderID uuid.UUID) error {
	order, err := s.getOrder(ctx, orderID)
	if err != nil {
		return err
	}
	role, err := s.actingRole(ctx, actor, order)
	if err != nil {
		return err
	}

	comment := map[string]string{
		roleCustomer: "Заказ отменён покупателем",
		roleSeller:   "Заказ отменён продавцом",
		roleAdmin:    "Заказ отменён администратором",
	}[role]

	err = s.orders.TransitionStatus(ctx, orderID, models.CancellableStatuses(role), models.StatusCancelled, role, comment, cancelledEvent(orderID))
	switch {
	case errors.Is(err, repository.ErrOrderNotFound):
		return notFound("order not found")
	case errors.Is(err, repository.ErrStatusConflict):
		return conflict(fmt.Sprintf("an order in status %q cannot be cancelled", order.CurrentStatus))
	case err != nil:
		return err
	}

	// Only the request that won the status transition gets here, so stock is restored once.
	s.releaseStock(ctx, orderID)
	s.notifyCustomer(ctx, order.CustomerID, orderID, models.StatusCancelled, "order_status_changed")
	switch role {
	case roleCustomer:
		s.notifyShop(ctx, order.ShopID, cancelledByCustomerNotification(orderID))
	case roleSeller:
		s.notifyUser(ctx, order.CustomerID, cancelledBySellerNotification(orderID))
	}
	return nil
}

// UpdateStatusBySeller moves an order of the seller's shop to its next status.
func (s *OrderService) UpdateStatusBySeller(ctx context.Context, sellerID, orderID uuid.UUID, req models.UpdateOrderStatusRequest) error {
	comment := strings.TrimSpace(req.Comment)
	if utf8.RuneCountInString(comment) > maxCommentRunes {
		return invalid(fmt.Sprintf("comment must not exceed %d characters", maxCommentRunes))
	}

	shopID, err := resolveShop(ctx, s.orders, sellerID)
	if err != nil {
		return err
	}
	order, err := s.getOrder(ctx, orderID)
	if err != nil {
		return err
	}
	if order.ShopID != shopID {
		return notFound("order not found")
	}

	next, ok := models.NextSellerStatus(order.CurrentStatus)
	if !ok {
		if order.CurrentStatus == models.StatusPending {
			return invalid("order has not been paid yet")
		}
		return invalid("cannot change status of delivered or cancelled order")
	}
	if req.Status != next {
		return invalid(fmt.Sprintf("invalid status transition: from %s you can only go to %s", order.CurrentStatus, next))
	}

	// The update only applies if the status is still the one we validated against.
	err = s.orders.TransitionStatus(ctx, orderID, []string{order.CurrentStatus}, next, roleSeller, comment)
	switch {
	case errors.Is(err, repository.ErrOrderNotFound):
		return notFound("order not found")
	case errors.Is(err, repository.ErrStatusConflict):
		return conflict("order status has changed, reload the order and try again")
	case err != nil:
		return err
	}

	s.notifyCustomer(ctx, order.CustomerID, orderID, next, "order_status_changed")
	s.notifyUser(ctx, order.CustomerID, statusNotification(orderID, next))
	return nil
}

// MarkPaid moves a pending order to "paid"; it is called when the payment service reports success.
// An error of kind KindNotFound or KindConflict means the event cannot be applied and must not be retried.
func (s *OrderService) MarkPaid(ctx context.Context, orderID uuid.UUID) error {
	order, err := s.getOrder(ctx, orderID)
	if err != nil {
		return err
	}
	err = s.orders.TransitionStatus(ctx, orderID, []string{models.StatusPending}, models.StatusPaid, "system", "Оплата получена")
	switch {
	case errors.Is(err, repository.ErrOrderNotFound):
		return notFound("order not found")
	case errors.Is(err, repository.ErrStatusConflict):
		return conflict(fmt.Sprintf("an order in status %q cannot be paid", order.CurrentStatus))
	case err != nil:
		return err
	}

	s.notifyCustomer(ctx, order.CustomerID, orderID, models.StatusPaid, "order_status_changed")
	s.notifyShop(ctx, order.ShopID, paidNotification(orderID))
	return nil
}

func (s *OrderService) getOrder(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	order, err := s.orders.GetOrderByID(ctx, id)
	if errors.Is(err, repository.ErrOrderNotFound) {
		return nil, notFound("order not found")
	}
	return order, err
}

// actingRole returns the capacity in which the actor handles the order: admin, the customer who
// placed it, or the seller of its shop. Other users get "not found" so order IDs cannot be probed.
func (s *OrderService) actingRole(ctx context.Context, actor Actor, order *models.Order) (string, error) {
	if actor.Role == roleAdmin {
		return roleAdmin, nil
	}
	if order.CustomerID == actor.ID {
		return roleCustomer, nil
	}
	if actor.Role == roleSeller {
		shopID, err := s.orders.GetShopIDBySellerID(ctx, actor.ID)
		switch {
		case err == nil && shopID == order.ShopID:
			return roleSeller, nil
		case err != nil && !errors.Is(err, repository.ErrShopNotFound):
			return "", err
		}
	}
	return "", notFound("order not found")
}

// releaseStock returns the products of an order to stock.
func (s *OrderService) releaseStock(ctx context.Context, orderID uuid.UUID) {
	items, err := s.orders.GetOrderItems(ctx, orderID)
	if err != nil {
		slog.ErrorContext(ctx, "load order items to restore stock", "order_id", orderID, "error", err)
		return
	}
	stock := make([]client.StockItem, len(items))
	for i, it := range items {
		stock[i] = client.StockItem{ProductID: it.ProductID, Quantity: it.Quantity}
	}
	s.restoreStock(ctx, orderID, stock, "order cancelled")
}

// restoreStock returns reserved items to stock. It keeps going after the request context is
// cancelled and only logs a failure, because there is nobody left to report it to.
func (s *OrderService) restoreStock(ctx context.Context, orderID uuid.UUID, items []client.StockItem, reason string) {
	ctx, cancel := sideEffectContext(ctx)
	defer cancel()
	if err := s.catalog.RestoreStock(ctx, items); err != nil {
		slog.ErrorContext(ctx, "STOCK NOT RESTORED, fix manually",
			"order_id", orderID, "reason", reason, "items", items, "error", err)
	}
}

// normalizeItems validates the requested lines and merges duplicate products.
func normalizeItems(items []models.OrderItemRequest) ([]models.OrderItemRequest, error) {
	if len(items) == 0 {
		return nil, invalid("order must have at least one item")
	}
	index := make(map[uuid.UUID]int, len(items))
	merged := make([]models.OrderItemRequest, 0, len(items))
	for _, it := range items {
		if it.ProductID == uuid.Nil {
			return nil, invalid("product_id is required for every item")
		}
		if it.Quantity < 1 || it.Quantity > maxItemQuantity {
			return nil, invalid(fmt.Sprintf("quantity must be between 1 and %d", maxItemQuantity))
		}
		if i, ok := index[it.ProductID]; ok {
			merged[i].Quantity += it.Quantity
			continue
		}
		index[it.ProductID] = len(merged)
		merged = append(merged, it)
	}
	if len(merged) > maxOrderItems {
		return nil, invalid(fmt.Sprintf("an order may contain at most %d different products", maxOrderItems))
	}
	for _, it := range merged {
		if it.Quantity > maxItemQuantity {
			return nil, invalid(fmt.Sprintf("quantity of a product must not exceed %d", maxItemQuantity))
		}
	}
	return merged, nil
}

func mapCatalogError(err error) error {
	switch {
	case errors.Is(err, client.ErrOutOfStock):
		return conflict(err.Error())
	case errors.Is(err, client.ErrProductUnavailable):
		return conflict(err.Error())
	case errors.Is(err, client.ErrCatalogUnavailable):
		return unavailable("catalog is temporarily unavailable, try again later")
	default:
		return fmt.Errorf("reserve stock: %w", err)
	}
}

// resolveShop returns the shop of a seller or a "forbidden" error if the seller has none.
func resolveShop(ctx context.Context, orders ShopResolver, sellerID uuid.UUID) (uuid.UUID, error) {
	shopID, err := orders.GetShopIDBySellerID(ctx, sellerID)
	if errors.Is(err, repository.ErrShopNotFound) {
		return uuid.Nil, forbidden("seller has no shop")
	}
	return shopID, err
}

// GetOrderSummary returns the order data other services need. Callers authenticate
// with the internal token, so no per-user access check is made.
func (s *OrderService) GetOrderSummary(ctx context.Context, id uuid.UUID) (*models.OrderSummary, error) {
	order, err := s.getOrder(ctx, id)
	if err != nil {
		return nil, err
	}
	return &models.OrderSummary{
		ID: order.ID, CustomerID: order.CustomerID, ShopID: order.ShopID,
		TotalAmount: order.TotalAmount, CurrentStatus: order.CurrentStatus,
	}, nil
}

// CancelUnpaidOrders cancels orders that were not paid within ttl, returns their products to
// stock and tells the payment service and the customers. It returns the number of cancelled orders.
func (s *OrderService) CancelUnpaidOrders(ctx context.Context, ttl time.Duration) (int, error) {
	expired, err := s.orders.CancelUnpaidOrders(ctx, time.Now().Add(-ttl), unpaidCancelBatch)
	if err != nil {
		return 0, err
	}
	for _, e := range expired {
		s.releaseStock(ctx, e.ID)
		s.notifyCustomer(ctx, e.CustomerID, e.ID, models.StatusCancelled, "order_status_changed")
		s.notifyShop(ctx, e.ShopID, expiredNotification(e.ID))
	}
	return len(expired), nil
}

// Amounts are computed in cents to avoid floating point drift and stored with two decimals.
func toCents(v float64) int64   { return int64(math.Round(v * 100)) }
func fromCents(c int64) float64 { return float64(c) / 100 }
