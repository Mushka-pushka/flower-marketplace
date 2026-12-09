// Package storage saves uploaded files to disk.
package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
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

// ImageStorage stores product photos in a Blob.
type ImageStorage struct {
	blob      Blob
	urlPrefix string
}

// NewImageStorage creates a storage writing into blob and exposing files under urlPrefix.
func NewImageStorage(blob Blob, urlPrefix string) *ImageStorage {
	return &ImageStorage{blob: blob, urlPrefix: urlPrefix}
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

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	images := make([]models.ProductImage, 0, len(files))
	for i, header := range files {
		url, err := s.saveOne(ctx, productID, header, i)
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
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, url := range urls {
		name, ok := strings.CutPrefix(url, s.urlPrefix)
		if !ok {
			continue
		}
		// filepath.Base prevents path traversal.
		if err := s.blob.Delete(ctx, filepath.Base(name)); err != nil {
			slog.Warn("failed to remove image", "url", url, "error", err)
		}
	}
}

func (s *ImageStorage) saveOne(ctx context.Context, productID uuid.UUID, header *multipart.FileHeader, index int) (string, error) {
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

	contentType := http.DetectContentType(head)
	ext, ok := allowedTypes[contentType]
	if !ok {
		return "", ErrUnsupportedImage
	}

	filename := fmt.Sprintf("%s-%d-%d%s", productID, time.Now().UnixNano(), index, ext)
	body := io.MultiReader(bytes.NewReader(head), src)
	if err := s.blob.Put(ctx, filename, body, header.Size, contentType); err != nil {
		return "", err
	}
	return s.urlPrefix + filename, nil
}
