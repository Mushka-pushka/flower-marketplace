package repository

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

const categoryColumns = `c.id, c.name, c.slug, COALESCE(c.description, ''), c.parent_id,
	COALESCE(c.image_url, ''), c.sort_order, c.created_at`

// CategoryRepository provides access to product categories.
type CategoryRepository struct {
	db *pgxpool.Pool
}

// NewCategoryRepository creates a new CategoryRepository.
func NewCategoryRepository(db *pgxpool.Pool) *CategoryRepository {
	return &CategoryRepository{db: db}
}

// List returns all categories; with withCount it also counts storefront-visible products in each.
func (r *CategoryRepository) List(ctx context.Context, withCount bool) ([]models.CategoryWithCount, error) {
	query := `SELECT ` + categoryColumns + `, 0 FROM categories c ORDER BY c.sort_order, c.name`
	if withCount {
		query = `SELECT ` + categoryColumns + `, COUNT(p.id)
			FROM categories c
			LEFT JOIN products p ON p.category_id = c.id AND p.is_active = true
				AND EXISTS (SELECT 1 FROM shops s WHERE s.id = p.shop_id AND s.is_verified = true)
			GROUP BY c.id, c.name, c.slug, c.description, c.parent_id, c.image_url, c.sort_order, c.created_at
			ORDER BY c.sort_order, c.name`
	}

	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	defer rows.Close()

	categories := make([]models.CategoryWithCount, 0)
	for rows.Next() {
		var c models.CategoryWithCount
		if err := rows.Scan(
			&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID,
			&c.ImageURL, &c.SortOrder, &c.CreatedAt, &c.ProductCount,
		); err != nil {
			return nil, fmt.Errorf("scan category: %w", err)
		}
		categories = append(categories, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read categories: %w", err)
	}
	return categories, nil
}

// GetByID returns a category or ErrCategoryNotFound.
func (r *CategoryRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.Category, error) {
	return r.getOne(ctx, `WHERE c.id = $1`, id)
}

// GetBySlug returns a category or ErrCategoryNotFound.
func (r *CategoryRepository) GetBySlug(ctx context.Context, slug string) (*models.Category, error) {
	return r.getOne(ctx, `WHERE c.slug = $1`, slug)
}

// Exists tells whether a category with the given ID exists.
func (r *CategoryRepository) Exists(ctx context.Context, id uuid.UUID) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM categories WHERE id = $1)`, id).Scan(&exists)
	return exists, err
}

// Create inserts a category. It returns ErrCategorySlugExists for a duplicate slug.
func (r *CategoryRepository) Create(ctx context.Context, c *models.Category) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO categories (id, name, slug, description, parent_id, image_url, sort_order, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		c.ID, c.Name, c.Slug, c.Description, c.ParentID, c.ImageURL, c.SortOrder, c.CreatedAt)
	if isUniqueViolation(err) {
		return ErrCategorySlugExists
	}
	return err
}

// Update replaces the editable fields of a category.
func (r *CategoryRepository) Update(ctx context.Context, c *models.Category) error {
	err := execExpectingRow(ctx, r.db, ErrCategoryNotFound, `
		UPDATE categories SET name = $1, slug = $2, description = $3, parent_id = $4,
			image_url = $5, sort_order = $6
		WHERE id = $7`,
		c.Name, c.Slug, c.Description, c.ParentID, c.ImageURL, c.SortOrder, c.ID)
	if isUniqueViolation(err) {
		return ErrCategorySlugExists
	}
	return err
}

// Delete removes a category that has neither products nor subcategories.
func (r *CategoryRepository) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `
		DELETE FROM categories c
		WHERE c.id = $1
		  AND NOT EXISTS (SELECT 1 FROM products p WHERE p.category_id = c.id)
		  AND NOT EXISTS (SELECT 1 FROM categories ch WHERE ch.parent_id = c.id)`, id)
	if err != nil {
		return fmt.Errorf("delete category: %w", err)
	}
	if tag.RowsAffected() > 0 {
		return nil
	}

	// Nothing was deleted: find out why.
	var exists, hasProducts, hasChildren bool
	err = r.db.QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM categories WHERE id = $1),
		       EXISTS(SELECT 1 FROM products WHERE category_id = $1),
		       EXISTS(SELECT 1 FROM categories WHERE parent_id = $1)`, id,
	).Scan(&exists, &hasProducts, &hasChildren)
	if err != nil {
		return fmt.Errorf("diagnose category delete: %w", err)
	}
	switch {
	case !exists:
		return ErrCategoryNotFound
	case hasProducts:
		return ErrCategoryHasProducts
	case hasChildren:
		return ErrCategoryHasChildren
	default:
		return ErrCategoryNotFound
	}
}

func (r *CategoryRepository) getOne(ctx context.Context, where string, arg any) (*models.Category, error) {
	var c models.Category
	err := r.db.QueryRow(ctx, `SELECT `+categoryColumns+` FROM categories c `+where, arg).Scan(
		&c.ID, &c.Name, &c.Slug, &c.Description, &c.ParentID, &c.ImageURL, &c.SortOrder, &c.CreatedAt)
	if err != nil {
		return nil, mapNoRows(err, ErrCategoryNotFound)
	}
	return &c, nil
}
