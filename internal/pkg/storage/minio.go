package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"

	"skillsApi/internal/config"

	"github.com/google/uuid"
	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

var folderSegment = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

type minioStorage struct {
	client     *minio.Client
	bucket     string
	publicBase *url.URL
	maxImage   int64
}

func NewMinIO(cfg config.Config) (ObjectStorage, error) {
	publicBase, err := url.Parse(strings.TrimRight(cfg.MinIOPublicBaseURL, "/"))
	if err != nil || publicBase.Scheme == "" || publicBase.Host == "" {
		return nil, errors.New("MINIO_PUBLIC_BASE_URL must be an absolute URL")
	}
	client, err := minio.New(cfg.MinIOEndpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.MinIOAccessKey, cfg.MinIOSecretKey, ""),
		Secure: cfg.MinIOUseSSL,
	})
	if err != nil {
		return nil, fmt.Errorf("create MinIO client: %w", err)
	}
	return &minioStorage{
		client: client, bucket: cfg.MinIOBucket, publicBase: publicBase, maxImage: cfg.MaxImageSizeBytes,
	}, nil
}

func (s *minioStorage) EnsureBucket(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check MinIO bucket: %w", err)
	}
	if !exists {
		if err := s.client.MakeBucket(ctx, s.bucket, minio.MakeBucketOptions{}); err != nil {
			return fmt.Errorf("create MinIO bucket: %w", err)
		}
	}

	policy, err := json.Marshal(map[string]any{
		"Version": "2012-10-17",
		"Statement": []map[string]any{{
			"Effect":    "Allow",
			"Principal": map[string]string{"AWS": "*"},
			"Action":    []string{"s3:GetObject"},
			"Resource":  []string{fmt.Sprintf("arn:aws:s3:::%s/*", s.bucket)},
		}},
	})
	if err != nil {
		return fmt.Errorf("encode MinIO bucket policy: %w", err)
	}
	if err := s.client.SetBucketPolicy(ctx, s.bucket, string(policy)); err != nil {
		return fmt.Errorf("set MinIO bucket read policy: %w", err)
	}
	return nil
}

func (s *minioStorage) UploadImage(ctx context.Context, folder string, source io.Reader, size int64) (*UploadedObject, error) {
	if size <= 0 || size > s.maxImage {
		return nil, &ImageValidationError{Message: fmt.Sprintf("image size must be between 1 and %d bytes", s.maxImage)}
	}
	if err := validateFolder(folder); err != nil {
		return nil, &ImageValidationError{Message: err.Error()}
	}

	header := make([]byte, 512)
	n, err := io.ReadFull(source, header)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, fmt.Errorf("read image header: %w", err)
	}
	if n == 0 {
		return nil, &ImageValidationError{Message: "image is empty"}
	}

	contentType := http.DetectContentType(header[:n])
	extension, ok := map[string]string{
		"image/jpeg": ".jpg",
		"image/png":  ".png",
		"image/webp": ".webp",
	}[contentType]
	if !ok {
		return nil, &ImageValidationError{Message: fmt.Sprintf("unsupported image content type %q", contentType)}
	}

	key := path.Join(folder, uuid.NewString()+extension)
	reader := io.MultiReader(bytes.NewReader(header[:n]), source)
	_, err = s.client.PutObject(ctx, s.bucket, key, reader, size, minio.PutObjectOptions{
		ContentType:  contentType,
		CacheControl: "public, max-age=31536000, immutable",
	})
	if err != nil {
		return nil, fmt.Errorf("upload image to MinIO: %w", err)
	}
	return &UploadedObject{
		Key: key, URL: s.publicURL(key), ContentType: contentType, Size: size,
	}, nil
}

func (s *minioStorage) GetObject(ctx context.Context, key string) (io.ReadCloser, string, int64, error) {
	if err := validateObjectKey(key); err != nil {
		return nil, "", 0, err
	}
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, "", 0, fmt.Errorf("get object from MinIO: %w", err)
	}
	info, err := object.Stat()
	if err != nil {
		_ = object.Close()
		return nil, "", 0, fmt.Errorf("stat MinIO object: %w", err)
	}
	return object, info.ContentType, info.Size, nil
}

func (s *minioStorage) GetPresignedURL(ctx context.Context, key string, expiry time.Duration) (string, error) {
	if err := validateObjectKey(key); err != nil {
		return "", err
	}
	if expiry <= 0 || expiry > 7*24*time.Hour {
		return "", errors.New("presigned URL expiry must be within 7 days")
	}
	u, err := s.client.PresignedGetObject(ctx, s.bucket, key, expiry, nil)
	if err != nil {
		return "", fmt.Errorf("create MinIO presigned URL: %w", err)
	}
	return u.String(), nil
}

func (s *minioStorage) DeleteByKey(ctx context.Context, key string) error {
	if err := validateObjectKey(key); err != nil {
		return err
	}
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return fmt.Errorf("delete MinIO object: %w", err)
	}
	return nil
}

func (s *minioStorage) DeleteByURL(ctx context.Context, fileURL string) error {
	key, err := s.keyFromURL(fileURL)
	if err != nil {
		return err
	}
	return s.DeleteByKey(ctx, key)
}

func (s *minioStorage) DeleteManyByURLs(ctx context.Context, urls []string) error {
	var deleteErrors []error
	for _, fileURL := range urls {
		if strings.TrimSpace(fileURL) == "" {
			continue
		}
		if err := s.DeleteByURL(ctx, fileURL); err != nil {
			deleteErrors = append(deleteErrors, err)
		}
	}
	return errors.Join(deleteErrors...)
}

func (s *minioStorage) DeleteFolder(ctx context.Context, folder string) error {
	if err := validateFolder(folder); err != nil {
		return err
	}
	prefix := strings.TrimRight(folder, "/") + "/"
	var deleteErrors []error
	for object := range s.client.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{
		Prefix: prefix, Recursive: true,
	}) {
		if object.Err != nil {
			deleteErrors = append(deleteErrors, fmt.Errorf("list MinIO object: %w", object.Err))
			continue
		}
		if err := s.DeleteByKey(ctx, object.Key); err != nil {
			deleteErrors = append(deleteErrors, err)
		}
	}
	return errors.Join(deleteErrors...)
}

func (s *minioStorage) Ping(ctx context.Context) error {
	exists, err := s.client.BucketExists(ctx, s.bucket)
	if err != nil {
		return fmt.Errorf("check MinIO health: %w", err)
	}
	if !exists {
		return errors.New("MinIO bucket does not exist")
	}
	return nil
}

func (s *minioStorage) publicURL(key string) string {
	u := *s.publicBase
	u.Path = strings.TrimRight(u.Path, "/") + "/" + key
	return u.String()
}

func (s *minioStorage) keyFromURL(fileURL string) (string, error) {
	u, err := url.Parse(fileURL)
	if err != nil {
		return "", fmt.Errorf("parse object URL: %w", err)
	}
	if !strings.EqualFold(u.Host, s.publicBase.Host) || !strings.EqualFold(u.Scheme, s.publicBase.Scheme) {
		return "", errors.New("object URL is outside the configured public base URL")
	}
	basePath := strings.TrimRight(s.publicBase.Path, "/") + "/"
	if !strings.HasPrefix(u.Path, basePath) {
		return "", errors.New("object URL is outside the configured bucket path")
	}
	key, err := url.PathUnescape(strings.TrimPrefix(u.Path, basePath))
	if err != nil {
		return "", fmt.Errorf("decode object URL path: %w", err)
	}
	return key, validateObjectKey(key)
}

func validateFolder(folder string) error {
	if folder == "" || strings.Contains(folder, "\\") || path.IsAbs(folder) {
		return errors.New("invalid object folder")
	}
	for _, segment := range strings.Split(folder, "/") {
		if segment == "" || segment == "." || segment == ".." || !folderSegment.MatchString(segment) {
			return errors.New("invalid object folder")
		}
	}
	return nil
}

func validateObjectKey(key string) error {
	if key == "" || strings.Contains(key, "\\") || path.IsAbs(key) {
		return errors.New("invalid object key")
	}
	segments := strings.Split(key, "/")
	for i, segment := range segments {
		if segment == "" || segment == "." || segment == ".." {
			return errors.New("invalid object key")
		}
		if i == len(segments)-1 {
			extension := path.Ext(segment)
			name := strings.TrimSuffix(segment, extension)
			if !folderSegment.MatchString(name) || (extension != ".jpg" && extension != ".png" && extension != ".webp") {
				return errors.New("invalid object key")
			}
			continue
		}
		if !folderSegment.MatchString(segment) {
			return errors.New("invalid object key")
		}
	}
	return nil
}
