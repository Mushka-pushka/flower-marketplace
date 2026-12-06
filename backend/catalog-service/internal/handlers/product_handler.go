package handlers

import (
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/service"
)

const (
	maxFormMemory  = 8 << 20
	maxUploadBytes = 55 << 20 // up to 10 photos of 5 MB plus form fields
)

// DecreaseStockRequest is the payload of the internal stock decrease call.
type DecreaseStockRequest struct {
	Items []models.StockItem `json:"items"`
}

// ProductHandler serves the product storefront, seller product management and internal stock calls.
type ProductHandler struct {
	products *service.ProductService
}

// NewProductHandler creates a ProductHandler.
func NewProductHandler(products *service.ProductService) *ProductHandler {
	return &ProductHandler{products: products}
}

// GetProduct godoc
// @Summary      Получение товара по ID или slug
// @Description  В пути передаётся UUID товара или его slug
// @Tags         products
// @Produce      json
// @Param        idOrSlug path string true "ID (UUID) или slug товара"
// @Success      200 {object} models.Product
// @Failure      400 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/products/{idOrSlug} [get]
func (h *ProductHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("idOrSlug")

	var (
		product *models.Product
		err     error
	)
	if id, parseErr := uuid.Parse(key); parseErr == nil {
		product, err = h.products.GetPublicProduct(r.Context(), id)
	} else {
		product, err = h.products.GetPublicProductBySlug(r.Context(), key)
	}
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, product)
}

// SellerListProducts godoc
// @Summary      Товары продавца
// @Description  Все товары магазина текущего продавца, включая скрытые
// @Tags         seller-products
// @Produce      json
// @Security     Bearer
// @Success      200 {array} models.Product
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /catalog/seller/products [get]
func (h *ProductHandler) SellerListProducts(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	products, err := h.products.GetSellerProducts(r.Context(), sellerID)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, products)
}

// SellerCreateProduct godoc
// @Summary      Создание товара
// @Description  Создаёт товар в магазине текущего продавца. Фотографии: до 10 файлов JPEG/PNG/GIF/WebP, до 5 МБ каждый; первая становится главной.
// @Tags         seller-products
// @Accept       mpfd
// @Produce      json
// @Security     Bearer
// @Param        name        formData string  true  "Название"
// @Param        description formData string  false "Описание"
// @Param        category_id formData string  true  "ID категории"
// @Param        price       formData number  true  "Цена"
// @Param        old_price   formData number  false "Старая цена"
// @Param        stock       formData integer false "Остаток на складе"
// @Param        unit        formData string  false "Единица измерения"
// @Param        packaging   formData string  false "Упаковка"
// @Param        tags        formData string  false "Теги через запятую"
// @Param        is_featured formData boolean false "Рекомендуемый товар"
// @Param        images      formData file    false "Фотографии"
// @Success      201 {object} models.Product
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Router       /catalog/seller/products [post]
func (h *ProductHandler) SellerCreateProduct(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	req, files, ok := parseProductForm(w, r)
	if !ok {
		return
	}
	product, err := h.products.CreateProduct(r.Context(), sellerID, req, files)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusCreated, product)
}

// SellerUpdateProduct godoc
// @Summary      Частичное обновление товара
// @Description  Меняет только переданные поля товара своего магазина. Фотографии заменяются отдельным запросом.
// @Tags         seller-products
// @Accept       json
// @Produce      json
// @Security     Bearer
// @Param        id path string true "ID товара" format(uuid)
// @Param        request body models.UpdateProductRequest true "Изменяемые поля"
// @Success      200 {object} models.Product
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/seller/products/{id} [patch]
func (h *ProductHandler) SellerUpdateProduct(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	var req models.UpdateProductRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	product, err := h.products.UpdateProduct(r.Context(), sellerID, id, &req)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, product)
}

// SellerReplaceImages godoc
// @Summary      Замена фотографий товара
// @Description  Заменяет все фотографии товара загруженными файлами. Первая становится главной.
// @Tags         seller-products
// @Accept       mpfd
// @Produce      json
// @Security     Bearer
// @Param        id     path     string true "ID товара" format(uuid)
// @Param        images formData file   true "Фотографии"
// @Success      200 {object} models.Product
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/seller/products/{id}/images [put]
func (h *ProductHandler) SellerReplaceImages(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if !parseMultipart(w, r) {
		return
	}
	product, err := h.products.ReplaceImages(r.Context(), sellerID, id, r.MultipartForm.File["images"])
	if err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondJSON(w, http.StatusOK, product)
}

// SellerDeleteProduct godoc
// @Summary      Удаление товара
// @Description  Скрывает товар своего магазина (мягкое удаление)
// @Tags         seller-products
// @Security     Bearer
// @Param        id path string true "ID товара" format(uuid)
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      401 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Router       /catalog/seller/products/{id} [delete]
func (h *ProductHandler) SellerDeleteProduct(w http.ResponseWriter, r *http.Request) {
	sellerID, ok := currentUserID(w, r)
	if !ok {
		return
	}
	id, ok := pathUUID(w, r, "id")
	if !ok {
		return
	}
	if err := h.products.DeleteProduct(r.Context(), sellerID, id); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// DecreaseStock godoc
// @Summary      Списание остатков (внутренний)
// @Description  Атомарно списывает товары со склада; при нехватке любой позиции не меняется ничего. Только для сервисов (заголовок X-Internal-Token).
// @Tags         internal
// @Accept       json
// @Produce      json
// @Param        X-Internal-Token header string true "Внутренний токен"
// @Param        request body DecreaseStockRequest true "Позиции"
// @Success      204 "No Content"
// @Failure      400 {object} ErrorResponse
// @Failure      403 {object} ErrorResponse
// @Failure      404 {object} ErrorResponse
// @Failure      409 {object} ErrorResponse
// @Router       /internal/stock/decrease [post]
func (h *ProductHandler) DecreaseStock(w http.ResponseWriter, r *http.Request) {
	var req DecreaseStockRequest
	if !decodeJSON(w, r, &req) {
		return
	}
	if err := h.products.DecreaseStock(r.Context(), req.Items); err != nil {
		writeServiceError(w, r, err)
		return
	}
	respondNoContent(w)
}

// parseMultipart limits the body size and parses a multipart form.
func parseMultipart(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		respondError(w, http.StatusBadRequest, "invalid multipart form or upload is too large")
		return false
	}
	return true
}

// parseProductForm reads the product fields and photos of a multipart request.
// Malformed numbers are rejected instead of being silently ignored.
func parseProductForm(w http.ResponseWriter, r *http.Request) (*models.CreateProductRequest, []*multipart.FileHeader, bool) {
	if !parseMultipart(w, r) {
		return nil, nil, false
	}
	bad := func(message string) (*models.CreateProductRequest, []*multipart.FileHeader, bool) {
		respondError(w, http.StatusBadRequest, message)
		return nil, nil, false
	}

	req := &models.CreateProductRequest{
		Name:        r.FormValue("name"),
		Description: r.FormValue("description"),
		Unit:        r.FormValue("unit"),
		Packaging:   r.FormValue("packaging"),
	}

	categoryID, err := uuid.Parse(strings.TrimSpace(r.FormValue("category_id")))
	if err != nil {
		return bad("category_id must be a valid UUID")
	}
	req.CategoryID = categoryID

	price, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue("price")), 64)
	if err != nil {
		return bad("price must be a number")
	}
	req.Price = price

	if raw := strings.TrimSpace(r.FormValue("old_price")); raw != "" {
		oldPrice, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return bad("old_price must be a number")
		}
		req.OldPrice = &oldPrice
	}
	if raw := strings.TrimSpace(r.FormValue("stock")); raw != "" {
		stock, err := strconv.Atoi(raw)
		if err != nil {
			return bad("stock must be an integer")
		}
		req.Stock = stock
	}
	if raw := strings.TrimSpace(r.FormValue("is_featured")); raw != "" {
		featured, err := strconv.ParseBool(raw)
		if err != nil {
			return bad("is_featured must be true or false")
		}
		req.IsFeatured = featured
	}
	if raw := r.FormValue("tags"); raw != "" {
		req.Tags = strings.Split(raw, ",")
	}
	return req, r.MultipartForm.File["images"], true
}
