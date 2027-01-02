// Package searchindex keeps a SereneDB index of storefront products in sync with PostgreSQL
// and answers product searches from it.
package searchindex

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/tracing"
)

const (
	maxTerms             = 8
	candidatesPerRanking = 100
	maxHybridResults     = 200
)

var wordPattern = regexp.MustCompile(`[\p{L}\p{N}]+`)

// Connect opens a pool to SereneDB. The simple protocol sends parameters as escaped literals,
// which keeps the @@ operator independent of prepared statement type inference.
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, fmt.Errorf("parse search database url: %w", err)
	}
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.MaxConns = 8
	pool, err := pgxpool.NewWithConfig(ctx, tracing.Pgx(cfg))
	if err != nil {
		return nil, fmt.Errorf("open search database: %w", err)
	}
	return pool, nil
}

// Client answers product searches from the SereneDB index.
type Client struct {
	db          *pgxpool.Pool
	embedder    *Embedder // nil: no semantic search
	maxDistance float64   // semantic matches farther than this cosine distance are dropped
}

// NewClient creates a Client; embedder may be nil.
func NewClient(db *pgxpool.Pool, embedder *Embedder, maxDistance float64) *Client {
	return &Client{db: db, embedder: embedder, maxDistance: maxDistance}
}

// stopWords are common Russian function words that say nothing about a product.
var stopWords = map[string]struct{}{
	"а": {}, "без": {}, "в": {}, "во": {}, "для": {}, "до": {}, "за": {}, "и": {}, "из": {},
	"или": {}, "к": {}, "как": {}, "на": {}, "над": {}, "но": {}, "о": {}, "об": {}, "от": {},
	"по": {}, "под": {}, "при": {}, "про": {}, "с": {}, "со": {}, "то": {}, "у": {}, "что": {},
	"чтобы": {}, "это": {},
}

// terms splits user input into plain lowercase words without stop words, so query operators
// never reach the index. A query made only of stop words keeps them.
func terms(query string) []string {
	all := wordPattern.FindAllString(strings.ToLower(query), -1)
	useful := make([]string, 0, len(all))
	for _, w := range all {
		if _, stop := stopWords[w]; !stop {
			useful = append(useful, w)
		}
	}
	if len(useful) == 0 {
		useful = all
	}
	if len(useful) > maxTerms {
		useful = useful[:maxTerms]
	}
	return useful
}

// fuzzyDistance is the number of typos tolerated in a word of this length.
func fuzzyDistance(word string) int {
	switch n := utf8.RuneCountInString(word); {
	case n < 4:
		return 0
	case n < 7:
		return 1
	default:
		return 2
	}
}

func hasFuzzy(words []string) bool {
	for _, w := range words {
		if fuzzyDistance(w) > 0 {
			return true
		}
	}
	return false
}

// Search returns the IDs of one page of matching products and the total count. Every word of the
// query must match; if nothing is found, typos are tolerated; if that finds nothing too and an
// embedder is available, keyword and semantic rankings are fused.
func (c *Client) Search(ctx context.Context, req *models.SearchRequest) ([]uuid.UUID, int64, error) {
	words := terms(req.Query)
	if strings.TrimSpace(req.Query) != "" && len(words) == 0 {
		return []uuid.UUID{}, 0, nil
	}
	ids, total, err := c.run(ctx, req, words, false)
	if err != nil || total > 0 || len(words) == 0 {
		return ids, total, err
	}
	if hasFuzzy(words) {
		if ids, total, err = c.run(ctx, req, words, true); err != nil || total > 0 {
			return ids, total, err
		}
	}
	if c.embedder == nil {
		return ids, total, nil
	}
	semantic, count, err := c.hybrid(ctx, req, words)
	if err != nil {
		slog.WarnContext(ctx, "semantic search failed, using keyword results", "error", err)
		return ids, total, nil
	}
	return semantic, count, nil
}

func (c *Client) run(ctx context.Context, req *models.SearchRequest, words []string, fuzzy bool) ([]uuid.UUID, int64, error) {
	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}

	var conds []string
	for _, w := range words {
		if d := fuzzyDistance(w); fuzzy && d > 0 {
			conds = append(conds, fmt.Sprintf("search_text @@ ts_levenshtein(%s, %d)", arg(w), d))
		} else {
			conds = append(conds, "search_text @@ "+arg(w))
		}
	}
	conds = append(conds, filterConditions(req, arg)...)

	from := "products_search"
	if len(words) > 0 || len(req.Tags) > 0 {
		from = "products_idx"
	}
	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var total int64
	if err := c.db.QueryRow(ctx, "SELECT count(*) FROM "+from+where, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count indexed products: %w", err)
	}
	if total == 0 {
		return []uuid.UUID{}, 0, nil
	}

	columns, order, scored := "id", "rating DESC, views_count DESC, id", false
	switch req.SortBy {
	case models.SortPriceAsc:
		order = "price ASC, id"
	case models.SortPriceDesc:
		order = "price DESC, id"
	case models.SortRating:
		order = "rating DESC, id"
	case models.SortNewest:
		order = "created_at DESC, id"
	case models.SortRelevance:
		if len(words) > 0 && !fuzzy {
			columns = "id, BM25(products_idx.tableoid)::float8 AS score"
			order = "score DESC, rating DESC, id"
			scored = true
		}
	}
	query := "SELECT " + columns + " FROM " + from + where + " ORDER BY " + order +
		" LIMIT " + arg(req.Limit) + " OFFSET " + arg(req.Offset)

	rows, err := c.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("search indexed products: %w", err)
	}
	defer rows.Close()

	ids := make([]uuid.UUID, 0, req.Limit)
	for rows.Next() {
		var raw string
		var score float64
		dest := []any{&raw}
		if scored {
			dest = append(dest, &score)
		}
		if err := rows.Scan(dest...); err != nil {
			return nil, 0, fmt.Errorf("scan indexed product: %w", err)
		}
		if id, err := uuid.Parse(raw); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, total, rows.Err()
}

// filterConditions returns the conditions of the tag, category and price filters.
func filterConditions(req *models.SearchRequest, arg func(any) string) []string {
	var conds []string
	if len(req.Tags) > 0 {
		tagConds := make([]string, len(req.Tags))
		for i, tag := range req.Tags {
			tagConds[i] = "tags_csv @@ " + arg(tag)
		}
		conds = append(conds, "("+strings.Join(tagConds, " OR ")+")")
	}
	if req.Category != "" {
		conds = append(conds, "category_slug = "+arg(req.Category))
	}
	if req.City != "" {
		conds = append(conds, "city = "+arg(req.City))
	}
	if req.MinPrice != nil {
		conds = append(conds, "price >= "+arg(*req.MinPrice))
	}
	if req.MaxPrice != nil {
		conds = append(conds, "price <= "+arg(*req.MaxPrice))
	}
	return conds
}

func hybridOrder(sortBy string) string {
	switch sortBy {
	case models.SortPriceAsc:
		return "p.price ASC, p.id"
	case models.SortPriceDesc:
		return "p.price DESC, p.id"
	case models.SortRating:
		return "p.rating DESC, p.id"
	case models.SortNewest:
		return "p.created_at DESC, p.id"
	default:
		return "rrf DESC, p.rating DESC, p.id"
	}
}

// hybrid fuses the BM25 ranking over any query word with the vector ranking (Reciprocal Rank Fusion).
func (c *Client) hybrid(ctx context.Context, req *models.SearchRequest, words []string) ([]uuid.UUID, int64, error) {
	vectors, err := c.embedder.Embed(ctx, "query", []string{strings.TrimSpace(req.Query)})
	if err != nil {
		return nil, 0, err
	}
	vector, err := vectorLiteral(vectors[0])
	if err != nil {
		return nil, 0, err
	}

	var args []any
	arg := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	filters := filterConditions(req, arg)
	lexicalConds := make([]string, len(words))
	for i, w := range words {
		lexicalConds[i] = "search_text @@ " + arg(w)
	}
	lexical := append([]string{"(" + strings.Join(lexicalConds, " OR ") + ")"}, filters...)
	vectorFilter := ""
	if len(filters) > 0 {
		vectorFilter = " WHERE " + strings.Join(filters, " AND ")
	}
	maxDistance := arg(c.maxDistance)

	query := fmt.Sprintf(`
		WITH fused AS (
			SELECT id, RANK() OVER (ORDER BY s DESC) AS rank FROM (
				SELECT id, BM25(products_idx.tableoid) AS s FROM products_idx
				WHERE %s ORDER BY s DESC LIMIT %d) lex
			UNION ALL
			SELECT id, RANK() OVER (ORDER BY dist) AS rank FROM (
				SELECT id, emb <=> %s AS dist FROM products_idx%s ORDER BY dist LIMIT %d) near
			WHERE dist < %s
		)
		SELECT p.id, SUM(1.0 / (60 + f.rank))::float8 AS rrf
		FROM fused f JOIN products_search p ON p.id = f.id
		GROUP BY p.id, p.price, p.rating, p.created_at, p.views_count
		ORDER BY %s LIMIT %d`,
		strings.Join(lexical, " AND "), candidatesPerRanking, vector, vectorFilter,
		candidatesPerRanking, maxDistance, hybridOrder(req.SortBy), maxHybridResults)

	rows, err := c.db.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("hybrid search: %w", err)
	}
	defer rows.Close()

	all := make([]uuid.UUID, 0, maxHybridResults)
	for rows.Next() {
		var raw string
		var score float64
		if err := rows.Scan(&raw, &score); err != nil {
			return nil, 0, fmt.Errorf("scan hybrid result: %w", err)
		}
		if id, err := uuid.Parse(raw); err == nil {
			all = append(all, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("read hybrid results: %w", err)
	}
	start := min(req.Offset, len(all))
	end := min(start+req.Limit, len(all))
	return all[start:end], int64(len(all)), nil
}
