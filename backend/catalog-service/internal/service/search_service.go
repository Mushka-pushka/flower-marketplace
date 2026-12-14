package service

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/repository"
)

const (
	defaultSearchLimit = 24
	maxSearchLimit     = 100
	maxQueryLength     = 100
	defaultSuggestions = 10
	maxSuggestions     = 20
	engineTimeout      = 3 * time.Second
	maxCityLength      = 100
)

// SearchEngine is an optional full-text index. The service falls back to the database when it fails.
type SearchEngine interface {
	Search(ctx context.Context, req *models.SearchRequest) ([]uuid.UUID, int64, error)
}

// SearchService implements product search and search suggestions.
type SearchService struct {
	products     *repository.ProductRepository
	autocomplete *repository.AutocompleteRepository
	cache        *SearchCache
	engine       SearchEngine
}

// NewSearchService creates a new SearchService.
func NewSearchService(
	products *repository.ProductRepository,
	autocomplete *repository.AutocompleteRepository,
	cache *SearchCache,
	engine SearchEngine,
) *SearchService {
	return &SearchService{products: products, autocomplete: autocomplete, cache: cache, engine: engine}
}

// Search returns a page of storefront products, using the cache when it is available.
func (s *SearchService) Search(ctx context.Context, req *models.SearchRequest) (*models.SearchResponse, error) {
	normalized, err := normalizeSearch(req)
	if err != nil {
		return nil, err
	}

	key, cacheable := s.cache.Key(ctx, normalized)
	if cacheable {
		if cached, ok := s.cache.Get(ctx, key); ok {
			return cached, nil
		}
	}

	products, total, err := s.find(ctx, normalized)
	if err != nil {
		return nil, err
	}

	resp := &models.SearchResponse{
		Items:    products,
		Total:    total,
		Limit:    normalized.Limit,
		Offset:   normalized.Offset,
		Query:    normalized.Query,
		TagsUsed: normalized.Tags,
		SortBy:   normalized.SortBy,
		HasMore:  int64(normalized.Offset+normalized.Limit) < total,
	}
	if cacheable {
		s.cache.Set(ctx, key, resp)
	}
	return resp, nil
}

// find uses the search engine when it is available and falls back to the database on failure.
func (s *SearchService) find(ctx context.Context, req *models.SearchRequest) ([]models.Product, int64, error) {
	if s.engine != nil {
		engineCtx, cancel := context.WithTimeout(ctx, engineTimeout)
		ids, total, err := s.engine.Search(engineCtx, req)
		cancel()
		if err == nil {
			products, err := s.products.GetVisibleProductsByIDs(ctx, ids)
			return products, total, err
		}
		slog.WarnContext(ctx, "search index unavailable, using database search", "error", err)
	}
	return s.products.SearchProducts(ctx, req)
}

// Suggest returns search suggestions for a partial query.
func (s *SearchService) Suggest(ctx context.Context, query string, limit int) ([]models.AutocompleteSuggestion, error) {
	query, err := limitText("query", query, maxQueryLength)
	if err != nil {
		return nil, err
	}
	limit, _ = normalizePage(limit, 0, defaultSuggestions, maxSuggestions)
	return s.autocomplete.GetSuggestions(ctx, query, limit)
}

// normalizeSearch validates the request and applies defaults. It returns a copy.
func normalizeSearch(req *models.SearchRequest) (*models.SearchRequest, error) {
	n := *req

	var err error
	if n.Query, err = limitText("query", n.Query, maxQueryLength); err != nil {
		return nil, err
	}
	n.Category = strings.ToLower(strings.TrimSpace(n.Category))
	if n.Tags, err = normalizeTags(n.Tags); err != nil {
		return nil, err
	}
	if n.City, err = limitText("city", n.City, maxCityLength); err != nil {
		return nil, err
	}
	n.City = strings.ToLower(strings.Join(strings.Fields(n.City), " "))

	if n.MinPrice != nil && *n.MinPrice < 0 {
		return nil, invalidInput("min_price cannot be negative")
	}
	if n.MaxPrice != nil && *n.MaxPrice < 0 {
		return nil, invalidInput("max_price cannot be negative")
	}
	if n.MinPrice != nil && n.MaxPrice != nil && *n.MinPrice > *n.MaxPrice {
		return nil, invalidInput("min_price cannot be greater than max_price")
	}

	switch n.SortBy {
	case "":
		n.SortBy = models.SortRelevance
	case models.SortPriceAsc, models.SortPriceDesc, models.SortRating, models.SortRelevance, models.SortNewest:
	default:
		return nil, invalidInput(fmt.Sprintf("unknown sort_by value %q", n.SortBy))
	}

	n.Limit, n.Offset = normalizePage(n.Limit, n.Offset, defaultSearchLimit, maxSearchLimit)
	return &n, nil
}

// Cities returns the cities that can be used in the search filter.
func (s *SearchService) Cities(ctx context.Context) ([]models.City, error) {
	return s.products.ListCities(ctx)
}
