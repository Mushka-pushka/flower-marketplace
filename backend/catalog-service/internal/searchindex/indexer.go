package searchindex

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	batchSize    = 200
	pollInterval = 2 * time.Second
)

// documentsSQL must keep the same visibility rule as repository.visibleProduct.
const documentsSQL = `
	SELECT p.id::text, p.name, c.slug,
	       COALESCE(array_to_string(p.tags, ','), ''),
	       p.name || ' ' || COALESCE(p.description, '') || ' ' || COALESCE(array_to_string(p.tags, ' '), '') || ' ' || c.name,
	       p.price::float8, p.stock, COALESCE(p.rating, 0)::float8, COALESCE(p.views_count, 0), p.created_at
	FROM products p
	JOIN categories c ON c.id = p.category_id
	JOIN shops s ON s.id = p.shop_id
	WHERE p.id = ANY($1::text[]::uuid[]) AND p.is_active = true AND s.is_verified = true`

const upsertSQL = `
	INSERT INTO products_search (id, name, category_slug, tags_csv, search_text, price, stock, rating, views_count, created_at)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	ON CONFLICT (id) DO UPDATE SET
		name = EXCLUDED.name, category_slug = EXCLUDED.category_slug, tags_csv = EXCLUDED.tags_csv,
		search_text = EXCLUDED.search_text, price = EXCLUDED.price, stock = EXCLUDED.stock,
		rating = EXCLUDED.rating, views_count = EXCLUDED.views_count, created_at = EXCLUDED.created_at`

// Indexer applies the product changes queued by database triggers to the SereneDB index.
type Indexer struct {
	source *pgxpool.Pool
	index  *pgxpool.Pool
}

// NewIndexer creates an Indexer that reads from source (PostgreSQL) and writes to index (SereneDB).
func NewIndexer(source, index *pgxpool.Pool) *Indexer {
	return &Indexer{source: source, index: index}
}

// Run processes queued changes until ctx is cancelled.
func (i *Indexer) Run(ctx context.Context) {
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		for {
			n, err := i.syncBatch(ctx)
			if err != nil {
				if ctx.Err() == nil {
					slog.Warn("search index sync failed", "error", err)
				}
				break
			}
			if n < batchSize {
				break
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// syncBatch takes a batch of queued changes, rewrites the current state of those products in the
// index and removes the queue rows. The queue rows stay if anything fails, so work is retried.
func (i *Indexer) syncBatch(ctx context.Context) (int, error) {
	tx, err := i.source.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin search sync: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	rows, err := tx.Query(ctx,
		`SELECT id, product_id::text FROM search_changes ORDER BY id LIMIT $1 FOR UPDATE SKIP LOCKED`, batchSize)
	if err != nil {
		return 0, fmt.Errorf("select search changes: %w", err)
	}
	var changeIDs []int64
	var productIDs []string
	seen := map[string]struct{}{}
	for rows.Next() {
		var id int64
		var productID string
		if err := rows.Scan(&id, &productID); err != nil {
			rows.Close()
			return 0, fmt.Errorf("scan search change: %w", err)
		}
		changeIDs = append(changeIDs, id)
		if _, ok := seen[productID]; !ok {
			seen[productID] = struct{}{}
			productIDs = append(productIDs, productID)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("read search changes: %w", err)
	}
	if len(changeIDs) == 0 {
		return 0, nil
	}

	indexed, err := i.writeDocuments(ctx, tx, productIDs)
	if err != nil {
		return 0, err
	}
	for _, id := range productIDs {
		if indexed[id] {
			continue
		}
		if _, err := i.index.Exec(ctx, `DELETE FROM products_search WHERE id = $1`, id); err != nil {
			return 0, fmt.Errorf("delete from search index: %w", err)
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM search_changes WHERE id = ANY($1)`, changeIDs); err != nil {
		return 0, fmt.Errorf("delete search changes: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit search sync: %w", err)
	}
	return len(changeIDs), nil
}

// writeDocuments upserts the visible products and reports which IDs were written.
func (i *Indexer) writeDocuments(ctx context.Context, tx pgx.Tx, ids []string) (map[string]bool, error) {
	rows, err := tx.Query(ctx, documentsSQL, ids)
	if err != nil {
		return nil, fmt.Errorf("load products for indexing: %w", err)
	}
	type document struct {
		id, name, slug, tags, text string
		price, rating              float64
		stock, views               int
		createdAt                  time.Time
	}
	var docs []document
	for rows.Next() {
		var d document
		if err := rows.Scan(&d.id, &d.name, &d.slug, &d.tags, &d.text, &d.price, &d.stock, &d.rating, &d.views, &d.createdAt); err != nil {
			rows.Close()
			return nil, fmt.Errorf("scan product for indexing: %w", err)
		}
		docs = append(docs, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read products for indexing: %w", err)
	}

	written := make(map[string]bool, len(docs))
	for _, d := range docs {
		_, err := i.index.Exec(ctx, upsertSQL, d.id, d.name, d.slug, d.tags, d.text,
			d.price, d.stock, d.rating, d.views, d.createdAt.Format("2006-01-02 15:04:05"))
		if err != nil {
			return nil, fmt.Errorf("write product to search index: %w", err)
		}
		written[d.id] = true
	}
	return written, nil
}
