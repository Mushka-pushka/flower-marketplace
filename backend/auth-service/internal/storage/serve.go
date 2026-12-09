package storage

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// ServeHandler serves files from blob under urlPrefix (for example "/uploads/products/").
func ServeHandler(blob Blob, urlPrefix string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(r.URL.Path, urlPrefix)
		if name == "" || name == "." || name != path.Base(name) {
			http.NotFound(w, r)
			return
		}

		obj, err := blob.Get(r.Context(), name)
		if errors.Is(err, ErrNotFound) {
			http.NotFound(w, r)
			return
		}
		if err != nil {
			slog.Error("failed to read upload", "name", name, "error", err)
			http.Error(w, "storage unavailable", http.StatusBadGateway)
			return
		}
		defer obj.Body.Close()

		contentType := obj.ContentType
		if contentType == "" {
			contentType = "application/octet-stream"
		}
		h := w.Header()
		h.Set("Content-Type", contentType)
		h.Set("Content-Length", strconv.FormatInt(obj.Size, 10))
		h.Set("Last-Modified", obj.ModTime.UTC().Format(http.TimeFormat))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "public, max-age=86400")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			_, _ = io.Copy(w, obj.Body)
		}
	})
}
