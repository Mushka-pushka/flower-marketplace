package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

// SearchHandler serves product search and search suggestions.
type SearchHandler struct {
	search *service.SearchService
}

// NewSearchHandler creates a SearchHandler.
func NewSearchHandler(search *service.SearchService) *SearchHandler {
	return &SearchHandler{search: search}
}

// Search godoc
// @Summary      Поиск товаров
// @Description  Поиск по названию, описанию, тегам и категории с фильтрами и пагинацией
// @Tags         search
// @Produce      json
// @Param        q         query string  false "Поисковый запрос"
// @Param        category  query string  false "Slug категории"
// @Param        city query string false "Город магазина"
// @Param        tags      query string  false "Теги через запятую"
// @Param        min_price query number  false "Минимальная цена"
// @Param        max_price query number  false "Максимальная цена"
// @Param        sort_by   query string  false "Сортировка" Enums(relevance, price_asc, price_desc, rating, newest) default(relevance)
// @Param        limit     query integer false "Размер страницы (1-100)" default(24)
// @Param        offset    query integer false "Смещение" default(0)
// @Success      200 {object} models.SearchResponse
// @Failure      400 {object} ErrorResponse
// @Router       /catalog/search [get]
func (h *SearchHandler) Search(w http.ResponseWriter, r *http.Request) {
	limit, offset, ok := pageParams(w, r)
	if !ok {
		return
	}
	query := r.URL.Query()
	req := models.SearchRequest{
		Query:    query.Get("q"),
		Category: query.Get("category"),
		City:     query.Get("city"),
		SortBy:   query.Get("sort_by"),
		Limit:    limit,
		Offset:   offset,
	}
	if tags := query.Get("tags"); tags != "" {
		req.Tags = strings.Split(tags, ",")
	}

	var err error
	if req.MinPrice, err = optionalFloat(query.Get("min_price")); err != nil {
		respondError(w, http.StatusBadRequest, "min_price must be a number")
		return
	}
	if req.MaxPrice, err = optionalFloat(query.Get("max_price")); err != nil {
		respondError(w, http.StatusBadRequest, "max_price must be a number")
		return
	}

	resp, err := h.search.Search(r.Context(), &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, resp)
}

// Suggest godoc
// @Summary      Автодополнение поиска
// @Description  Подсказки по товарам, категориям и тегам (от 2 символов)
// @Tags         search
// @Produce      json
// @Param        q     query string  true  "Начало запроса"
// @Param        limit query integer false "Количество подсказок (1-20)" default(10)
// @Success      200 {array} models.AutocompleteSuggestion
// @Failure      400 {object} ErrorResponse
// @Router       /catalog/autocomplete [get]
func (h *SearchHandler) Suggest(w http.ResponseWriter, r *http.Request) {
	limit, _, ok := pageParams(w, r)
	if !ok {
		return
	}
	suggestions, err := h.search.Suggest(r.Context(), r.URL.Query().Get("q"), limit)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, suggestions)
}

func optionalFloat(raw string) (*float64, error) {
	if raw == "" {
		return nil, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return nil, err
	}
	return &value, nil
}

// Cities godoc
// @Summary      Города магазинов
// @Description  Города верифицированных магазинов с количеством доступных товаров, для фильтра поиска
// @Tags         search
// @Produce      json
// @Success      200 {array} models.City
// @Router       /catalog/cities [get]
func (h *SearchHandler) Cities(w http.ResponseWriter, r *http.Request) {
	cities, err := h.search.Cities(r.Context())
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, cities)
}
