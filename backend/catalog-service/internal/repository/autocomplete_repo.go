package repository

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

const (
	minSuggestionQueryLength = 2
	defaultSuggestionLimit   = 10
)

// suggestionsQuery returns products first, then categories, then tags.
// Within each group exact matches rank above prefix matches, then substring matches.
// Only storefront-visible products (active, verified shop) are suggested.
//
// Parameters: $1 lower-cased query, $2 prefix pattern, $3 substring pattern, $4 limit.
const suggestionsQuery = `
	SELECT label, slug, kind, score FROM (
		SELECT p.name AS label, p.slug AS slug, 'product' AS kind, 0 AS type_rank,
			CASE WHEN LOWER(p.name) = $1 THEN 100 WHEN p.name ILIKE $2 THEN 50 ELSE 10 END AS score
		FROM products p
		JOIN shops s ON s.id = p.shop_id
		WHERE p.is_active = true AND s.is_verified = true AND p.name ILIKE $3

		UNION ALL

		SELECT c.name, c.slug, 'category', 1,
			CASE WHEN LOWER(c.name) = $1 THEN 100 WHEN c.name ILIKE $2 THEN 50 ELSE 10 END
		FROM categories c
		WHERE c.name ILIKE $3

		UNION ALL

		SELECT t.tag, t.tag, 'tag', 2,
			CASE WHEN LOWER(t.tag) = $1 THEN 100 WHEN t.tag ILIKE $2 THEN 50 ELSE 10 END
		FROM (
			SELECT DISTINCT unnest(p.tags) AS tag
			FROM products p
			JOIN shops s ON s.id = p.shop_id
			WHERE p.is_active = true AND s.is_verified = true
		) t
		WHERE t.tag ILIKE $3
	) suggestions
	ORDER BY type_rank, score DESC, label
	LIMIT $4`

// AutocompleteRepository provides search suggestions.
type AutocompleteRepository struct {
	db *pgxpool.Pool
}

// NewAutocompleteRepository creates a new AutocompleteRepository.
func NewAutocompleteRepository(db *pgxpool.Pool) *AutocompleteRepository {
	return &AutocompleteRepository{db: db}
}

// GetSuggestions returns up to limit suggestions for the query.
// Queries shorter than two characters (not bytes) produce no suggestions.
func (r *AutocompleteRepository) GetSuggestions(ctx context.Context, query string, limit int) ([]models.AutocompleteSuggestion, error) {
	query = strings.TrimSpace(query)
	if utf8.RuneCountInString(query) < minSuggestionQueryLength {
		return []models.AutocompleteSuggestion{}, nil
	}
	if limit <= 0 {
		limit = defaultSuggestionLimit
	}

	lower := strings.ToLower(query)
	escaped := escapeLike(lower)

	rows, err := r.db.Query(ctx, suggestionsQuery, lower, escaped+"%", "%"+escaped+"%", limit)
	if err != nil {
		return nil, fmt.Errorf("query suggestions: %w", err)
	}
	defer rows.Close()

	suggestions := make([]models.AutocompleteSuggestion, 0, limit)
	for rows.Next() {
		var s models.AutocompleteSuggestion
		if err := rows.Scan(&s.Text, &s.Slug, &s.Type, &s.Score); err != nil {
			return nil, fmt.Errorf("scan suggestion: %w", err)
		}
		suggestions = append(suggestions, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read suggestions: %w", err)
	}
	return suggestions, nil
}
