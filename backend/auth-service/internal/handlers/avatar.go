package handlers

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	avatarDir       = "uploads/avatars"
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

// saveAvatar stores the image on disk and returns its public URL.
// The type is detected from the file content, never from client-provided metadata.
func saveAvatar(src io.Reader, userID uuid.UUID) (string, error) {
	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read avatar: %w", err)
	}
	head = head[:n]

	ext, ok := allowedImageTypes[http.DetectContentType(head)]
	if !ok {
		return "", errUnsupportedImage
	}

	if err := os.MkdirAll(avatarDir, 0o755); err != nil {
		return "", fmt.Errorf("create upload dir: %w", err)
	}

	filename := fmt.Sprintf("%s-%d%s", userID, time.Now().UnixNano(), ext)
	path := filepath.Join(avatarDir, filename)

	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", fmt.Errorf("create avatar file: %w", err)
	}

	if _, err := io.Copy(dst, io.MultiReader(bytes.NewReader(head), src)); err != nil {
		_ = dst.Close()
		_ = os.Remove(path)
		return "", fmt.Errorf("write avatar file: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(path)
		return "", fmt.Errorf("close avatar file: %w", err)
	}

	return avatarURLPrefix + filename, nil
}

// removeAvatar deletes a previously stored avatar. It is best-effort.
func removeAvatar(url string) {
	name, ok := strings.CutPrefix(url, avatarURLPrefix)
	if !ok {
		return
	}
	// filepath.Base prevents path traversal.
	if err := os.Remove(filepath.Join(avatarDir, filepath.Base(name))); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Warn("failed to remove old avatar", "error", err)
	}
}
