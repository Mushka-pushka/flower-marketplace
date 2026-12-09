package storage

import (
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
)

// LocalBlob keeps files in a directory on the local disk (development mode).
type LocalBlob struct{ dir string }

func NewLocalBlob(dir string) *LocalBlob { return &LocalBlob{dir: dir} }

func (l *LocalBlob) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) error {
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return fmt.Errorf("create upload dir: %w", err)
	}
	path := filepath.Join(l.dir, filepath.Base(key))
	dst, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create image file: %w", err)
	}
	if _, err := io.Copy(dst, r); err != nil {
		_ = dst.Close()
		_ = os.Remove(path)
		return fmt.Errorf("write image file: %w", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(path)
		return fmt.Errorf("close image file: %w", err)
	}
	return nil
}

func (l *LocalBlob) Get(_ context.Context, key string) (*Object, error) {
	f, err := os.Open(filepath.Join(l.dir, filepath.Base(key)))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		_ = f.Close()
		return nil, ErrNotFound
	}
	return &Object{
		Body:        f,
		Size:        st.Size(),
		ContentType: mime.TypeByExtension(filepath.Ext(key)),
		ModTime:     st.ModTime(),
	}, nil
}

func (l *LocalBlob) Delete(_ context.Context, key string) error {
	err := os.Remove(filepath.Join(l.dir, filepath.Base(key)))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}
