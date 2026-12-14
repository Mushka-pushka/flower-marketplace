package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
)

const userDetailsSelect = `
	SELECT u.id, u.email, COALESCE(u.phone, ''), COALESCE(u.first_name, ''), COALESCE(u.last_name, ''),
		u.role, u.is_active, u.created_at, u.updated_at,
		s.id, COALESCE(s.name, ''), COALESCE(s.is_verified, false), COALESCE(s.rating, 0)
	FROM users u
	LEFT JOIN shops s ON s.seller_id = u.id`

// AdminRepository provides access to data used by administrators and shop owners.
type AdminRepository struct {
	db *pgxpool.Pool
}

// NewAdminRepository creates a new AdminRepository.
func NewAdminRepository(db *pgxpool.Pool) *AdminRepository {
	return &AdminRepository{db: db}
}

// GetSellersWithShops returns sellers with their shops; verified filters by status when not nil.
func (r *AdminRepository) GetSellersWithShops(ctx context.Context, verified *bool) ([]models.SellerWithUser, error) {
	query := `
		SELECT s.id, s.name, COALESCE(s.description, ''), COALESCE(s.is_verified, false), COALESCE(s.rating, 0),
			u.id, u.email, COALESCE(u.phone, ''), COALESCE(u.first_name, ''), COALESCE(u.last_name, ''),
			COALESCE(u.is_active, true), u.created_at
		FROM shops s
		JOIN users u ON u.id = s.seller_id
		WHERE u.role = 'seller'`

	args := []any{}
	if verified != nil {
		query += ` AND COALESCE(s.is_verified, false) = $1`
		args = append(args, *verified)
	}
	query += ` ORDER BY s.created_at DESC`

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query sellers: %w", err)
	}
	defer rows.Close()

	sellers := make([]models.SellerWithUser, 0)
	for rows.Next() {
		var s models.SellerWithUser
		if err := rows.Scan(
			&s.ShopID, &s.ShopName, &s.ShopDesc, &s.IsVerified, &s.Rating,
			&s.UserID, &s.Email, &s.Phone, &s.FirstName, &s.LastName, &s.IsActive, &s.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan seller: %w", err)
		}
		sellers = append(sellers, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read sellers: %w", err)
	}
	return sellers, nil
}

// VerifyShop sets the verification flag of a shop.
func (r *AdminRepository) VerifyShop(ctx context.Context, shopID uuid.UUID, verified bool) error {
	return execExpectingRow(ctx, r.db, ErrShopNotFound,
		`UPDATE shops SET is_verified = $1, updated_at = NOW() WHERE id = $2`,
		verified, shopID,
	)
}

// RequestShopVerification marks the shop as waiting for verification.
// The schema has no separate "pending" state, so the flag is reset to false.
func (r *AdminRepository) RequestShopVerification(ctx context.Context, shopID uuid.UUID) error {
	return execExpectingRow(ctx, r.db, ErrShopNotFound,
		`UPDATE shops SET is_verified = false, updated_at = NOW() WHERE id = $1`,
		shopID,
	)
}

// UpdateUserStatus activates or deactivates a user.
func (r *AdminRepository) UpdateUserStatus(ctx context.Context, userID uuid.UUID, isActive bool) error {
	return execExpectingRow(ctx, r.db, ErrUserNotFound,
		`UPDATE users SET is_active = $1, updated_at = NOW() WHERE id = $2`,
		isActive, userID,
	)
}

// GetUsersList returns a page of users filtered by role and activity.
func (r *AdminRepository) GetUsersList(ctx context.Context, role string, isActive *bool, limit, offset int) ([]models.User, error) {
	var b whereBuilder
	if role != "" {
		b.add("u.role = $%d", role)
	}
	if isActive != nil {
		b.add("u.is_active = $%d", *isActive)
	}
	paging, args := b.pagination(limit, offset)

	query := `
		SELECT u.id, u.email, COALESCE(u.phone, ''), COALESCE(u.first_name, ''), COALESCE(u.last_name, ''),
			u.role, u.is_active, u.avatar_url, u.shop_id, u.created_at, u.updated_at
		FROM users u` + b.sql() + ` ORDER BY u.created_at DESC` + paging

	rows, err := r.db.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]models.User, 0)
	for rows.Next() {
		var u models.User
		if err := rows.Scan(
			&u.ID, &u.Email, &u.Phone, &u.FirstName, &u.LastName,
			&u.Role, &u.IsActive, &u.AvatarURL, &u.ShopID, &u.CreatedAt, &u.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read users: %w", err)
	}
	return users, nil
}

// GetUsersListWithFilters returns a page of users with search support and the total count.
func (r *AdminRepository) GetUsersListWithFilters(ctx context.Context, req *models.UsersListRequest) ([]models.UserDetails, int64, error) {
	var b whereBuilder
	if req.Role != "" {
		b.add("u.role = $%d", req.Role)
	}
	if req.Search != "" {
		b.add(
			"(u.email ILIKE $%[1]d OR u.first_name ILIKE $%[1]d OR u.last_name ILIKE $%[1]d)",
			"%"+escapeLike(req.Search)+"%",
		)
	}
	if req.IsActive != nil {
		b.add("u.is_active = $%d", *req.IsActive)
	}

	var total int64
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users u`+b.sql(), b.args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}
	if total == 0 {
		return []models.UserDetails{}, 0, nil
	}

	paging, args := b.pagination(req.Limit, req.Offset)
	rows, err := r.db.Query(ctx, userDetailsSelect+b.sql()+` ORDER BY u.created_at DESC`+paging, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("query users: %w", err)
	}
	defer rows.Close()

	users := make([]models.UserDetails, 0)
	for rows.Next() {
		u, err := scanUserDetails(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan user: %w", err)
		}
		users = append(users, *u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read users: %w", err)
	}
	return users, total, nil
}

// GetUserByIDForAdmin returns detailed information about a user or ErrUserNotFound.
func (r *AdminRepository) GetUserByIDForAdmin(ctx context.Context, userID uuid.UUID) (*models.UserDetails, error) {
	row := r.db.QueryRow(ctx, userDetailsSelect+` WHERE u.id = $1`, userID)
	u, err := scanUserDetails(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return u, nil
}

// GetShopByID returns a shop or ErrShopNotFound.
func (r *AdminRepository) GetShopByID(ctx context.Context, shopID uuid.UUID) (*models.Shop, error) {
	var shop models.Shop
	err := r.db.QueryRow(ctx, `
		SELECT id, name, COALESCE(description, ''), COALESCE(city, ''), seller_id,
		       COALESCE(is_verified, false), COALESCE(rating, 0), created_at, updated_at
		FROM shops WHERE id = $1`, shopID,
	).Scan(
		&shop.ID, &shop.Name, &shop.Description, &shop.City, &shop.SellerID, &shop.IsVerified,
		&shop.Rating, &shop.CreatedAt, &shop.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrShopNotFound
		}
		return nil, err
	}
	return &shop, nil
}

// UpdateShopDetails renames a shop and, when city is not nil, sets its city (an empty city clears it).
func (r *AdminRepository) UpdateShopDetails(ctx context.Context, shopID uuid.UUID, name string, city *string) error {
	setCity, cityValue := city != nil, ""
	if setCity {
		cityValue = *city
	}
	return execExpectingRow(ctx, r.db, ErrShopNotFound, `
		UPDATE shops
		SET name = $1,
		    city = CASE WHEN $2::boolean THEN NULLIF($3::text, '') ELSE city END,
		    updated_at = NOW()
		WHERE id = $4`,
		name, setCity, cityValue, shopID,
	)
}

// GetShopIDBySellerID returns the shop ID of a seller or ErrShopNotFound.
func (r *AdminRepository) GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error) {
	var shopID uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM shops WHERE seller_id = $1`, sellerID).Scan(&shopID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, ErrShopNotFound
		}
		return uuid.Nil, err
	}
	return shopID, nil
}

func scanUserDetails(row rowScanner) (*models.UserDetails, error) {
	var (
		u            models.UserDetails
		shopID       *uuid.UUID
		shopName     string
		shopVerified bool
		shopRating   float64
	)
	err := row.Scan(
		&u.ID, &u.Email, &u.Phone, &u.FirstName, &u.LastName,
		&u.Role, &u.IsActive, &u.CreatedAt, &u.UpdatedAt,
		&shopID, &shopName, &shopVerified, &shopRating,
	)
	if err != nil {
		return nil, err
	}
	if shopID != nil {
		u.Shop = &models.ShopInfo{ID: *shopID, Name: shopName, IsVerified: shopVerified, Rating: shopRating}
	}
	return &u, nil
}
