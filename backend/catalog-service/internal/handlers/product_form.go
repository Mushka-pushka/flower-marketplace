package handlers

import (
	"errors"
	"fmt"
	"math"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

// parseMultipart limits the request size and parses a multipart form. On failure it writes
// the error response and returns false.
func parseMultipart(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeFormError(w, http.StatusRequestEntityTooLarge, "request body is too large")
			return false
		}
		writeFormError(w, http.StatusBadRequest, "invalid multipart form")
		return false
	}
	return true
}

// parseProductForm reads a product creation form with its uploaded photos. Values that are
// present but malformed are rejected; required fields are validated by the service.
func parseProductForm(w http.ResponseWriter, r *http.Request) (*models.CreateProductRequest, []*multipart.FileHeader, bool) {
	if !parseMultipart(w, r) {
		return nil, nil, false
	}

	form := formReader{r: r}
	req := &models.CreateProductRequest{
		Name:        strings.TrimSpace(r.FormValue("name")),
		Description: strings.TrimSpace(r.FormValue("description")),
		CategoryID:  form.uuid("category_id"),
		Price:       form.float("price"),
		OldPrice:    form.optionalFloat("old_price"),
		Stock:       form.integer("stock"),
		Unit:        strings.TrimSpace(r.FormValue("unit")),
		Packaging:   strings.TrimSpace(r.FormValue("packaging")),
		Tags:        splitTags(r.FormValue("tags")),
		IsFeatured:  r.FormValue("is_featured") == "true",
	}
	if form.err != nil {
		writeFormError(w, http.StatusBadRequest, form.err.Error())
		return nil, nil, false
	}
	return req, r.MultipartForm.File["images"], true
}

// formReader parses typed form values and remembers the first error.
type formReader struct {
	r   *http.Request
	err error
}

func (f *formReader) fail(name, expected string) {
	if f.err == nil {
		f.err = fmt.Errorf("%s must be %s", name, expected)
	}
}

func (f *formReader) float(name string) float64 {
	if value := f.optionalFloat(name); value != nil {
		return *value
	}
	return 0
}

// optionalFloat returns nil when the field is missing or empty.
func (f *formReader) optionalFloat(name string) *float64 {
	value := strings.TrimSpace(f.r.FormValue(name))
	if value == "" {
		return nil
	}
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		f.fail(name, "a number")
		return nil
	}
	return &parsed
}

func (f *formReader) integer(name string) int {
	value := strings.TrimSpace(f.r.FormValue(name))
	if value == "" {
		return 0
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		f.fail(name, "an integer")
		return 0
	}
	return parsed
}

func (f *formReader) uuid(name string) uuid.UUID {
	value := strings.TrimSpace(f.r.FormValue(name))
	if value == "" {
		return uuid.Nil
	}
	parsed, err := uuid.Parse(value)
	if err != nil {
		f.fail(name, "a valid UUID")
		return uuid.Nil
	}
	return parsed
}

// splitTags splits a comma-separated list; normalization and limits are applied by the service.
func splitTags(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return strings.Split(value, ",")
}

func writeFormError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, ErrorResponse{Error: message, Code: status})
}
