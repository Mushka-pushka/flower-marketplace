package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

// productSelect selects a product with its shop name and photos (main photo first).
const productSelect = `
	SELECT p.id, p.shop_id, p.category_id, p.name, p.slug, COALESCE(p.description, ''), p.price, p.old_price,
		p.stock, COALESCE(p.unit, ''), COALESCE(p.packaging, ''), p.tags, p.is_active, p.is_featured,
		COALESCE(p.rating, 0), COALESCE(p.views_count, 0), p.created_at, p.updated_at,
		COALESCE(s.name, ''),
		ARRAY(SELECT pi.image_url FROM product_images pi
			WHERE pi.product_id = p.id ORDER BY pi.is_main DESC, pi.sort_order)
	FROM products p
	LEFT JOIN shops s ON s.id = p.shop_id`

// visibleProduct is the condition for products shown on the storefront.
const visibleProduct = `p.is_active = true AND s.is_verified = true`

// ProductRepository provides access to products, their photos and stock.
type ProductRepository struct {
	db *pgxpool.Pool
}

// NewProductRepository creates a new ProductRepository.
func NewProductRepository(db *pgxpool.Pool) *ProductRepository {
	return &ProductRepository{db: db}
}

// CreateProduct inserts a product together with its photos in one transaction.
func (r *ProductRepository) CreateProduct(ctx context.Context, product *models.Product, images []models.ProductImage) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO products (id, shop_id, category_id, name, slug, description, price, old_price,
				stock, unit, packaging, tags, is_active, is_featured, rating, views_count, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)`,
			product.ID, product.ShopID, product.CategoryID, product.Name, product.Slug, product.Description,
			product.Price, product.OldPrice, product.Stock, product.Unit, product.Packaging,
			tagsOrEmpty(product.Tags), product.IsActive, product.IsFeatured, product.Rating,
			product.ViewsCount, product.CreatedAt, product.UpdatedAt,
		)
		if err != nil {
			if isUniqueViolation(err) {
				return ErrSlugExists
			}
			return fmt.Errorf("insert product: %w", err)
		}
		return insertProductImages(ctx, tx, images)
	})
}

// GetProductByID returns a product regardless of its visibility (for owners and internal use).
func (r *ProductRepository) GetProductByID(ctx context.Context, id uuid.UUID) (*models.Product, error) {
	p, err := scanProduct(r.db.QueryRow(ctx, productSelect+` WHERE p.id = $1`, id))
	if err != nil {
		return nil, mapNoRows(err, ErrProductNotFound)
	}
	return p, nil
}

// GetPublicProductByID returns a product only if it is visible on the storefront.
func (r *ProductRepository) GetPublicProductByID(ctx context.Context, id uuid.UUID) (*models.Product, error) {
	p, err := scanProduct(r.db.QueryRow(ctx, productSelect+` WHERE p.id = $1 AND `+visibleProduct, id))
	if err != nil {
		return nil, mapNoRows(err, ErrProductNotFound)
	}
	return p, nil
}

// GetPublicProductBySlug returns a storefront-visible product by its slug.
func (r *ProductRepository) GetPublicProductBySlug(ctx context.Context, slug string) (*models.Product, error) {
	p, err := scanProduct(r.db.QueryRow(ctx, productSelect+` WHERE p.slug = $1 AND `+visibleProduct, slug))
	if err != nil {
		return nil, mapNoRows(err, ErrProductNotFound)
	}
	return p, nil
}

// GetProductsByShopID returns all products of a shop, including inactive ones.
func (r *ProductRepository) GetProductsByShopID(ctx context.Context, shopID uuid.UUID) ([]models.Product, error) {
	rows, err := r.db.Query(ctx, productSelect+` WHERE p.shop_id = $1 ORDER BY p.created_at DESC`, shopID)
	if err != nil {
		return nil, fmt.Errorf("query shop products: %w", err)
	}
	return collectProducts(rows)
}

// UpdateProduct stores the changed fields of a product. Ownership must be checked by the caller.
func (r *ProductRepository) UpdateProduct(ctx context.Context, product *models.Product) error {
	err := execExpectingRow(ctx, r.db, ErrProductNotFound, `
		UPDATE products SET
			name = $1, slug = $2, description = $3, price = $4, old_price = $5, stock = $6,
			unit = $7, packaging = $8, tags = $9, is_active = $10, is_featured = $11,
			category_id = $12, updated_at = $13
		WHERE id = $14`,
		product.Name, product.Slug, product.Description, product.Price, product.OldPrice, product.Stock,
		product.Unit, product.Packaging, tagsOrEmpty(product.Tags), product.IsActive, product.IsFeatured,
		product.CategoryID, product.UpdatedAt, product.ID,
	)
	if isUniqueViolation(err) {
		return ErrSlugExists
	}
	return err
}

// DeleteProduct hides a product (soft delete).
func (r *ProductRepository) DeleteProduct(ctx context.Context, id uuid.UUID) error {
	return execExpectingRow(ctx, r.db, ErrProductNotFound,
		`UPDATE products SET is_active = false, updated_at = NOW() WHERE id = $1`, id)
}

// IncrementViews increases the view counter of a product.
func (r *ProductRepository) IncrementViews(ctx context.Context, id uuid.UUID) error {
	_, err := r.db.Exec(ctx, `UPDATE products SET views_count = views_count + 1 WHERE id = $1`, id)
	return err
}

// ReplaceProductImages replaces all photos of a product in one transaction.
func (r *ProductRepository) ReplaceProductImages(ctx context.Context, productID uuid.UUID, images []models.ProductImage) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM product_images WHERE product_id = $1`, productID); err != nil {
			return fmt.Errorf("delete product images: %w", err)
		}
		return insertProductImages(ctx, tx, images)
	})
}

// RecalculateRating sets the product rating to the average of its approved reviews.
func (r *ProductRepository) RecalculateRating(ctx context.Context, productID uuid.UUID) error {
	_, err := r.db.Exec(ctx, `
		UPDATE products SET rating = COALESCE(
			(SELECT ROUND(AVG(r.rating)::numeric, 2) FROM reviews r
			 WHERE r.product_id = $1 AND r.is_approved = true), 0)
		WHERE id = $1`, productID)
	return err
}

// ReserveStock atomically takes the quantities from stock of storefront-visible products and returns
// the reserved lines with their current prices. It returns ErrProductNotFound or ErrInsufficientStock
// (wrapped with the product ID) and changes nothing if any item cannot be reserved.
func (r *ProductRepository) ReserveStock(ctx context.Context, items []models.StockItem) ([]models.ReservedItem, error) {
	reserved := make([]models.ReservedItem, 0, len(items))

	err := withTx(ctx, r.db, func(tx pgx.Tx) error {
		for _, item := range sortedStockItems(items) {
			line := models.ReservedItem{Quantity: item.Quantity}
			err := tx.QueryRow(ctx, `
				UPDATE products p
				SET stock = p.stock - $1, updated_at = NOW()
				FROM shops s
				WHERE p.id = $2 AND s.id = p.shop_id
				  AND p.is_active = true AND s.is_verified = true AND p.stock >= $1
				RETURNING p.id, p.shop_id, p.name, COALESCE(p.packaging, ''), p.price`,
				item.Quantity, item.ProductID,
			).Scan(&line.ProductID, &line.ShopID, &line.Name, &line.Packaging, &line.Price)
			if err == nil {
				reserved = append(reserved, line)
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("reserve stock: %w", err)
			}

			var visible bool
			err = tx.QueryRow(ctx, `
				SELECT EXISTS(SELECT 1 FROM products p JOIN shops s ON s.id = p.shop_id
				              WHERE p.id = $1 AND p.is_active = true AND s.is_verified = true)`,
				item.ProductID).Scan(&visible)
			if err != nil {
				return fmt.Errorf("check product: %w", err)
			}
			if !visible {
				return fmt.Errorf("%w: %s", ErrProductNotFound, item.ProductID)
			}
			return fmt.Errorf("%w: %s", ErrInsufficientStock, item.ProductID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reserved, nil
}

// RestoreStock returns reserved quantities to stock (cancelled or failed orders).
func (r *ProductRepository) RestoreStock(ctx context.Context, items []models.StockItem) error {
	return withTx(ctx, r.db, func(tx pgx.Tx) error {
		for _, item := range sortedStockItems(items) {
			err := execExpectingRow(ctx, tx, ErrProductNotFound,
				`UPDATE products SET stock = stock + $1, updated_at = NOW() WHERE id = $2`,
				item.Quantity, item.ProductID)
			if errors.Is(err, ErrProductNotFound) {
				return fmt.Errorf("%w: %s", err, item.ProductID)
			}
			if err != nil {
				return fmt.Errorf("restore stock: %w", err)
			}
		}
		return nil
	})
}

// sortedStockItems returns a copy ordered by product ID. A stable lock order prevents
// deadlocks between concurrent orders.
func sortedStockItems(items []models.StockItem) []models.StockItem {
	sorted := slices.Clone(items)
	slices.SortFunc(sorted, func(a, b models.StockItem) int {
		return bytes.Compare(a.ProductID[:], b.ProductID[:])
	})
	return sorted
}

// SearchProducts searches storefront-visible products and returns the page with the total count.
// The list and the count always use the same conditions.
func (r *ProductRepository) SearchProducts(ctx context.Context, req *models.SearchRequest) ([]models.Product, int64, error) {
	var b queryBuilder
	b.where(visibleProduct)

	if req.Query != "" {
		pattern := b.arg("%" + escapeLike(req.Query) + "%")
		b.where(fmt.Sprintf(`(
			p.name ILIKE %[1]s OR p.description ILIKE %[1]s
			OR EXISTS (SELECT 1 FROM unnest(p.tags) t WHERE t ILIKE %[1]s)
			OR EXISTS (SELECT 1 FROM categories c WHERE c.id = p.category_id AND c.name ILIKE %[1]s))`, pattern))
	}
	if req.Category != "" {
		b.where("p.category_id IN (SELECT id FROM categories WHERE slug = " + b.arg(req.Category) + ")")
	}
	if req.City != "" {
		b.where("LOWER(BTRIM(s.city)) = " + b.arg(req.City))
	}
	if len(req.Tags) > 0 {
		b.where("EXISTS (SELECT 1 FROM unnest(p.tags) t WHERE LOWER(t) = ANY(" + b.arg(lowerAll(req.Tags)) + "::text[]))")
	}
	if req.MinPrice != nil {
		b.where("p.price >= " + b.arg(*req.MinPrice))
	}
	if req.MaxPrice != nil {
		b.where("p.price <= " + b.arg(*req.MaxPrice))
	}
	where := b.whereClause()

	var total int64
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM products p LEFT JOIN shops s ON s.id = p.shop_id`+where, b.args...).Scan(&total)
	if err != nil {
		return nil, 0, fmt.Errorf("count products: %w", err)
	}
	if total == 0 {
		return []models.Product{}, 0, nil
	}

	order := ` ORDER BY p.rating DESC, p.views_count DESC, p.id`
	switch req.SortBy {
	case models.SortPriceAsc:
		order = ` ORDER BY p.price ASC, p.id`
	case models.SortPriceDesc:
		order = ` ORDER BY p.price DESC, p.id`
	case models.SortRating:
		order = ` ORDER BY p.rating DESC, p.id`
	case models.SortNewest:
		order = ` ORDER BY p.created_at DESC, p.id`
	case models.SortRelevance:
		if req.Query != "" {
			order = fmt.Sprintf(` ORDER BY ts_rank(
				to_tsvector('russian', p.name || ' ' || COALESCE(p.description, '')),
				plainto_tsquery('russian', %s)) DESC, p.rating DESC, p.id`, b.arg(req.Query))
		}
	}

	paging := " LIMIT " + b.arg(req.Limit) + " OFFSET " + b.arg(req.Offset)
	rows, err := r.db.Query(ctx, productSelect+where+order+paging, b.args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search products: %w", err)
	}
	products, err := collectProducts(rows)
	if err != nil {
		return nil, 0, err
	}
	return products, total, nil
}

// GetShopIDBySellerID returns the shop of a seller or ErrShopNotFound.
func (r *ProductRepository) GetShopIDBySellerID(ctx context.Context, sellerID uuid.UUID) (uuid.UUID, error) {
	var shopID uuid.UUID
	err := r.db.QueryRow(ctx, `SELECT id FROM shops WHERE seller_id = $1`, sellerID).Scan(&shopID)
	if err != nil {
		return uuid.Nil, mapNoRows(err, ErrShopNotFound)
	}
	return shopID, nil
}

func scanProduct(row rowScanner) (*models.Product, error) {
	var p models.Product
	err := row.Scan(
		&p.ID, &p.ShopID, &p.CategoryID, &p.Name, &p.Slug, &p.Description, &p.Price, &p.OldPrice,
		&p.Stock, &p.Unit, &p.Packaging, &p.Tags, &p.IsActive, &p.IsFeatured, &p.Rating, &p.ViewsCount,
		&p.CreatedAt, &p.UpdatedAt, &p.ShopName, &p.Images,
	)
	if err != nil {
		return nil, err
	}
	if p.Tags == nil {
		p.Tags = []string{}
	}
	return &p, nil
}

func collectProducts(rows pgx.Rows) ([]models.Product, error) {
	defer rows.Close()

	products := make([]models.Product, 0)
	for rows.Next() {
		p, err := scanProduct(rows)
		if err != nil {
			return nil, fmt.Errorf("scan product: %w", err)
		}
		products = append(products, *p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read products: %w", err)
	}
	return products, nil
}

func insertProductImages(ctx context.Context, db execer, images []models.ProductImage) error {
	for _, img := range images {
		_, err := db.Exec(ctx, `
			INSERT INTO product_images (id, product_id, image_url, is_main, sort_order, created_at)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			img.ID, img.ProductID, img.ImageURL, img.IsMain, img.SortOrder, img.CreatedAt)
		if err != nil {
			return fmt.Errorf("insert product image: %w", err)
		}
	}
	return nil
}

func tagsOrEmpty(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

func lowerAll(values []string) []string {
	result := make([]string, len(values))
	for i, v := range values {
		result[i] = strings.ToLower(v)
	}
	return result
}

// GetVisibleProductsByIDs returns storefront-visible products in the order of ids.
func (r *ProductRepository) GetVisibleProductsByIDs(ctx context.Context, ids []uuid.UUID) ([]models.Product, error) {
	if len(ids) == 0 {
		return []models.Product{}, nil
	}
	raw := make([]string, len(ids))
	position := make(map[uuid.UUID]int, len(ids))
	for i, id := range ids {
		raw[i] = id.String()
		position[id] = i
	}
	rows, err := r.db.Query(ctx, productSelect+` WHERE p.id = ANY($1::text[]::uuid[]) AND `+visibleProduct, raw)
	if err != nil {
		return nil, fmt.Errorf("query products by ids: %w", err)
	}
	products, err := collectProducts(rows)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(products, func(a, b models.Product) int { return position[a.ID] - position[b.ID] })
	return products, nil
}

// ListCities returns the cities of verified shops that have storefront products.
func (r *ProductRepository) ListCities(ctx context.Context) ([]models.City, error) {
	rows, err := r.db.Query(ctx, `
		SELECT MIN(BTRIM(s.city)), COUNT(*)
		FROM products p JOIN shops s ON s.id = p.shop_id
		WHERE `+visibleProduct+` AND BTRIM(COALESCE(s.city, '')) <> ''
		GROUP BY LOWER(BTRIM(s.city))
		ORDER BY COUNT(*) DESC, MIN(BTRIM(s.city))`)
	if err != nil {
		return nil, fmt.Errorf("query cities: %w", err)
	}
	defer rows.Close()

	cities := make([]models.City, 0)
	for rows.Next() {
		var c models.City
		if err := rows.Scan(&c.Name, &c.ProductsCount); err != nil {
			return nil, fmt.Errorf("scan city: %w", err)
		}
		cities = append(cities, c)
	}
	return cities, rows.Err()
}
