package searchindex

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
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
	       p.price::float8, p.stock, COALESCE(p.rating, 0)::float8, COALESCE(p.views_count, 0), p.created_at,
	       COALESCE(BTRIM(s.city), '')
	FROM products p
	JOIN categories c ON c.id = p.category_id
	JOIN shops s ON s.id = p.shop_id
	WHERE p.id = ANY($1::text[]::uuid[]) AND p.is_active = true AND s.is_verified = true`

const upsertAssignments = `
		name = EXCLUDED.name, category_slug = EXCLUDED.category_slug, tags_csv = EXCLUDED.tags_csv,
		search_text = EXCLUDED.search_text, price = EXCLUDED.price, stock = EXCLUDED.stock,
		rating = EXCLUDED.rating, views_count = EXCLUDED.views_count, created_at = EXCLUDED.created_at,
		city = EXCLUDED.city`

// upsertLightSQL leaves the stored vector untouched.
const upsertLightSQL = `
	INSERT INTO products_search (id, name, category_slug, tags_csv, search_text, price, stock, rating, views_count, created_at, city)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	ON CONFLICT (id) DO UPDATE SET` + upsertAssignments

// upsertVectorSQL has one %s for the vector literal.
const upsertVectorSQL = `
	INSERT INTO products_search (id, name, category_slug, tags_csv, search_text, price, stock, rating, views_count, created_at, city, emb)
	VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, %s)
	ON CONFLICT (id) DO UPDATE SET` + upsertAssignments + `, emb = EXCLUDED.emb`

type document struct {
	id, name, slug, tags, text, city string
	price, rating                    float64
	stock, views                     int
	createdAt                        time.Time
}

// Indexer applies the product changes queued by database triggers to the SereneDB index.
type Indexer struct {
	source   *pgxpool.Pool
	index    *pgxpool.Pool
	embedder *Embedder // nil: the index is written without vectors
	onSync   func(context.Context)
}

// OnSync registers a function called after each batch has been written to the index.
func (i *Indexer) OnSync(fn func(context.Context)) *Indexer {
	i.onSync = fn
	return i
}

// publish makes the written rows searchable at once and then notifies the listener,
// so cached results are dropped only after the index already holds the new data.
func (i *Indexer) publish(ctx context.Context) {
	if _, err := i.index.Exec(ctx, `VACUUM (REFRESH_TABLE) products_search`); err != nil {
		slog.Warn("refresh search index failed", "error", err)
	}
	if i.onSync != nil {
		i.onSync(ctx)
	}
}

// NewIndexer creates an Indexer that reads from source (PostgreSQL) and writes to index (SereneDB).
func NewIndexer(source, index *pgxpool.Pool, embedder *Embedder) *Indexer {
	return &Indexer{source: source, index: index, embedder: embedder}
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
			if n > 0 {
				i.publish(ctx)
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

// writeDocuments upserts the visible products and reports which IDs were written. Products that are
// new or whose text changed get a fresh vector; for the others only the plain columns are updated.
func (i *Indexer) writeDocuments(ctx context.Context, tx pgx.Tx, ids []string) (map[string]bool, error) {
	docs, err := loadDocuments(ctx, tx, ids)
	if err != nil {
		return nil, err
	}
	var stored map[string]string
	if i.embedder != nil {
		if stored, err = i.storedTexts(ctx, ids); err != nil {
			return nil, err
		}
	}

	written := make(map[string]bool, len(docs))
	var fresh []document
	for _, d := range docs {
		if i.embedder != nil && stored[d.id] != d.text {
			fresh = append(fresh, d)
			continue
		}
		if err := i.upsert(ctx, d, ""); err != nil {
			return nil, err
		}
		written[d.id] = true
	}
	if len(fresh) == 0 {
		return written, nil
	}

	texts := make([]string, len(fresh))
	for k, d := range fresh {
		texts[k] = d.text
	}
	vectors, err := i.embedder.Embed(ctx, "passage", texts)
	if err != nil {
		return nil, fmt.Errorf("embed products: %w", err)
	}
	for k, d := range fresh {
		literal, err := vectorLiteral(vectors[k])
		if err != nil {
			return nil, err
		}
		if err := i.upsert(ctx, d, literal); err != nil {
			return nil, err
		}
		written[d.id] = true
	}
	return written, nil
}

func (i *Indexer) upsert(ctx context.Context, d document, vector string) error {
	query := upsertLightSQL
	if vector != "" {
		query = fmt.Sprintf(upsertVectorSQL, vector)
	}
	_, err := i.index.Exec(ctx, query, d.id, d.name, d.slug, d.tags, d.text,
		d.price, d.stock, d.rating, d.views, d.createdAt.Format("2006-01-02 15:04:05"), strings.ToLower(d.city))
	if err != nil {
		return fmt.Errorf("write product to search index: %w", err)
	}
	return nil
}

// storedTexts returns the search text currently stored in the index for the given IDs.
func (i *Indexer) storedTexts(ctx context.Context, ids []string) (map[string]string, error) {
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for k, id := range ids {
		placeholders[k] = fmt.Sprintf("$%d", k+1)
		args[k] = id
	}
	rows, err := i.index.Query(ctx,
		"SELECT id, COALESCE(search_text, '') FROM products_search WHERE id IN ("+strings.Join(placeholders, ", ")+")", args...)
	if err != nil {
		return nil, fmt.Errorf("read stored search texts: %w", err)
	}
	defer rows.Close()
	stored := make(map[string]string, len(ids))
	for rows.Next() {
		var id, text string
		if err := rows.Scan(&id, &text); err != nil {
			return nil, fmt.Errorf("scan stored search text: %w", err)
		}
		stored[id] = text
	}
	return stored, rows.Err()
}

func loadDocuments(ctx context.Context, tx pgx.Tx, ids []string) ([]document, error) {
	rows, err := tx.Query(ctx, documentsSQL, ids)
	if err != nil {
		return nil, fmt.Errorf("load products for indexing: %w", err)
	}
	defer rows.Close()
	var docs []document
	for rows.Next() {
		var d document
		if err := rows.Scan(&d.id, &d.name, &d.slug, &d.tags, &d.text, &d.price, &d.stock, &d.rating, &d.views, &d.createdAt, &d.city); err != nil {
			return nil, fmt.Errorf("scan product for indexing: %w", err)
		}
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read products for indexing: %w", err)
	}
	return docs, nil
}
