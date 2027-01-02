// Package client contains HTTP clients of other services.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/order-service/internal/tracing"
	"github.com/google/uuid"
)

// Errors returned by CatalogClient.
var (
	ErrProductUnavailable = errors.New("product is not available")
	ErrOutOfStock         = errors.New("not enough stock")
	ErrCatalogUnavailable = errors.New("catalog service is unavailable")
)

const (
	maxResponseBytes = 1 << 20
	restoreAttempts  = 3
)

// StockItem is a quantity of a product.
type StockItem struct {
	ProductID uuid.UUID `json:"product_id"`
	Quantity  int       `json:"quantity"`
}

// ReservedItem is a reserved line with the data needed to price an order.
type ReservedItem struct {
	ProductID uuid.UUID `json:"product_id"`
	ShopID    uuid.UUID `json:"shop_id"`
	Name      string    `json:"name"`
	Packaging string    `json:"packaging"`
	Price     float64   `json:"price"`
	Quantity  int       `json:"quantity"`
}

// CatalogClient calls the internal API of the catalog service.
type CatalogClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewCatalogClient creates a client; baseURL is the catalog's internal API root.
func NewCatalogClient(baseURL, internalToken string) *CatalogClient {
	return &CatalogClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   internalToken,
		http:    &http.Client{Timeout: 10 * time.Second, Transport: tracing.Transport(nil)},
	}
}

// ReserveStock atomically takes the items from stock and returns the reserved lines with prices.
// It returns ErrProductUnavailable or ErrOutOfStock when an item cannot be reserved.
func (c *CatalogClient) ReserveStock(ctx context.Context, items []StockItem) ([]ReservedItem, error) {
	var resp struct {
		Items []ReservedItem `json:"items"`
	}
	if err := c.post(ctx, "/stock/reserve", map[string]any{"items": items}, &resp); err != nil {
		return nil, err
	}
	return resp.Items, nil
}

// RestoreStock returns reserved items to stock. Temporary failures are retried.
func (c *CatalogClient) RestoreStock(ctx context.Context, items []StockItem) error {
	var err error
	for attempt := 1; attempt <= restoreAttempts; attempt++ {
		err = c.post(ctx, "/stock/restore", map[string]any{"items": items}, nil)
		if err == nil || !errors.Is(err, ErrCatalogUnavailable) {
			return err
		}
		select {
		case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return err
}

func (c *CatalogClient) post(ctx context.Context, path string, body, out any) error {
	payload, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Internal-Token", c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrCatalogUnavailable, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %v", ErrCatalogUnavailable, err)
	}

	switch {
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		if out == nil || len(data) == 0 {
			return nil
		}
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode catalog response: %w", err)
		}
		return nil
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: %s", ErrProductUnavailable, errorMessage(data))
	case resp.StatusCode == http.StatusConflict:
		return fmt.Errorf("%w: %s", ErrOutOfStock, errorMessage(data))
	case resp.StatusCode >= 500:
		return fmt.Errorf("%w: status %d", ErrCatalogUnavailable, resp.StatusCode)
	default:
		return fmt.Errorf("catalog rejected the request: status %d: %s", resp.StatusCode, errorMessage(data))
	}
}

// errorMessage extracts the "error" field of a catalog error response.
func errorMessage(data []byte) string {
	var body struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &body) == nil && body.Error != "" {
		return body.Error
	}
	return strings.TrimSpace(string(data))
}
