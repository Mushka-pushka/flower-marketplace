package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
)

// AnalyticsRepository provides sales statistics of a shop.
type AnalyticsRepository struct {
	db *pgxpool.Pool
}

// NewAnalyticsRepository creates a new AnalyticsRepository.
func NewAnalyticsRepository(db *pgxpool.Pool) *AnalyticsRepository {
	return &AnalyticsRepository{db: db}
}

// GetSellerAnalytics returns order counts, revenue and the average order sum of a shop.
// Revenue and the average only include orders that are neither pending nor cancelled.
func (r *AnalyticsRepository) GetSellerAnalytics(ctx context.Context, shopID uuid.UUID) (*models.SellerAnalytics, error) {
	var a models.SellerAnalytics
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*),
		       ROUND(COALESCE(SUM(total_amount) FILTER (WHERE current_status NOT IN ('pending', 'cancelled')), 0)::numeric, 2),
		       COUNT(*) FILTER (WHERE current_status = 'delivered'),
		       COUNT(*) FILTER (WHERE current_status = 'cancelled'),
		       ROUND(COALESCE(AVG(total_amount) FILTER (WHERE current_status NOT IN ('pending', 'cancelled')), 0)::numeric, 2)
		FROM orders WHERE shop_id = $1`, shopID,
	).Scan(&a.TotalOrders, &a.TotalRevenue, &a.CompletedOrders, &a.CancelledOrders, &a.AverageOrderSum)
	if err != nil {
		return nil, fmt.Errorf("query seller analytics: %w", err)
	}
	return &a, nil
}

// GetPopularProducts returns the best-selling products among delivered orders of a shop.
func (r *AnalyticsRepository) GetPopularProducts(ctx context.Context, shopID uuid.UUID, limit int) ([]models.PopularProduct, error) {
	rows, err := r.db.Query(ctx, `
		SELECT oi.product_id::text, p.name, SUM(oi.quantity), ROUND(SUM(oi.total)::numeric, 2), COUNT(DISTINCT oi.order_id)
		FROM order_items oi
		JOIN orders o ON o.id = oi.order_id
		JOIN products p ON p.id = oi.product_id
		WHERE o.shop_id = $1 AND o.current_status = 'delivered'
		GROUP BY oi.product_id, p.name
		ORDER BY SUM(oi.quantity) DESC, p.name
		LIMIT $2`, shopID, limit)
	if err != nil {
		return nil, fmt.Errorf("query popular products: %w", err)
	}
	defer rows.Close()

	products := make([]models.PopularProduct, 0)
	for rows.Next() {
		var p models.PopularProduct
		if err := rows.Scan(&p.ProductID, &p.ProductName, &p.TotalSold, &p.TotalRevenue, &p.OrdersCount); err != nil {
			return nil, fmt.Errorf("scan popular product: %w", err)
		}
		products = append(products, p)
	}
	return products, rows.Err()
}

// GetOrderStatsByStatus returns the number of orders of a shop per status.
func (r *AnalyticsRepository) GetOrderStatsByStatus(ctx context.Context, shopID uuid.UUID) ([]models.OrderStatsByStatus, error) {
	rows, err := r.db.Query(ctx, `
		SELECT current_status, COUNT(*) FROM orders
		WHERE shop_id = $1 GROUP BY current_status ORDER BY COUNT(*) DESC, current_status`, shopID)
	if err != nil {
		return nil, fmt.Errorf("query status stats: %w", err)
	}
	defer rows.Close()

	stats := make([]models.OrderStatsByStatus, 0)
	for rows.Next() {
		var s models.OrderStatsByStatus
		if err := rows.Scan(&s.Status, &s.Count); err != nil {
			return nil, fmt.Errorf("scan status stat: %w", err)
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}

// GetSalesDynamics returns the daily order count and revenue for the last days days.
// Pending and cancelled orders are not counted.
func (r *AnalyticsRepository) GetSalesDynamics(ctx context.Context, shopID uuid.UUID, days int) ([]models.SalesDay, error) {
	rows, err := r.db.Query(ctx, `
		SELECT created_at::date::text, COUNT(*), ROUND(COALESCE(SUM(total_amount), 0)::numeric, 2)
		FROM orders
		WHERE shop_id = $1
		  AND current_status NOT IN ('pending', 'cancelled')
		  AND created_at >= NOW() - make_interval(days => $2::int)
		GROUP BY created_at::date
		ORDER BY created_at::date`, shopID, days)
	if err != nil {
		return nil, fmt.Errorf("query sales dynamics: %w", err)
	}
	defer rows.Close()

	dynamics := make([]models.SalesDay, 0)
	for rows.Next() {
		var d models.SalesDay
		if err := rows.Scan(&d.Date, &d.OrdersCount, &d.Revenue); err != nil {
			return nil, fmt.Errorf("scan sales day: %w", err)
		}
		dynamics = append(dynamics, d)
	}
	return dynamics, rows.Err()
}
