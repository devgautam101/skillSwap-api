package storage

import (
	"context"
	"io"
	"time"
)

type UploadedObject struct {
	Key         string
	URL         string
	ContentType string
	Size        int64
}

type ImageValidationError struct {
	Message string
}

func (e *ImageValidationError) Error() string { return e.Message }

type ObjectStorage interface {
	EnsureBucket(ctx context.Context) error
	UploadImage(ctx context.Context, folder string, r io.Reader, size int64) (*UploadedObject, error)
	GetObject(ctx context.Context, key string) (io.ReadCloser, string, int64, error)
	GetPresignedURL(ctx context.Context, key string, expiry time.Duration) (string, error)
	DeleteByKey(ctx context.Context, key string) error
	DeleteByURL(ctx context.Context, fileURL string) error
	DeleteManyByURLs(ctx context.Context, urls []string) error
	DeleteFolder(ctx context.Context, folder string) error
	Ping(ctx context.Context) error
}
