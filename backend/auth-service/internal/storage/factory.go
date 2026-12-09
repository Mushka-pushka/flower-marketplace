package storage

import (
	"context"
	"fmt"
	"os"
	"strings"
)

// NewBlobFromEnv picks the storage by STORAGE_DRIVER: "local" (default) or "s3".
func NewBlobFromEnv(ctx context.Context, localDir, s3Prefix string) (Blob, error) {
	switch strings.ToLower(os.Getenv("STORAGE_DRIVER")) {
	case "", "local":
		return NewLocalBlob(localDir), nil
	case "s3":
		endpoint := os.Getenv("S3_ENDPOINT")
		accessKey := os.Getenv("S3_ACCESS_KEY")
		secretKey := os.Getenv("S3_SECRET_KEY")
		bucket := os.Getenv("S3_BUCKET")
		if endpoint == "" || accessKey == "" || secretKey == "" || bucket == "" {
			return nil, fmt.Errorf("S3_ENDPOINT, S3_ACCESS_KEY, S3_SECRET_KEY and S3_BUCKET are required for STORAGE_DRIVER=s3")
		}
		useSSL := strings.EqualFold(os.Getenv("S3_USE_SSL"), "true")
		return NewS3Blob(ctx, endpoint, accessKey, secretKey, bucket, s3Prefix, useSSL)
	default:
		return nil, fmt.Errorf("unknown STORAGE_DRIVER %q (use local or s3)", os.Getenv("STORAGE_DRIVER"))
	}
}
