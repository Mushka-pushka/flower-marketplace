package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

// FavoriteRepository provides access to users' favorite products.
type FavoriteRepository struct {
	db *pgxpool.Pool
}

// NewFavoriteRepository creates a new FavoriteRepository.
func NewFavoriteRepository(db *pgxpool.Pool) *FavoriteRepository {
	return &FavoriteRepository{db: db}
}

// AddFavorite marks a product as favorite. It is idempotent.
// It returns ErrProductNotFound when the product does not exist.
// Requires the unique index on favorites (user_id, product_id).
func (r *FavoriteRepository) AddFavorite(ctx context.Context, userID, productID uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `
		INSERT INTO favorites (id, user_id, product_id, created_at)
		SELECT $1::uuid, $2::uuid, p.id, NOW() FROM products p WHERE p.id = $3
		ON CONFLICT (user_id, product_id) DO NOTHING`,
		uuid.New(), userID, productID)
	if err != nil {
		return fmt.Errorf("add favorite: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	// Either the favorite already exists or the product does not.
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM products WHERE id = $1)`, productID).Scan(&exists); err != nil {
		return fmt.Errorf("check product: %w", err)
	}
	if !exists {
		return ErrProductNotFound
	}
	return nil
}

// GetFavoritesByUserID returns the user's favorites with product data.
func (r *FavoriteRepository) GetFavoritesByUserID(ctx context.Context, userID uuid.UUID) ([]models.FavoriteWithProduct, error) {
	rows, err := r.db.Query(ctx, `
		SELECT f.id, f.user_id, f.product_id, f.created_at,
			p.name, p.price, p.slug,
			COALESCE((SELECT image_url FROM product_images
				WHERE product_id = p.id ORDER BY is_main DESC, sort_order LIMIT 1), '')
		FROM favorites f
		JOIN products p ON p.id = f.product_id
		WHERE f.user_id = $1
		ORDER BY f.created_at DESC`, userID)
	if err != nil {
		return nil, fmt.Errorf("query favorites: %w", err)
	}
	defer rows.Close()

	items := make([]models.FavoriteWithProduct, 0)
	for rows.Next() {
		var item models.FavoriteWithProduct
		if err := rows.Scan(
			&item.ID, &item.UserID, &item.ProductID, &item.CreatedAt,
			&item.ProductName, &item.ProductPrice, &item.ProductSlug, &item.ProductImage,
		); err != nil {
			return nil, fmt.Errorf("scan favorite: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read favorites: %w", err)
	}
	return items, nil
}

// RemoveFavorite removes a product from favorites. Removing a missing favorite is not an error.
func (r *FavoriteRepository) RemoveFavorite(ctx context.Context, userID, productID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `DELETE FROM favorites WHERE user_id = $1 AND product_id = $2`, userID, productID)
	return err
}

// IsFavorite tells whether the product is in the user's favorites.
func (r *FavoriteRepository) IsFavorite(ctx context.Context, userID, productID uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM favorites WHERE user_id = $1 AND product_id = $2)`,
		userID, productID).Scan(&exists)
	return exists, err
}
