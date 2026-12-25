package service

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/repository"
)

// ShopResolver finds the shop of a seller.
type ShopResolver interface {
	GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error)
}

// OrderStore is the order storage the order service depends on.
type OrderStore interface {
	ShopResolver
	ValidateCheckout(ctx context.Context, customerID, addressID uuid.UUID, paymentTypeID int) error
	CreateOrder(ctx context.Context, order *models.Order, items []models.OrderItem, history *models.StatusHistory, events ...repository.OutboxMessage) error
	GetOrderByID(ctx context.Context, id uuid.UUID) (*models.Order, error)
	GetOrderItems(ctx context.Context, orderID uuid.UUID) ([]models.OrderItem, error)
	GetOrderItemsWithNames(ctx context.Context, orderID uuid.UUID) ([]models.OrderItemWithName, error)
	GetStatusHistory(ctx context.Context, orderID uuid.UUID) ([]models.StatusHistory, error)
	TransitionStatus(ctx context.Context, orderID uuid.UUID, allowedFrom []string, to, changedBy, comment string, events ...repository.OutboxMessage) error
	GetOrdersByCustomer(ctx context.Context, customerID uuid.UUID) ([]models.Order, error)
	GetOrdersByShopID(ctx context.Context, shopID uuid.UUID) ([]models.OrderWithCustomer, error)
	GetOrderItemsByCustomer(ctx context.Context, customerID uuid.UUID) ([]models.OrderItemWithStatus, error)
	CanReview(ctx context.Context, userID, productID uuid.UUID) (bool, error)
	GetCustomer(ctx context.Context, customerID uuid.UUID) (*repository.Customer, error)
	GetDeliveryAddress(ctx context.Context, addressID uuid.UUID) (*models.DeliveryAddressInfo, error)
	CancelUnpaidOrders(ctx context.Context, createdBefore time.Time, limit int) ([]repository.ExpiredOrder, error)
}

// AnalyticsStore is the seller analytics storage.
type AnalyticsStore interface {
	GetSellerAnalytics(ctx context.Context, shopID uuid.UUID) (*models.SellerAnalytics, error)
	GetPopularProducts(ctx context.Context, shopID uuid.UUID, limit int) ([]models.PopularProduct, error)
	GetOrderStatsByStatus(ctx context.Context, shopID uuid.UUID) ([]models.OrderStatsByStatus, error)
	GetSalesDynamics(ctx context.Context, shopID uuid.UUID, days int) ([]models.SalesDay, error)
}

// OLAPStore is the OLAP report storage.
type OLAPStore interface {
	GetSalesTrend(ctx context.Context, shopID uuid.UUID, days int) ([]models.SalesTrendDay, error)
	GetStatusDays(ctx context.Context, shopID uuid.UUID, days int) ([]models.StatusDay, error)
	GetSalesByCity(ctx context.Context, days int) ([]models.SalesByCity, error)
}

// NotificationStore is the storage of the notifications shown on the site.
type NotificationStore interface {
	Create(ctx context.Context, n *models.Notification) error
	CreateForShop(ctx context.Context, shopID uuid.UUID, n *models.Notification) error
	List(ctx context.Context, userID uuid.UUID) ([]models.Notification, error)
	CountUnread(ctx context.Context, userID uuid.UUID) (int, error)
	MarkRead(ctx context.Context, userID, id uuid.UUID) error
	MarkAllRead(ctx context.Context, userID uuid.UUID) error
}

var (
	_ OrderStore        = (*repository.OrderRepository)(nil)
	_ AnalyticsStore    = (*repository.AnalyticsRepository)(nil)
	_ OLAPStore         = (*repository.OLAPAnalyticsRepository)(nil)
	_ NotificationStore = (*repository.NotificationRepository)(nil)
)
