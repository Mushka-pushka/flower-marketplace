package repository

import (
	"context"
	"fmt"
	"strings"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/tracing"
)

// OrderStatuses are the columns of the status report. The list is fixed so that
// the response shape does not depend on which statuses exist in the data.
var OrderStatuses = []string{"pending", "paid", "confirmed", "preparing", "packing", "delivery", "delivered", "cancelled"}

var statusDaysQuery = fmt.Sprintf(`
	SELECT * FROM (
		SELECT o.created_at::date::text AS day, o.current_status
		FROM shop.public.orders o
		WHERE o.shop_id = $1::uuid AND o.created_at::date >= current_date - ($2::int - 1)
	)
	PIVOT (count(*) FOR current_status IN ('%s') GROUP BY day)
	ORDER BY day`, strings.Join(OrderStatuses, "', '"))

// OLAPAnalyticsRepository builds reports in SereneDB over the PostgreSQL order tables,
// which are attached as the server "shop" (CREATE SERVER shop FOREIGN DATA WRAPPER postgres_fdw).
type OLAPAnalyticsRepository struct {
	db *pgxpool.Pool
}

// NewOLAPAnalyticsRepository creates a new OLAPAnalyticsRepository.
func NewOLAPAnalyticsRepository(db *pgxpool.Pool) *OLAPAnalyticsRepository {
	return &OLAPAnalyticsRepository{db: db}
}

// NewSereneDBPool opens a connection pool to SereneDB. The simple query protocol is used
// because the reports run over remote tables and need no prepared statements.
func NewSereneDBPool(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse serenedb url: %w", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	return pgxpool.NewWithConfig(ctx, tracing.Pgx(cfg))
}

// GetSalesTrend returns daily orders and revenue of a shop for the last days days, including
// days without sales, with the running total and the 7-day moving average (window functions).
// Pending and cancelled orders are not counted.
func (r *OLAPAnalyticsRepository) GetSalesTrend(ctx context.Context, shopID uuid.UUID, days int) ([]models.SalesTrendDay, error) {
	rows, err := r.db.Query(ctx, `
		WITH days AS (
			SELECT d::date AS day
			FROM generate_series(current_date - ($2::int - 1), current_date, interval '1 day') AS d
		), daily AS (
			SELECT o.created_at::date AS day, count(*) AS orders, sum(o.total_amount) AS revenue
			FROM shop.public.orders o
			WHERE o.shop_id = $1::uuid
			  AND o.current_status NOT IN ('pending', 'cancelled')
			  AND o.created_at::date >= current_date - ($2::int - 1)
			GROUP BY o.created_at::date
		)
		SELECT days.day::text,
		       COALESCE(daily.orders, 0),
		       round(COALESCE(daily.revenue, 0)::numeric, 2),
		       round(sum(COALESCE(daily.revenue, 0)) OVER (ORDER BY days.day)::numeric, 2),
		       round(avg(COALESCE(daily.revenue, 0)) OVER (ORDER BY days.day ROWS BETWEEN 6 PRECEDING AND CURRENT ROW)::numeric, 2)
		FROM days LEFT JOIN daily ON daily.day = days.day
		ORDER BY days.day`, shopID.String(), days)
	if err != nil {
		return nil, fmt.Errorf("query sales trend: %w", err)
	}
	defer rows.Close()

	trend := make([]models.SalesTrendDay, 0, days)
	for rows.Next() {
		var d models.SalesTrendDay
		if err := rows.Scan(&d.Date, &d.OrdersCount, &d.Revenue, &d.RunningRevenue, &d.MovingAverage); err != nil {
			return nil, fmt.Errorf("scan sales trend day: %w", err)
		}
		trend = append(trend, d)
	}
	return trend, rows.Err()
}

// GetStatusDays returns the number of orders of a shop per day and status (PIVOT).
func (r *OLAPAnalyticsRepository) GetStatusDays(ctx context.Context, shopID uuid.UUID, days int) ([]models.StatusDay, error) {
	rows, err := r.db.Query(ctx, statusDaysQuery, shopID.String(), days)
	if err != nil {
		return nil, fmt.Errorf("query status days: %w", err)
	}
	defer rows.Close()

	result := make([]models.StatusDay, 0)
	for rows.Next() {
		var d models.StatusDay
		counts := make([]int64, len(OrderStatuses))
		dest := make([]any, 0, len(counts)+1)
		dest = append(dest, &d.Date)
		for i := range counts {
			dest = append(dest, &counts[i])
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, fmt.Errorf("scan status day: %w", err)
		}
		d.Counts = make(map[string]int64, len(counts))
		for i, status := range OrderStatuses {
			d.Counts[status] = counts[i]
		}
		result = append(result, d)
	}
	return result, rows.Err()
}

// GetSalesByCity returns revenue by shop city and product category for the last days days
// with subtotals per city and a grand total (GROUP BY ROLLUP). Pending and cancelled orders are not counted.
func (r *OLAPAnalyticsRepository) GetSalesByCity(ctx context.Context, days int) ([]models.SalesByCity, error) {
	rows, err := r.db.Query(ctx, `
		SELECT city, category, count(DISTINCT order_id), COALESCE(round(sum(item_total)::numeric, 2), 0)
		FROM (
			SELECT COALESCE(NULLIF(lower(btrim(s.city)), ''), 'не указан') AS city,
			       c.name AS category, o.id AS order_id, oi.total AS item_total
			FROM shop.public.orders o
			JOIN shop.public.order_items oi ON oi.order_id = o.id
			JOIN shop.public.products p ON p.id = oi.product_id
			JOIN shop.public.categories c ON c.id = p.category_id
			JOIN shop.public.shops s ON s.id = o.shop_id
			WHERE o.current_status NOT IN ('pending', 'cancelled')
			  AND o.created_at::date >= current_date - ($1::int - 1)
		) t
		GROUP BY ROLLUP (city, category)
		ORDER BY city NULLS LAST, category NULLS LAST`, days)
	if err != nil {
		return nil, fmt.Errorf("query sales by city: %w", err)
	}
	defer rows.Close()

	result := make([]models.SalesByCity, 0)
	for rows.Next() {
		var row models.SalesByCity
		if err := rows.Scan(&row.City, &row.Category, &row.OrdersCount, &row.Revenue); err != nil {
			return nil, fmt.Errorf("scan sales by city: %w", err)
		}
		switch {
		case row.City == nil:
			row.Level = "total"
		case row.Category == nil:
			row.Level = "city"
		default:
			row.Level = "category"
		}
		if row.City != nil {
			name := capitalize(*row.City)
			row.City = &name
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

func capitalize(s string) string {
	runes := []rune(s)
	if len(runes) == 0 {
		return s
	}
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}
