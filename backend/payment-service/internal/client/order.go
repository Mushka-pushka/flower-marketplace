// Package client contains HTTP clients of other services.
package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Mushka-pushka/flower-marketplace/backend/payment-service/internal/tracing"
	"github.com/google/uuid"
)

// Errors returned by OrderClient.
var (
	ErrOrderNotFound           = errors.New("order not found")
	ErrOrderServiceUnavailable = errors.New("order service is unavailable")
)

// OrderSummary is the order data served by the order service's internal API.
type OrderSummary struct {
	ID            uuid.UUID `json:"id"`
	CustomerID    uuid.UUID `json:"customer_id"`
	ShopID        uuid.UUID `json:"shop_id"`
	TotalAmount   float64   `json:"total_amount"`
	CurrentStatus string    `json:"current_status"`
}

// OrderClient calls the internal API of the order service.
type OrderClient struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewOrderClient creates a client; baseURL is the order service's internal API root.
func NewOrderClient(baseURL, internalToken string) *OrderClient {
	return &OrderClient{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   internalToken,
		http:    &http.Client{Timeout: 10 * time.Second, Transport: tracing.Transport(nil)},
	}
}

// GetOrder returns the order or ErrOrderNotFound.
func (c *OrderClient) GetOrder(ctx context.Context, id uuid.UUID) (*OrderSummary, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/orders/"+id.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("X-Internal-Token", c.token)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrOrderServiceUnavailable, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %v", ErrOrderServiceUnavailable, err)
	}

	switch {
	case resp.StatusCode == http.StatusOK:
		var order OrderSummary
		if err := json.Unmarshal(body, &order); err != nil {
			return nil, fmt.Errorf("decode order: %w", err)
		}
		return &order, nil
	case resp.StatusCode == http.StatusNotFound:
		return nil, ErrOrderNotFound
	case resp.StatusCode >= 500:
		return nil, fmt.Errorf("%w: status %d", ErrOrderServiceUnavailable, resp.StatusCode)
	default:
		return nil, fmt.Errorf("order service rejected the request: status %d", resp.StatusCode)
	}
}
