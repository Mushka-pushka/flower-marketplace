package handlers

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Mushka-pushka/flower-marketplace/backend/auth-service/internal/storage"
)

const (
	avatarURLPrefix = "/uploads/avatars/"
	maxAvatarBytes  = 5 << 20 // 5 MB
)

var errUnsupportedImage = errors.New("unsupported image type")

// allowedImageTypes maps detected MIME types to safe file extensions.
var allowedImageTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/gif":  ".gif",
	"image/webp": ".webp",
}

// saveAvatar stores the image via blob and returns its public URL.
func saveAvatar(ctx context.Context, blob storage.Blob, src io.Reader, userID uuid.UUID) (string, error) {
	// Читаем заголовок для определения MIME-типа
	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read avatar: %w", err)
	}
	head = head[:n]

	contentType := http.DetectContentType(head)
	ext, ok := allowedImageTypes[contentType]
	if !ok {
		return "", errUnsupportedImage
	}

	// Имя файла
	filename := fmt.Sprintf("%s-%d%s", userID, time.Now().UnixNano(), ext)

	// Собираем обратно тело файла (заголовок + остаток)
	body := io.MultiReader(bytes.NewReader(head), src)

	// Сохраняем в Blob (S3 или Local)
	// Внимание: если используешь S3, функция Put должна принимать размер.
	// Здесь мы передаем -1 (размер неизвестен), S3Blob должен уметь с этим работать.
	if err := blob.Put(ctx, filename, body, -1, contentType); err != nil {
		return "", fmt.Errorf("store avatar: %w", err)
	}

	return avatarURLPrefix + filename, nil
}

// removeAvatar deletes a previously stored avatar. It is best-effort.
func removeAvatar(ctx context.Context, blob storage.Blob, url string) {
	name, ok := strings.CutPrefix(url, avatarURLPrefix)
	if !ok {
		return
	}
	// filepath.Base prevents path traversal.
	if err := blob.Delete(ctx, filepath.Base(name)); err != nil {
		slog.Warn("failed to remove old avatar", "url", url, "error", err)
	}
}
