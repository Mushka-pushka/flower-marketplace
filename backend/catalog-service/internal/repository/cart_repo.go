package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

// CartRepository provides access to shopping carts.
type CartRepository struct {
	db *pgxpool.Pool
}

// NewCartRepository creates a new CartRepository.
func NewCartRepository(db *pgxpool.Pool) *CartRepository {
	return &CartRepository{db: db}
}

// AddToCart adds a product to the cart or increases its quantity (capped at maxQuantity).
// It returns ErrProductNotFound when the product does not exist or is inactive.
// Requires the unique index on cart_items (user_id, product_id).
func (r *CartRepository) AddToCart(ctx context.Context, userID, productID uuid.UUID, quantity, maxQuantity int) error {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO cart_items (id, user_id, product_id, quantity, created_at, updated_at)
		SELECT $1::uuid, $2::uuid, p.id, LEAST($3::int, $5::int), NOW(), NOW()
		FROM products p
		WHERE p.id = $4 AND p.is_active = true
		ON CONFLICT (user_id, product_id) DO UPDATE
		SET quantity = LEAST(cart_items.quantity + EXCLUDED.quantity, $5::int), updated_at = NOW()`,
		uuid.New(), userID, quantity, productID, maxQuantity)
	if err != nil {
		return fmt.Errorf("add to cart: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrProductNotFound
	}
	return nil
}

// GetCartByUserID returns the user's cart with product data.
func (r *CartRepository) GetCartByUserID(ctx context.Context, userID uuid.UUID) ([]models.CartItemWithProduct, error) {
	rows, err := r.db.Query(ctx, `
		SELECT ci.id, ci.user_id, ci.product_id, ci.quantity, ci.created_at, ci.updated_at,
			p.name, p.price,
			COALESCE((SELECT image_url FROM product_images
				WHERE product_id = p.id ORDER BY is_main DESC, sort_order LIMIT 1), '')
		FROM cart_items ci
		JOIN products p ON p.id = ci.product_id
		WHERE ci.user_id = $1
		ORDER BY ci.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("query cart: %w", err)
	}
	defer rows.Close()

	items := make([]models.CartItemWithProduct, 0)
	for rows.Next() {
		var item models.CartItemWithProduct
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.ProductID, &item.Quantity, &item.CreatedAt, &item.UpdatedAt,
			&item.ProductName, &item.ProductPrice, &item.ProductImage,
		); err != nil {
			return nil, fmt.Errorf("scan cart item: %w", err)
		}
		item.TotalPrice = float64(item.Quantity) * item.ProductPrice
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read cart: %w", err)
	}
	return items, nil
}

// UpdateCartItemQuantity sets the quantity of a product in the user's cart.
func (r *CartRepository) UpdateCartItemQuantity(ctx context.Context, userID, productID uuid.UUID, quantity int) error {
	return execExpectingRow(ctx, r.db, ErrCartItemNotFound,
		`UPDATE cart_items SET quantity = $1, updated_at = NOW() WHERE user_id = $2 AND product_id = $3`,
		quantity, userID, productID)
}

// RemoveFromCart removes a product from the user's cart. Removing a missing item is not an error.
func (r *CartRepository) RemoveFromCart(ctx context.Context, userID, productID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1 AND product_id = $2`, userID, productID)
	return err
}

// ClearCart removes all items from the user's cart.
func (r *CartRepository) ClearCart(ctx context.Context, userID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM cart_items WHERE user_id = $1`, userID)
	return err
}
