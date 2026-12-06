package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

const addressColumns = `id, user_id, name, address, COALESCE(entrance, ''), COALESCE(floor, ''),
	COALESCE(intercom, ''), COALESCE(comment, ''), is_default, created_at, updated_at`

// AddressRepository provides access to delivery addresses. All operations are scoped to the owner.
type AddressRepository struct {
	db *pgxpool.Pool
}

// NewAddressRepository creates a new AddressRepository.
func NewAddressRepository(db *pgxpool.Pool) *AddressRepository {
	return &AddressRepository{db: db}
}

// CreateAddress inserts an address; a default address resets the flag on the user's other addresses.
func (r *AddressRepository) CreateAddress(ctx context.Context, a *models.DeliveryAddress) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		if a.IsDefault {
			if _, err := tx.Exec(ctx, `UPDATE delivery_addresses SET is_default = false WHERE user_id = $1`, a.UserID); err != nil {
				return fmt.Errorf("reset default address: %w", err)
			}
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO delivery_addresses (id, user_id, name, address, entrance, floor, intercom, comment,
				is_default, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
			a.ID, a.UserID, a.Name, a.Address, a.Entrance, a.Floor, a.Intercom, a.Comment,
			a.IsDefault, a.CreatedAt, a.UpdatedAt)
		if err != nil {
			return fmt.Errorf("insert address: %w", err)
		}
		return nil
	})
}

// GetAddressesByUserID returns the user's addresses, the default one first.
func (r *AddressRepository) GetAddressesByUserID(ctx context.Context, userID uuid.UUID) ([]models.DeliveryAddress, error) {
	rows, err := r.db.Query(ctx,
		`SELECT `+addressColumns+` FROM delivery_addresses WHERE user_id = $1 ORDER BY is_default DESC, created_at DESC`,
		userID)
	if err != nil {
		return nil, fmt.Errorf("query addresses: %w", err)
	}
	defer rows.Close()

	addresses := make([]models.DeliveryAddress, 0)
	for rows.Next() {
		a, err := scanAddress(rows)
		if err != nil {
			return nil, fmt.Errorf("scan address: %w", err)
		}
		addresses = append(addresses, *a)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read addresses: %w", err)
	}
	return addresses, nil
}

// GetAddressByID returns the user's address or ErrAddressNotFound.
func (r *AddressRepository) GetAddressByID(ctx context.Context, userID, id uuid.UUID) (*models.DeliveryAddress, error) {
	a, err := scanAddress(r.db.QueryRow(ctx,
		`SELECT `+addressColumns+` FROM delivery_addresses WHERE id = $1 AND user_id = $2`, id, userID))
	if err != nil {
		return nil, mapNoRows(err, ErrAddressNotFound)
	}
	return a, nil
}

// UpdateAddress replaces the user's address (a.UserID must be the authenticated user).
func (r *AddressRepository) UpdateAddress(ctx context.Context, a *models.DeliveryAddress) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		if a.IsDefault {
			_, err := tx.Exec(ctx,
				`UPDATE delivery_addresses SET is_default = false WHERE user_id = $1 AND id <> $2`, a.UserID, a.ID)
			if err != nil {
				return fmt.Errorf("reset default address: %w", err)
			}
		}
		return execExpectingRow(ctx, tx, ErrAddressNotFound, `
			UPDATE delivery_addresses SET name = $1, address = $2, entrance = $3, floor = $4, intercom = $5,
				comment = $6, is_default = $7, updated_at = $8
			WHERE id = $9 AND user_id = $10`,
			a.Name, a.Address, a.Entrance, a.Floor, a.Intercom, a.Comment, a.IsDefault, a.UpdatedAt, a.ID, a.UserID)
	})
}

// DeleteAddress removes the user's address.
func (r *AddressRepository) DeleteAddress(ctx context.Context, userID, id uuid.UUID) error {
	return execExpectingRow(ctx, r.db, ErrAddressNotFound,
		`DELETE FROM delivery_addresses WHERE id = $1 AND user_id = $2`, id, userID)
}

// SetDefaultAddress makes the given address the user's only default address, atomically.
func (r *AddressRepository) SetDefaultAddress(ctx context.Context, userID, id uuid.UUID) error {
	return execExpectingRow(ctx, r.db, ErrAddressNotFound, `
		WITH target AS (SELECT id FROM delivery_addresses WHERE id = $2 AND user_id = $1)
		UPDATE delivery_addresses
		SET is_default = (id = (SELECT id FROM target)), updated_at = NOW()
		WHERE user_id = $1 AND EXISTS (SELECT 1 FROM target)`,
		userID, id)
}

func scanAddress(row rowScanner) (*models.DeliveryAddress, error) {
	var a models.DeliveryAddress
	err := row.Scan(
		&a.ID, &a.UserID, &a.Name, &a.Address, &a.Entrance, &a.Floor,
		&a.Intercom, &a.Comment, &a.IsDefault, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &a, nil
}
