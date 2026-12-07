package service

import (
	"context"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"
	"time"

	"skillsApi/internal/config"
	"skillsApi/internal/dto"
	"skillsApi/internal/pkg/storage"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

func TestCreateCleansUploadedImagesWhenDatabaseTransactionFails(t *testing.T) {
	databaseErr := errors.New("database transaction failed")
	repo := &postRepositoryStub{createErr: databaseErr}
	objectStorage := &postStorageStub{}
	svc := NewPostService(repo, objectStorage, config.Config{MaxImageSizeBytes: 10})

	_, err := svc.Create(context.Background(), uuid.New(), dto.CreatePostRequest{
		SkillID: 1, Type: "offer", Description: "Description",
	}, []PostImageInput{{Reader: strings.NewReader("image"), Size: 5}})

	if !errors.Is(err, databaseErr) {
		t.Fatalf("Create() error = %v, want %v", err, databaseErr)
	}
	if len(objectStorage.deletedURLs) != 1 || objectStorage.deletedURLs[0] != "https://objects.example/image-1.jpg" {
		t.Fatalf("deleted URLs = %v, want uploaded object URL", objectStorage.deletedURLs)
	}
}

func TestCreateRejectsMoreThanFiveImagesBeforeUploading(t *testing.T) {
	objectStorage := &postStorageStub{}
	svc := NewPostService(&postRepositoryStub{}, objectStorage, config.Config{MaxImageSizeBytes: 10})

	_, err := svc.Create(context.Background(), uuid.New(), dto.CreatePostRequest{
		SkillID: 1, Type: "offer", Description: "Description",
	}, make([]PostImageInput, 6))
	if err == nil {
		t.Fatal("Create() error = nil, want image count error")
	}
	if len(objectStorage.uploaded) != 0 {
		t.Fatalf("uploaded %d images before rejecting count", len(objectStorage.uploaded))
	}
}

type postRepositoryStub struct {
	createErr error
}

func (s *postRepositoryStub) CreateWithImages(context.Context, uuid.UUID, uuid.UUID, dto.CreatePostRequest, []string) error {
	return s.createErr
}
func (*postRepositoryStub) FindPost(context.Context, uuid.UUID, uuid.UUID) (repository.PostDetail, error) {
	return repository.PostDetail{}, nil
}
func (*postRepositoryStub) Search(context.Context, string, int32, int32) ([]repository.PostCard, error) {
	return nil, nil
}
func (*postRepositoryStub) UserPosts(context.Context, uuid.UUID, int32, int32) ([]repository.PostCard, error) {
	return nil, nil
}
func (*postRepositoryStub) UpdateDescription(context.Context, uuid.UUID, uuid.UUID, string) error {
	return nil
}
func (*postRepositoryStub) AddImages(context.Context, uuid.UUID, uuid.UUID, []string) error {
	return nil
}
func (*postRepositoryStub) RemoveImage(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (string, error) {
	return "", nil
}
func (*postRepositoryStub) Archive(context.Context, uuid.UUID, uuid.UUID, bool) ([]string, error) {
	return nil, nil
}
func (*postRepositoryStub) Like(context.Context, uuid.UUID, uuid.UUID) error   { return nil }
func (*postRepositoryStub) Unlike(context.Context, uuid.UUID, uuid.UUID) error { return nil }
func (*postRepositoryStub) Likes(context.Context, uuid.UUID, int32, int32) ([]repository.PostLike, error) {
	return nil, nil
}

type postStorageStub struct {
	uploaded    []string
	deletedURLs []string
}

func (*postStorageStub) EnsureBucket(context.Context) error { return nil }
func (s *postStorageStub) UploadImage(_ context.Context, _ string, _ io.Reader, size int64) (*storage.UploadedObject, error) {
	url := "https://objects.example/image-" + strconv.Itoa(len(s.uploaded)+1) + ".jpg"
	s.uploaded = append(s.uploaded, url)
	return &storage.UploadedObject{URL: url, Key: url, Size: size}, nil
}
func (*postStorageStub) GetObject(context.Context, string) (io.ReadCloser, string, int64, error) {
	return nil, "", 0, nil
}
func (*postStorageStub) GetPresignedURL(context.Context, string, time.Duration) (string, error) {
	return "", nil
}
func (*postStorageStub) DeleteByKey(context.Context, string) error  { return nil }
func (*postStorageStub) DeleteByURL(context.Context, string) error  { return nil }
func (*postStorageStub) DeleteFolder(context.Context, string) error { return nil }
func (s *postStorageStub) DeleteManyByURLs(_ context.Context, urls []string) error {
	s.deletedURLs = append(s.deletedURLs, urls...)
	return nil
}
func (*postStorageStub) Ping(context.Context) error { return nil }

var _ repository.PostRepository = (*postRepositoryStub)(nil)
var _ storage.ObjectStorage = (*postStorageStub)(nil)
