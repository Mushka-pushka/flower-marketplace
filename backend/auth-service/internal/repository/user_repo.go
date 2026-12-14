package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/models"
)

const userColumns = `id, email, COALESCE(phone, ''), password_hash, COALESCE(first_name, ''),
	COALESCE(last_name, ''), role, is_active, avatar_url, shop_id, created_at, updated_at`

// UserRepository provides access to users and their shops.
type UserRepository struct {
	db *pgxpool.Pool
}

// NewUserRepository creates a new UserRepository.
func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{db: db}
}

// Create inserts a new user. It returns ErrEmailExists when the email is already taken.
func (r *UserRepository) Create(ctx context.Context, user *models.User) error {
	return insertUser(ctx, r.db, user)
}

// CreateSellerWithShop atomically creates a seller, their shop and links them.
func (r *UserRepository) CreateSellerWithShop(ctx context.Context, user *models.User, shopName, city string) (uuid.UUID, error) {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return uuid.Nil, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }() // no-op after a successful commit

	if err := insertUser(ctx, tx, user); err != nil {
		return uuid.Nil, err
	}

	shopID := uuid.New()
	_, err = tx.Exec(ctx, `
		INSERT INTO shops (id, seller_id, name, city, is_verified, rating, created_at, updated_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), false, 0, NOW(), NOW())`,
		shopID, user.ID, shopName, city,
	)
	if err != nil {
		return uuid.Nil, fmt.Errorf("insert shop: %w", err)
	}

	if _, err := tx.Exec(ctx, `UPDATE users SET shop_id = $1 WHERE id = $2`, shopID, user.ID); err != nil {
		return uuid.Nil, fmt.Errorf("link shop to user: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("commit transaction: %w", err)
	}
	return shopID, nil
}

// GetByEmail returns a user by email or ErrUserNotFound.
func (r *UserRepository) GetByEmail(ctx context.Context, email string) (*models.User, error) {
	row := r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE email = $1`, email)
	return scanUser(row)
}

// GetByID returns a user by ID or ErrUserNotFound.
func (r *UserRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.User, error) {
	row := r.db.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
	return scanUser(row)
}

// UpdateProfile updates name and phone of the user.
func (r *UserRepository) UpdateProfile(ctx context.Context, user *models.User) error {
	err := execExpectingRow(ctx, r.db, ErrUserNotFound,
		`UPDATE users SET first_name = $1, last_name = $2, phone = $3, updated_at = $4 WHERE id = $5`,
		user.FirstName, user.LastName, nullIfEmpty(user.Phone), user.UpdatedAt, user.ID,
	)
	if pgErrorCode(err) == pgUniqueViolation {
		return ErrPhoneExists
	}
	return err
}

// UpdatePassword stores a new password hash.
func (r *UserRepository) UpdatePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	return execExpectingRow(ctx, r.db, ErrUserNotFound,
		`UPDATE users SET password_hash = $1, updated_at = NOW() WHERE id = $2`,
		passwordHash, userID,
	)
}

// UpdateAvatar stores the avatar URL of the user.
func (r *UserRepository) UpdateAvatar(ctx context.Context, userID uuid.UUID, avatarURL *string) error {
	return execExpectingRow(ctx, r.db, ErrUserNotFound,
		`UPDATE users SET avatar_url = $1, updated_at = NOW() WHERE id = $2`,
		avatarURL, userID,
	)
}

func insertUser(ctx context.Context, db execer, user *models.User) error {
	_, err := db.Exec(ctx, `
		INSERT INTO users (id, email, phone, password_hash, first_name, last_name, role, is_active,
			avatar_url, shop_id, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		user.ID, user.Email, nullIfEmpty(user.Phone), user.PasswordHash, user.FirstName, user.LastName,
		user.Role, user.IsActive, user.AvatarURL, user.ShopID, user.CreatedAt, user.UpdatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == pgUniqueViolation {
			if pgErr.ConstraintName == "users_phone_key" {
				return ErrPhoneExists
			}
			return ErrEmailExists
		}
		return fmt.Errorf("insert user: %w", err)
	}
	return nil
}

func scanUser(row rowScanner) (*models.User, error) {
	var u models.User
	err := row.Scan(
		&u.ID, &u.Email, &u.Phone, &u.PasswordHash, &u.FirstName, &u.LastName,
		&u.Role, &u.IsActive, &u.AvatarURL, &u.ShopID, &u.CreatedAt, &u.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrUserNotFound
		}
		return nil, err
	}
	return &u, nil
}

// nullIfEmpty stores empty strings as NULL, because users.phone is UNIQUE.
func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
