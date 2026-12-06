// Package storage saves uploaded files to disk.
package storage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/catalog-service/internal/models"
)

const (
	// MaxImagesPerProduct is the maximum number of photos of one product.
	MaxImagesPerProduct = 10
	// MaxImageBytes is the maximum size of one photo.
	MaxImageBytes = 5 << 20
)

// Errors describing invalid uploads.
var (
	ErrUnsupportedImage = errors.New("image must be a JPEG, PNG, GIF or WebP file")
	ErrTooManyImages    = fmt.Errorf("at most %d images are allowed", MaxImagesPerProduct)
	ErrImageTooLarge    = fmt.Errorf("image must be at most %d MB", MaxImageBytes>>20)
)

// allowedTypes maps detected MIME types to safe file extensions.
var allowedTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// ImageStorage stores product photos on the local disk.
type ImageStorage struct {
	dir       string
	urlPrefix string
}

// NewImageStorage creates a storage writing into dir and exposing files under urlPrefix.
func NewImageStorage(dir, urlPrefix string) *ImageStorage {
	return &ImageStorage{dir: dir, urlPrefix: urlPrefix}
}

// Save validates and stores the files. The first file becomes the main photo.
// If any file fails, the files already written are removed.
func (s *ImageStorage) Save(productID uuid.UUID, files []*multipart.FileHeader, now time.Time) ([]models.ProductImage, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if len(files) > MaxImagesPerProduct {
		return nil, ErrTooManyImages
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return nil, fmt.Errorf("create upload dir: %w", err)
	}

	images := make([]models.ProductImage, 0, len(files))
	for i, header := range files {
		url, err := s.saveOne(productID, header, i)
		if err != nil {
			for _, img := range images {
				s.Remove(img.ImageURL)
			}
			return nil, err
		}
		images = append(images, models.ProductImage{
			ID:        uuid.New(),
			ProductID: productID,
			ImageURL:  url,
			IsMain:    i == 0,
			SortOrder: i,
			CreatedAt: now,
		})
	}
	return images, nil
}

// Remove deletes stored files by their URLs. It is best-effort.
func (s *ImageStorage) Remove(urls ...string) {
	for _, url := range urls {
		name, ok := strings.CutPrefix(url, s.urlPrefix)
		if !ok {
			continue
		}
		// filepath.Base prevents path traversal.
		if err := os.Remove(filepath.Join(s.dir, filepath.Base(name))); err != nil && !errors.Is(err, os.ErrNotExist) {
			slog.Warn("failed to remove image", "url", url, "error", err)
		}
	}
}

func (s *ImageStorage) saveOne(productID uuid.UUID, header *multipart.FileHeader, index int) (string, error) {
	if header.Size > MaxImageBytes {
		return "", ErrImageTooLarge
	}

	src, err := header.Open()
	if err != nil {
		return "", fmt.Errorf("open upload: %w", err)
	}
	defer src.Close()

	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read upload: %w", err)
	}
	head = head[:n]

	ext, ok := allowedTypes[http.DetectContentType(head)]
	if !ok {
		return "", ErrUnsupportedImage
	}

	filename := fmt.Sprintf("%s-%d-%d%s", productID, time.Now().UnixNano(), index, ext)
	path := filepath.Join(s.dir, filename)

	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", fmt.Errorf("create image file: %w", err)
	}
	if _, err := io.Copy(dst, io.MultiReader(bytes.NewReader(head), src)); err != nil {
		_ = dst.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("write image file: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("close image file: %w", err)
	}
	return s.urlPrefix + filename, nil
}
