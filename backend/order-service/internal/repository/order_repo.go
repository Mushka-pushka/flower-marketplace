package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/messaging"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
)

// maxListRows protects the service from unbounded responses.
const maxListRows = 500

const orderColumns = `o.id, o.customer_id, o.shop_id, COALESCE(s.name, ''), o.delivery_address_id,
	o.payment_type_id, o.total_amount, COALESCE(o.commission, 0), o.delivery_date,
	COALESCE(o.delivery_time, ''), COALESCE(o.comment, ''), o.current_status, o.created_at, o.updated_at`

const orderFrom = ` FROM orders o LEFT JOIN shops s ON s.id = o.shop_id`

// Customer holds the contact data of a customer.
type Customer struct {
	FirstName string
	LastName  string
	Email     string
	Phone     string
}

// OrderRepository provides access to orders, their lines and status history.
type OrderRepository struct {
	db *pgxpool.Pool
}

// NewOrderRepository creates a new OrderRepository.
func NewOrderRepository(db *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{db: db}
}

// ValidateCheckout checks that the delivery address belongs to the customer and that the
// payment type exists and is active.
func (r *OrderRepository) ValidateCheckout(ctx context.Context, customerID, addressID uuid.UUID, paymentTypeID int) error {
	var addressOK, paymentOK bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM delivery_addresses WHERE id = $1 AND user_id = $2),
		       EXISTS(SELECT 1 FROM payment_types WHERE id = $3 AND is_active = true)`,
		addressID, customerID, paymentTypeID,
	).Scan(&addressOK, &paymentOK)
	if err != nil {
		return fmt.Errorf("validate checkout: %w", err)
	}
	if !addressOK {
		return ErrAddressNotFound
	}
	if !paymentOK {
		return ErrPaymentTypeNotFound
	}
	return nil
}

// CreateOrder stores an order with its lines and the first status record in one transaction.
func (r *OrderRepository) CreateOrder(ctx context.Context, order *models.Order, items []models.OrderItem, history *models.StatusHistory, events ...OutboxMessage) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO orders (id, customer_id, shop_id, delivery_address_id, payment_type_id,
				total_amount, commission, delivery_date, delivery_time, comment, current_status,
				created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`,
			order.ID, order.CustomerID, order.ShopID, order.DeliveryAddressID, order.PaymentTypeID,
			order.TotalAmount, order.Commission, order.DeliveryDate, order.DeliveryTime, order.Comment,
			order.CurrentStatus, order.CreatedAt, order.UpdatedAt,
		)
		if err != nil {
			return fmt.Errorf("insert order: %w", err)
		}

		for _, item := range items {
			_, err := tx.Exec(ctx, `
				INSERT INTO order_items (id, order_id, product_id, quantity, price, total, packaging, created_at)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
				item.ID, item.OrderID, item.ProductID, item.Quantity, item.Price, item.Total,
				item.Packaging, item.CreatedAt,
			)
			if err != nil {
				return fmt.Errorf("insert order item: %w", err)
			}
		}

		if err := insertStatusHistory(ctx, tx, history); err != nil {
			return err
		}
		return addOutboxMessages(ctx, tx, events)
	})
}

// GetOrderByID returns an order or ErrOrderNotFound.
func (r *OrderRepository) GetOrderByID(ctx context.Context, id uuid.UUID) (*models.Order, error) {
	order, err := scanOrder(r.db.QueryRow(ctx, `SELECT `+orderColumns+orderFrom+` WHERE o.id = $1`, id))
	if err != nil {
		return nil, mapNoRows(err, ErrOrderNotFound)
	}
	return order, nil
}

// GetOrderItems returns the plain lines of an order.
func (r *OrderRepository) GetOrderItems(ctx context.Context, orderID uuid.UUID) ([]models.OrderItem, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, order_id, product_id, quantity, price, total, COALESCE(packaging, ''), created_at
		FROM order_items WHERE order_id = $1`, orderID)
	if err != nil {
		return nil, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()

	items := make([]models.OrderItem, 0)
	for rows.Next() {
		var it models.OrderItem
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ProductID, &it.Quantity, &it.Price, &it.Total, &it.Packaging, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetOrderItemsWithNames returns the lines of an order with product names.
func (r *OrderRepository) GetOrderItemsWithNames(ctx context.Context, orderID uuid.UUID) ([]models.OrderItemWithName, error) {
	rows, err := r.db.Query(ctx, `
		SELECT oi.id, oi.order_id, oi.product_id, COALESCE(p.name, 'Товар'), oi.quantity, oi.price,
		       oi.total, COALESCE(oi.packaging, ''), oi.created_at
		FROM order_items oi
		LEFT JOIN products p ON p.id = oi.product_id
		WHERE oi.order_id = $1
		ORDER BY oi.created_at, oi.id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("query order items: %w", err)
	}
	defer rows.Close()

	items := make([]models.OrderItemWithName, 0)
	for rows.Next() {
		var it models.OrderItemWithName
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ProductID, &it.ProductName, &it.Quantity,
			&it.Price, &it.Total, &it.Packaging, &it.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// GetStatusHistory returns the status history of an order, oldest first.
func (r *OrderRepository) GetStatusHistory(ctx context.Context, orderID uuid.UUID) ([]models.StatusHistory, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, order_id, status, COALESCE(changed_by, ''), COALESCE(comment, ''), created_at
		FROM order_status_history WHERE order_id = $1 ORDER BY created_at, id`, orderID)
	if err != nil {
		return nil, fmt.Errorf("query status history: %w", err)
	}
	defer rows.Close()

	history := make([]models.StatusHistory, 0)
	for rows.Next() {
		var h models.StatusHistory
		if err := rows.Scan(&h.ID, &h.OrderID, &h.Status, &h.ChangedBy, &h.Comment, &h.CreatedAt); err != nil {
			return nil, fmt.Errorf("scan status history: %w", err)
		}
		history = append(history, h)
	}
	return history, rows.Err()
}

// TransitionStatus moves an order to a new status and records it in the history, atomically.
// It succeeds only if the current status is one of allowedFrom; otherwise it returns
// ErrOrderNotFound or ErrStatusConflict.
func (r *OrderRepository) TransitionStatus(ctx context.Context, orderID uuid.UUID, allowedFrom []string, to, changedBy, comment string, events ...OutboxMessage) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE orders SET current_status = $1, updated_at = NOW()
			WHERE id = $2 AND current_status = ANY($3::text[])`,
			to, orderID, allowedFrom)
		if err != nil {
			return fmt.Errorf("update order status: %w", err)
		}
		if tag.RowsAffected() == 0 {
			var exists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM orders WHERE id = $1)`, orderID).Scan(&exists); err != nil {
				return fmt.Errorf("check order: %w", err)
			}
			if !exists {
				return ErrOrderNotFound
			}
			return ErrStatusConflict
		}

		if err := insertStatusHistory(ctx, tx, &models.StatusHistory{
			ID: uuid.New(), OrderID: orderID, Status: to, ChangedBy: changedBy, Comment: comment,
		}); err != nil {
			return err
		}
		return addOutboxMessages(ctx, tx, events)
	})
}

// GetOrdersByCustomer returns the customer's orders, newest first.
func (r *OrderRepository) GetOrdersByCustomer(ctx context.Context, customerID uuid.UUID) ([]models.Order, error) {
	rows, err := r.db.Query(ctx, `SELECT `+orderColumns+orderFrom+
		` WHERE o.customer_id = $1 ORDER BY o.created_at DESC LIMIT $2`, customerID, maxListRows)
	if err != nil {
		return nil, fmt.Errorf("query customer orders: %w", err)
	}
	defer rows.Close()

	orders := make([]models.Order, 0)
	for rows.Next() {
		order, err := scanOrder(rows)
		if err != nil {
			return nil, fmt.Errorf("scan order: %w", err)
		}
		orders = append(orders, *order)
	}
	return orders, rows.Err()
}

// GetOrdersByShopID returns the shop's orders with customer contacts and product names, newest first.
func (r *OrderRepository) GetOrdersByShopID(ctx context.Context, shopID uuid.UUID) ([]models.OrderWithCustomer, error) {
	rows, err := r.db.Query(ctx, `
		SELECT `+orderColumns+`,
			COALESCE(u.first_name, ''), COALESCE(u.last_name, ''), u.email,
			COALESCE((SELECT string_agg(p.name, ', ' ORDER BY p.name)
			          FROM order_items oi JOIN products p ON p.id = oi.product_id
			          WHERE oi.order_id = o.id), ''),
			COALESCE(u.phone, ''), COALESCE(da.address, '')
		`+orderFrom+` JOIN users u ON u.id = o.customer_id
		LEFT JOIN delivery_addresses da ON da.id = o.delivery_address_id
		WHERE o.shop_id = $1 ORDER BY o.created_at DESC LIMIT $2`, shopID, maxListRows)
	if err != nil {
		return nil, fmt.Errorf("query shop orders: %w", err)
	}
	defer rows.Close()

	orders := make([]models.OrderWithCustomer, 0)
	for rows.Next() {
		var o models.OrderWithCustomer
		targets := append(orderTargets(&o.Order), &o.CustomerFirstName, &o.CustomerLastName,
			&o.CustomerEmail, &o.ProductNames, &o.CustomerPhone, &o.DeliveryAddress)
		if err := rows.Scan(targets...); err != nil {
			return nil, fmt.Errorf("scan shop order: %w", err)
		}
		orders = append(orders, o)
	}
	return orders, rows.Err()
}

// GetOrderItemsByCustomer returns all lines of the customer's orders, newest first.
func (r *OrderRepository) GetOrderItemsByCustomer(ctx context.Context, customerID uuid.UUID) ([]models.OrderItemWithStatus, error) {
	rows, err := r.db.Query(ctx, `
		SELECT oi.id, oi.order_id, oi.product_id, p.name, oi.price, oi.quantity, oi.total,
		       o.current_status, o.shop_id, COALESCE(s.name, ''), o.delivery_date,
		       COALESCE(o.delivery_time, ''), COALESCE(o.comment, ''), o.created_at, o.updated_at
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id
		LEFT JOIN shops s ON s.id = o.shop_id
		WHERE o.customer_id = $1
		ORDER BY o.created_at DESC, oi.id
		LIMIT $2`, customerID, maxListRows)
	if err != nil {
		return nil, fmt.Errorf("query customer order items: %w", err)
	}
	defer rows.Close()

	items := make([]models.OrderItemWithStatus, 0)
	for rows.Next() {
		var it models.OrderItemWithStatus
		if err := rows.Scan(&it.ID, &it.OrderID, &it.ProductID, &it.ProductName, &it.ProductPrice,
			&it.Quantity, &it.Total, &it.OrderStatus, &it.ShopID, &it.ShopName, &it.DeliveryDate,
			&it.DeliveryTime, &it.Comment, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, fmt.Errorf("scan order item: %w", err)
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

// CanReview tells whether the user has a delivered order containing the product.
func (r *OrderRepository) CanReview(ctx context.Context, userID, productID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM orders o JOIN order_items oi ON oi.order_id = o.id
			WHERE o.customer_id = $1 AND oi.product_id = $2 AND o.current_status = $3)`,
		userID, productID, models.StatusDelivered).Scan(&exists)
	return exists, err
}

// GetCustomer returns the customer's contact data.
func (r *OrderRepository) GetCustomer(ctx context.Context, customerID uuid.UUID) (*Customer, error) {
	var c Customer
	err := r.db.QueryRow(ctx,
		`SELECT COALESCE(first_name, ''), COALESCE(last_name, ''), email, COALESCE(phone, '')
		 FROM users WHERE id = $1`,
		customerID).Scan(&c.FirstName, &c.LastName, &c.Email, &c.Phone)
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// GetDeliveryAddress returns the delivery address of an order or ErrAddressNotFound.
func (r *OrderRepository) GetDeliveryAddress(ctx context.Context, addressID uuid.UUID) (*models.DeliveryAddressInfo, error) {
	var a models.DeliveryAddressInfo
	err := r.db.QueryRow(ctx, `
		SELECT address, COALESCE(entrance, ''), COALESCE(floor, ''), COALESCE(intercom, ''), COALESCE(comment, '')
		FROM delivery_addresses WHERE id = $1`, addressID,
	).Scan(&a.Address, &a.Entrance, &a.Floor, &a.Intercom, &a.Comment)
	if err != nil {
		return nil, mapNoRows(err, ErrAddressNotFound)
	}
	return &a, nil
}

// GetShopIDBySellerID returns the seller's shop or ErrShopNotFound.
func (r *OrderRepository) GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error) {
	var shopID uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM shops WHERE seller_id = $1`, sellerID).Scan(&shopID)
	if err != nil {
		return uuid.Nil, mapNoRows(err, ErrShopNotFound)
	}
	return shopID, nil
}

func insertStatusHistory(ctx context.Context, tx pgx.Tx, h *models.StatusHistory) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO order_status_history (id, order_id, status, changed_by, comment, created_at)
		VALUES ($1, $2, $3, $4, $5, NOW())`,
		h.ID, h.OrderID, h.Status, h.ChangedBy, h.Comment)
	if err != nil {
		return fmt.Errorf("insert status history: %w", err)
	}
	return nil
}

func orderTargets(o *models.Order) []any {
	return []any{
		&o.ID, &o.CustomerID, &o.ShopID, &o.ShopName, &o.DeliveryAddressID, &o.PaymentTypeID,
		&o.TotalAmount, &o.Commission, &o.DeliveryDate, &o.DeliveryTime, &o.Comment,
		&o.CurrentStatus, &o.CreatedAt, &o.UpdatedAt,
	}
}

func scanOrder(row rowScanner) (*models.Order, error) {
	var o models.Order
	if err := row.Scan(orderTargets(&o)...); err != nil {
		return nil, err
	}
	return &o, nil
}

// ExpiredOrder identifies an order that was cancelled because it stayed unpaid.
type ExpiredOrder struct {
	ID         uuid.UUID
	CustomerID uuid.UUID
	ShopID     uuid.UUID
}

// CancelUnpaidOrders cancels pending orders created before createdBefore, at most limit at a time,
// and records the change in their history. Rows locked by another instance are skipped.
// The cutoff is computed by the caller because order times are written by the application.
func (r *OrderRepository) CancelUnpaidOrders(ctx context.Context, createdBefore time.Time, limit int) ([]ExpiredOrder, error) {
	var expired []ExpiredOrder

	err := withTx(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH unpaid AS (
				SELECT id FROM orders
				WHERE current_status = $1 AND created_at < $2
				ORDER BY created_at
				LIMIT $3
				FOR UPDATE SKIP LOCKED
			)
			UPDATE orders o SET current_status = $4, updated_at = $5
			FROM unpaid u WHERE o.id = u.id
			RETURNING o.id, o.customer_id, o.shop_id`,
			models.StatusPending, createdBefore, limit, models.StatusCancelled, time.Now())
		if err != nil {
			return fmt.Errorf("cancel unpaid orders: %w", err)
		}
		for rows.Next() {
			var e ExpiredOrder
			if err := rows.Scan(&e.ID, &e.CustomerID, &e.ShopID); err != nil {
				rows.Close()
				return fmt.Errorf("scan cancelled order: %w", err)
			}
			expired = append(expired, e)
		}
		rows.Close() // the result must be consumed before the next statement of the transaction
		if err := rows.Err(); err != nil {
			return fmt.Errorf("read cancelled orders: %w", err)
		}

		for _, e := range expired {
			err := insertStatusHistory(ctx, tx, &models.StatusHistory{
				ID: uuid.New(), OrderID: e.ID, Status: models.StatusCancelled,
				ChangedBy: "system", Comment: "Заказ автоматически отменён: не оплачен вовремя",
			})
			if err != nil {
				return err
			}
			if err := AddOutboxEvent(ctx, tx, messaging.QueueOrderCancelled, messaging.OrderEvent{
				Event: messaging.EventOrderCancelled, OrderID: e.ID.String(), Timestamp: time.Now().Unix(),
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return expired, nil
}
