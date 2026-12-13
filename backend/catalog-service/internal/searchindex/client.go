// Package searchindex keeps a SereneDB index of storefront products in sync with PostgreSQL
// and answers product searches from it.
package searchindex

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

const maxTerms = 8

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
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open search database: %w", err)
	}
	return pool, nil
}

// Client answers product searches from the SereneDB index.
type Client struct {
	db *pgxpool.Pool
}

// NewClient creates a Client.
func NewClient(db *pgxpool.Pool) *Client { return &Client{db: db} }

// terms splits user input into plain lowercase words, so query operators never reach the index.
func terms(query string) []string {
	words := wordPattern.FindAllString(strings.ToLower(query), -1)
	if len(words) > maxTerms {
		words = words[:maxTerms]
	}
	return words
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
// query must match. If nothing is found, it retries with typo tolerance.
func (c *Client) Search(ctx context.Context, req *models.SearchRequest) ([]uuid.UUID, int64, error) {
	words := terms(req.Query)
	if strings.TrimSpace(req.Query) != "" && len(words) == 0 {
		return []uuid.UUID{}, 0, nil
	}
	ids, total, err := c.run(ctx, req, words, false)
	if err != nil || total > 0 || !hasFuzzy(words) {
		return ids, total, err
	}
	return c.run(ctx, req, words, true)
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
	if req.MinPrice != nil {
		conds = append(conds, "price >= "+arg(*req.MinPrice))
	}
	if req.MaxPrice != nil {
		conds = append(conds, "price <= "+arg(*req.MaxPrice))
	}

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
