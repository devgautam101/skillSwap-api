package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"

	"skillsApi/internal/config"
	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/pkg/storage"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type PostImageInput struct {
	Reader io.Reader
	Size   int64
}

type PostPage struct {
	Posts   []repository.PostCard
	HasMore bool
}

type PostLikePage struct {
	Likes   []repository.PostLike
	HasMore bool
}

type PostService interface {
	Create(ctx context.Context, userID uuid.UUID, request dto.CreatePostRequest, images []PostImageInput) (uuid.UUID, error)
	Get(ctx context.Context, postID, viewerID uuid.UUID) (repository.PostDetail, error)
	Search(ctx context.Context, query string, limit, offset int32) (PostPage, error)
	UserPosts(ctx context.Context, targetUser uuid.UUID, limit, offset int32) (PostPage, error)
	Update(ctx context.Context, postID, userID uuid.UUID, request dto.UpdatePostRequest) error
	AddImages(ctx context.Context, postID, userID uuid.UUID, images []PostImageInput) error
	RemoveImage(ctx context.Context, postID, userID, imageID uuid.UUID) error
	Archive(ctx context.Context, postID, userID uuid.UUID, purgeMedia bool) error
	Like(ctx context.Context, postID, userID uuid.UUID) error
	Unlike(ctx context.Context, postID, userID uuid.UUID) error
	Likes(ctx context.Context, postID uuid.UUID, limit, offset int32) (PostLikePage, error)
}

type postService struct {
	repo    repository.PostRepository
	storage storage.ObjectStorage
	cfg     config.Config
}

func NewPostService(repo repository.PostRepository, objectStorage storage.ObjectStorage, cfg config.Config) PostService {
	return &postService{repo: repo, storage: objectStorage, cfg: cfg}
}

func (s *postService) Create(ctx context.Context, userID uuid.UUID, request dto.CreatePostRequest, images []PostImageInput) (uuid.UUID, error) {
	request.Description = strings.TrimSpace(request.Description)
	if len(images) > 5 {
		return uuid.Nil, domain.NewError(422, "IMAGE_COUNT_EXCEEDED", "a post may have no more than five images")
	}
	if request.Description == "" {
		return uuid.Nil, domain.NewError(422, "VALIDATION_ERROR", "post description is required")
	}

	postID := uuid.New()
	uploaded, err := s.uploadImages(ctx, userID, postID, images)
	if err != nil {
		return uuid.Nil, err
	}
	imageURLs := uploadedURLs(uploaded)
	if err := s.repo.CreateWithImages(ctx, postID, userID, request, imageURLs); err != nil {
		s.cleanupUploaded(ctx, imageURLs, userID, postID)
		return uuid.Nil, err
	}
	return postID, nil
}

func (s *postService) Get(ctx context.Context, postID, viewerID uuid.UUID) (repository.PostDetail, error) {
	return s.repo.FindPost(ctx, postID, viewerID)
}

func (s *postService) Search(ctx context.Context, query string, limit, offset int32) (PostPage, error) {
	rows, err := s.repo.Search(ctx, strings.TrimSpace(query), limit+1, offset)
	if err != nil {
		return PostPage{}, err
	}
	return trimPostPage(rows, limit), nil
}

func (s *postService) UserPosts(ctx context.Context, targetUser uuid.UUID, limit, offset int32) (PostPage, error) {
	rows, err := s.repo.UserPosts(ctx, targetUser, limit+1, offset)
	if err != nil {
		return PostPage{}, err
	}
	return trimPostPage(rows, limit), nil
}

func (s *postService) Update(ctx context.Context, postID, userID uuid.UUID, request dto.UpdatePostRequest) error {
	request.Description = strings.TrimSpace(request.Description)
	if request.Description == "" {
		return domain.NewError(422, "VALIDATION_ERROR", "post description is required")
	}
	return s.repo.UpdateDescription(ctx, postID, userID, request.Description)
}

func (s *postService) AddImages(ctx context.Context, postID, userID uuid.UUID, images []PostImageInput) error {
	if len(images) == 0 {
		return domain.NewError(400, "IMAGES_REQUIRED", "at least one image is required")
	}
	if len(images) > 5 {
		return domain.NewError(422, "IMAGE_COUNT_EXCEEDED", "a post may have no more than five images")
	}
	uploaded, err := s.uploadImages(ctx, userID, postID, images)
	if err != nil {
		return err
	}
	imageURLs := uploadedURLs(uploaded)
	if err := s.repo.AddImages(ctx, postID, userID, imageURLs); err != nil {
		s.cleanupUploaded(ctx, imageURLs, userID, postID)
		return err
	}
	return nil
}

func (s *postService) RemoveImage(ctx context.Context, postID, userID, imageID uuid.UUID) error {
	imageURL, err := s.repo.RemoveImage(ctx, postID, userID, imageID)
	if err != nil {
		return err
	}
	if err := s.storage.DeleteByURL(ctx, imageURL); err != nil {
		slog.ErrorContext(ctx, "delete post image after database update", slog.Any("error", err),
			slog.String("post_id", postID.String()), slog.String("image_id", imageID.String()))
		return domain.NewError(502, "STORAGE_DELETE_FAILED", "image reference was removed but object storage cleanup failed")
	}
	return nil
}

func (s *postService) Archive(ctx context.Context, postID, userID uuid.UUID, purgeMedia bool) error {
	imageURLs, err := s.repo.Archive(ctx, postID, userID, purgeMedia)
	if err != nil {
		return err
	}
	if purgeMedia && len(imageURLs) > 0 {
		if err := s.storage.DeleteManyByURLs(ctx, imageURLs); err != nil {
			slog.ErrorContext(ctx, "delete archived post images after database update", slog.Any("error", err),
				slog.String("post_id", postID.String()))
			return domain.NewError(502, "STORAGE_DELETE_FAILED", "post was archived but object storage cleanup failed")
		}
	}
	return nil
}

func (s *postService) Like(ctx context.Context, postID, userID uuid.UUID) error {
	return s.repo.Like(ctx, postID, userID)
}

func (s *postService) Unlike(ctx context.Context, postID, userID uuid.UUID) error {
	return s.repo.Unlike(ctx, postID, userID)
}

func (s *postService) Likes(ctx context.Context, postID uuid.UUID, limit, offset int32) (PostLikePage, error) {
	rows, err := s.repo.Likes(ctx, postID, limit+1, offset)
	if err != nil {
		return PostLikePage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return PostLikePage{Likes: rows, HasMore: hasMore}, nil
}

func (s *postService) uploadImages(ctx context.Context, userID, postID uuid.UUID, images []PostImageInput) ([]*storage.UploadedObject, error) {
	uploaded := make([]*storage.UploadedObject, 0, len(images))
	folder := fmt.Sprintf("posts/%s/%s", userID, postID)
	for _, image := range images {
		if image.Size <= 0 || image.Size > s.cfg.MaxImageSizeBytes {
			s.cleanupUploaded(ctx, uploadedURLs(uploaded), userID, postID)
			return nil, domain.NewError(413, "IMAGE_SIZE_INVALID", "image must be non-empty and within the configured size limit")
		}
		object, err := s.storage.UploadImage(ctx, folder, image.Reader, image.Size)
		if err != nil {
			s.cleanupUploaded(ctx, uploadedURLs(uploaded), userID, postID)
			var validationErr *storage.ImageValidationError
			if errors.As(err, &validationErr) {
				return nil, domain.NewError(422, "INVALID_IMAGE", "image must be a valid JPEG, PNG, or WebP file")
			}
			return nil, fmt.Errorf("upload post image: %w", err)
		}
		uploaded = append(uploaded, object)
	}
	return uploaded, nil
}

func (s *postService) cleanupUploaded(ctx context.Context, urls []string, userID, postID uuid.UUID) {
	if len(urls) == 0 {
		return
	}
	if err := s.storage.DeleteManyByURLs(ctx, urls); err != nil {
		slog.ErrorContext(ctx, "remove unreferenced post images", slog.Any("error", err),
			slog.String("user_id", userID.String()), slog.String("post_id", postID.String()))
	}
}

func uploadedURLs(objects []*storage.UploadedObject) []string {
	urls := make([]string, 0, len(objects))
	for _, object := range objects {
		urls = append(urls, object.URL)
	}
	return urls
}

func trimPostPage(rows []repository.PostCard, limit int32) PostPage {
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return PostPage{Posts: rows, HasMore: hasMore}
}
