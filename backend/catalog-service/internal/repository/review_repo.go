package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

// reviewAuthor builds a public author name such as "Анна И." and never falls back to the email.
const reviewAuthor = `COALESCE(NULLIF(TRIM(CONCAT(COALESCE(u.first_name, ''),
	CASE WHEN COALESCE(u.last_name, '') <> '' THEN ' ' || LEFT(u.last_name, 1) || '.' ELSE '' END)), ''), 'Покупатель')`

const reviewWithUserSelect = `
	SELECT r.id, r.product_id, r.user_id, r.order_id, r.rating, COALESCE(r.comment, ''), r.is_approved,
		r.reply, r.reply_created_at, r.reply_updated_at, r.created_at, r.updated_at,
		` + reviewAuthor + `, u.avatar_url, p.name, p.shop_id
	FROM reviews r
	JOIN users u ON u.id = r.user_id
	JOIN products p ON p.id = r.product_id`

const reviewColumns = `id, product_id, user_id, order_id, rating, COALESCE(comment, ''), is_approved,
	reply, reply_created_at, reply_updated_at, created_at, updated_at`

// ReviewRepository provides access to product reviews and seller replies.
type ReviewRepository struct {
	db *pgxpool.Pool
}

// NewReviewRepository creates a new ReviewRepository.
func NewReviewRepository(db *pgxpool.Pool) *ReviewRepository {
	return &ReviewRepository{db: db}
}

// CreateReview inserts a review. It returns ErrReviewExists if the user has already reviewed the product
// (requires the unique index on reviews (user_id, product_id)).
func (r *ReviewRepository) CreateReview(ctx context.Context, review *models.Review) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO reviews (id, product_id, user_id, order_id, rating, comment, is_approved, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)`,
		review.ID, review.ProductID, review.UserID, review.OrderID, review.Rating,
		review.Comment, review.IsApproved, review.CreatedAt, review.UpdatedAt,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrReviewExists
		}
		return fmt.Errorf("insert review: %w", err)
	}
	return nil
}

// GetReviewsByProductID returns a page of approved reviews of a product (public).
func (r *ReviewRepository) GetReviewsByProductID(ctx context.Context, productID uuid.UUID, limit, offset int) ([]models.ReviewWithUser, error) {
	return r.queryReviews(ctx,
		reviewWithUserSelect+` WHERE r.product_id = $1 AND r.is_approved = true
			ORDER BY r.created_at DESC LIMIT $2 OFFSET $3`,
		productID, limit, offset)
}

// GetReviewsByUserID returns all reviews written by the user.
func (r *ReviewRepository) GetReviewsByUserID(ctx context.Context, userID uuid.UUID) ([]models.ReviewWithUser, error) {
	return r.queryReviews(ctx,
		reviewWithUserSelect+` WHERE r.user_id = $1 ORDER BY r.created_at DESC`,
		userID)
}

// GetReviewsByShopID returns a page of reviews of the shop's products and the total count.
func (r *ReviewRepository) GetReviewsByShopID(ctx context.Context, shopID uuid.UUID, limit, offset int) ([]models.ReviewWithUser, int64, error) {
	var total int64
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*) FROM reviews r JOIN products p ON p.id = r.product_id WHERE p.shop_id = $1`,
		shopID).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count shop reviews: %w", err)
	}
	if total == 0 {
		return []models.ReviewWithUser{}, 0, nil
	}

	reviews, err := r.queryReviews(ctx,
		reviewWithUserSelect+` WHERE p.shop_id = $1 ORDER BY r.created_at DESC LIMIT $2 OFFSET $3`,
		shopID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	return reviews, total, nil
}

// GetReviewByID returns a review or ErrReviewNotFound.
func (r *ReviewRepository) GetReviewByID(ctx context.Context, id uuid.UUID) (*models.Review, error) {
	review, err := scanReview(r.db.QueryRow(ctx, `SELECT `+reviewColumns+` FROM reviews WHERE id = $1`, id))
	if err != nil {
		return nil, mapNoRows(err, ErrReviewNotFound)
	}
	return review, nil
}

// GetReviewByUserAndProduct returns the user's review of a product or ErrReviewNotFound.
func (r *ReviewRepository) GetReviewByUserAndProduct(ctx context.Context, userID, productID uuid.UUID) (*models.Review, error) {
	review, err := scanReview(r.db.QueryRow(ctx,
		`SELECT `+reviewColumns+` FROM reviews WHERE user_id = $1 AND product_id = $2`, userID, productID))
	if err != nil {
		return nil, mapNoRows(err, ErrReviewNotFound)
	}
	return review, nil
}

// GetReviewWithDetails returns a review with author and product data or ErrReviewNotFound.
func (r *ReviewRepository) GetReviewWithDetails(ctx context.Context, id uuid.UUID) (*models.ReviewWithUser, error) {
	review, err := scanReviewWithUser(r.db.QueryRow(ctx, reviewWithUserSelect+` WHERE r.id = $1`, id))
	if err != nil {
		return nil, mapNoRows(err, ErrReviewNotFound)
	}
	return review, nil
}

// UpdateReview replaces rating and comment of the user's own review and returns its product ID,
// so the caller can recalculate the product rating.
func (r *ReviewRepository) UpdateReview(ctx context.Context, id, userID uuid.UUID, rating int, comment string) (uuid.UUID, error) {
	var productID uuid.UUID
	err := r.db.QueryRow(ctx, `
		UPDATE reviews SET rating = $1, comment = $2, updated_at = NOW()
		WHERE id = $3 AND user_id = $4
		RETURNING product_id`,
		rating, comment, id, userID).Scan(&productID)
	if err != nil {
		return uuid.Nil, mapNoRows(err, ErrReviewNotFound)
	}
	return productID, nil
}

// DeleteReview removes the user's own review and returns its product ID,
// so the caller can recalculate the product rating.
func (r *ReviewRepository) DeleteReview(ctx context.Context, id, userID uuid.UUID) (uuid.UUID, error) {
	var productID uuid.UUID
	err := r.db.QueryRow(ctx,
		`DELETE FROM reviews WHERE id = $1 AND user_id = $2 RETURNING product_id`,
		id, userID).Scan(&productID)
	if err != nil {
		return uuid.Nil, mapNoRows(err, ErrReviewNotFound)
	}
	return productID, nil
}

// SetReply creates or replaces the shop's reply to a review of one of its products.
// A review of another shop's product is reported as ErrReviewNotFound.
func (r *ReviewRepository) SetReply(ctx context.Context, reviewID, shopID uuid.UUID, text string) error {
	return execExpectingRow(ctx, r.db, ErrReviewNotFound, `
		UPDATE reviews r
		SET reply = $1,
			reply_created_at = COALESCE(r.reply_created_at, NOW()),
			reply_updated_at = NOW(),
			updated_at = NOW()
		FROM products p
		WHERE r.id = $2 AND p.id = r.product_id AND p.shop_id = $3`,
		text, reviewID, shopID)
}

// DeleteReply removes the shop's reply from a review of one of its products.
func (r *ReviewRepository) DeleteReply(ctx context.Context, reviewID, shopID uuid.UUID) error {
	return execExpectingRow(ctx, r.db, ErrReviewNotFound, `
		UPDATE reviews r
		SET reply = NULL, reply_created_at = NULL, reply_updated_at = NULL, updated_at = NOW()
		FROM products p
		WHERE r.id = $1 AND p.id = r.product_id AND p.shop_id = $2`,
		reviewID, shopID)
}

func (r *ReviewRepository) queryReviews(ctx context.Context, query string, args ...any) ([]models.ReviewWithUser, error) {
	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query reviews: %w", err)
	}
	defer rows.Close()

	reviews := make([]models.ReviewWithUser, 0)
	for rows.Next() {
		review, err := scanReviewWithUser(rows)
		if err != nil {
			return nil, fmt.Errorf("scan review: %w", err)
		}
		reviews = append(reviews, *review)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read reviews: %w", err)
	}
	return reviews, nil
}

func scanReview(row rowScanner) (*models.Review, error) {
	var rv models.Review
	err := row.Scan(
		&rv.ID, &rv.ProductID, &rv.UserID, &rv.OrderID, &rv.Rating, &rv.Comment, &rv.IsApproved,
		&rv.Reply, &rv.ReplyCreatedAt, &rv.ReplyUpdatedAt, &rv.CreatedAt, &rv.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &rv, nil
}

func scanReviewWithUser(row rowScanner) (*models.ReviewWithUser, error) {
	var rv models.ReviewWithUser
	err := row.Scan(
		&rv.ID, &rv.ProductID, &rv.UserID, &rv.OrderID, &rv.Rating, &rv.Comment, &rv.IsApproved,
		&rv.Reply, &rv.ReplyCreatedAt, &rv.ReplyUpdatedAt, &rv.CreatedAt, &rv.UpdatedAt,
		&rv.UserName, &rv.UserAvatar, &rv.ProductName, &rv.ShopID,
	)
	if err != nil {
		return nil, err
	}
	return &rv, nil
}

// FindPurchaseOrder returns an order of the user that contains the product and has one of the
// given statuses. If orderID is not nil, only that order is considered.
// It returns ErrPurchaseNotFound when there is no such order.
func (r *ReviewRepository) FindPurchaseOrder(ctx context.Context, userID, productID uuid.UUID, orderID *uuid.UUID, statuses []string) (uuid.UUID, error) {
	var id uuid.UUID
	err := r.db.QueryRow(ctx, `
		SELECT o.id
		FROM orders o
		JOIN order_items oi ON oi.order_id = o.id
		WHERE o.customer_id = $1
		  AND oi.product_id = $2
		  AND o.current_status = ANY($3::text[])
		  AND ($4::uuid IS NULL OR o.id = $4::uuid)
		ORDER BY o.created_at DESC
		LIMIT 1`,
		userID, productID, statuses, orderID,
	).Scan(&id)
	if err != nil {
		return uuid.Nil, mapNoRows(err, ErrPurchaseNotFound)
	}
	return id, nil
}
