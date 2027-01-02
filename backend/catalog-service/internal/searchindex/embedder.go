package searchindex

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/tracing"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// EmbeddingDim is the vector size of the embedding model (multilingual-e5-small).
const EmbeddingDim = 384

const embedBatch = 32

// Embedder turns texts into vectors using the embedder service.
type Embedder struct {
	url    string
	client *http.Client
}

// NewEmbedder creates an Embedder for the service at baseURL.
func NewEmbedder(baseURL string) *Embedder {
	return &Embedder{url: strings.TrimRight(baseURL, "/"), client: &http.Client{Timeout: 30 * time.Second, Transport: tracing.Transport(nil)}}
}

// Embed returns one vector per text. kind is "passage" for stored documents and "query" for user queries.
func (e *Embedder) Embed(ctx context.Context, kind string, texts []string) ([][]float32, error) {
	result := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += embedBatch {
		end := min(start+embedBatch, len(texts))
		vectors, err := e.embedBatch(ctx, kind, texts[start:end])
		if err != nil {
			return nil, err
		}
		result = append(result, vectors...)
	}
	return result, nil
}

func (e *Embedder) embedBatch(ctx context.Context, kind string, texts []string) ([][]float32, error) {
	body, err := json.Marshal(map[string]any{"kind": kind, "texts": texts})
	if err != nil {
		return nil, fmt.Errorf("encode embed request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("build embed request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := e.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call embedder: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embedder returned status %d", resp.StatusCode)
	}
	var out struct {
		Vectors [][]float32 `json:"vectors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, fmt.Errorf("decode embed response: %w", err)
	}
	if len(out.Vectors) != len(texts) {
		return nil, fmt.Errorf("embedder returned %d vectors for %d texts", len(out.Vectors), len(texts))
	}
	for _, v := range out.Vectors {
		if len(v) != EmbeddingDim {
			return nil, fmt.Errorf("embedder returned %d dimensions, want %d", len(v), EmbeddingDim)
		}
	}
	return out.Vectors, nil
}

// vectorLiteral formats a vector as a SereneDB array literal. It contains only numbers,
// so it is safe to put into SQL text.
func vectorLiteral(v []float32) (string, error) {
	var b strings.Builder
	b.WriteByte('[')
	for i, x := range v {
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return "", fmt.Errorf("embedding contains a non-finite value")
		}
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(strconv.FormatFloat(f, 'f', 6, 64))
	}
	fmt.Fprintf(&b, "]::FLOAT[%d]", EmbeddingDim)
	return b.String(), nil
}

// VectorLiteral formats a vector as a SereneDB array literal (numbers only, safe for SQL text).
func VectorLiteral(v []float32) (string, error) { return vectorLiteral(v) }
