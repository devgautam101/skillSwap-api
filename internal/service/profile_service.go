package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"skillsApi/internal/config"
	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/pkg/storage"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type ProfileService interface {
	GetMe(ctx context.Context, userID uuid.UUID) (repository.MyProfile, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, request dto.UpdateProfileRequest) (repository.MyProfile, error)
	UploadAvatar(ctx context.Context, userID uuid.UUID, reader io.Reader, size int64) (storage.UploadedObject, error)
	DeleteAvatar(ctx context.Context, userID uuid.UUID) error
	GetPublicProfile(ctx context.Context, userID uuid.UUID) (repository.PublicProfile, error)
}

type profileService struct {
	repo    repository.ProfileRepository
	storage storage.ObjectStorage
	cfg     config.Config
}

func NewProfileService(repo repository.ProfileRepository, objectStorage storage.ObjectStorage, cfg config.Config) ProfileService {
	return &profileService{repo: repo, storage: objectStorage, cfg: cfg}
}

func (s *profileService) GetMe(ctx context.Context, userID uuid.UUID) (repository.MyProfile, error) {
	return s.repo.GetMyProfile(ctx, userID)
}

func (s *profileService) UpdateProfile(ctx context.Context, userID uuid.UUID, request dto.UpdateProfileRequest) (repository.MyProfile, error) {
	if request.FullName == nil && request.Bio == nil && request.City == nil &&
		request.Country == nil && request.Timezone == nil {
		return repository.MyProfile{}, domain.NewError(422, "VALIDATION_ERROR", "at least one profile field must be provided")
	}
	if request.Timezone != nil {
		if _, err := time.LoadLocation(*request.Timezone); err != nil {
			return repository.MyProfile{}, &domain.Error{
				Status: 422, Code: "VALIDATION_ERROR", Message: "timezone is not a valid IANA time zone",
			}
		}
	}
	if err := s.repo.UpdateProfile(ctx, userID, request.FullName, request.Bio, request.City, request.Country, request.Timezone); err != nil {
		return repository.MyProfile{}, err
	}
	return s.repo.GetMyProfile(ctx, userID)
}

func (s *profileService) UploadAvatar(ctx context.Context, userID uuid.UUID, reader io.Reader, size int64) (storage.UploadedObject, error) {
	if size <= 0 || size > s.cfg.MaxImageSizeBytes {
		return storage.UploadedObject{}, domain.NewError(413, "IMAGE_SIZE_INVALID", "image exceeds the allowed size")
	}
	folder := fmt.Sprintf("avatars/%s", userID)
	uploaded, err := s.storage.UploadImage(ctx, folder, reader, size)
	if err != nil {
		var validationErr *storage.ImageValidationError
		if errors.As(err, &validationErr) {
			return storage.UploadedObject{}, domain.NewError(422, "INVALID_IMAGE", "image must be a valid JPEG, PNG, or WebP file")
		}
		return storage.UploadedObject{}, fmt.Errorf("upload avatar: %w", err)
	}
	previous, err := s.repo.ReplaceAvatar(ctx, userID, uploaded.URL)
	if err != nil {
		if cleanupErr := s.storage.DeleteByKey(ctx, uploaded.Key); cleanupErr != nil {
			slog.ErrorContext(ctx, "remove unreferenced avatar after profile update failure", slog.Any("error", cleanupErr))
		}
		return storage.UploadedObject{}, err
	}
	if previous.PreviousURL != nil && *previous.PreviousURL != "" && *previous.PreviousURL != uploaded.URL {
		if err := s.storage.DeleteByURL(ctx, *previous.PreviousURL); err != nil {
			slog.ErrorContext(ctx, "remove replaced avatar", slog.Any("error", err), slog.String("user_id", userID.String()))
		}
	}
	return *uploaded, nil
}

func (s *profileService) DeleteAvatar(ctx context.Context, userID uuid.UUID) error {
	previousURL, err := s.repo.ClearAvatar(ctx, userID)
	if err != nil {
		return err
	}
	if previousURL == nil || *previousURL == "" {
		if err := s.storage.DeleteFolder(ctx, fmt.Sprintf("avatars/%s", userID)); err != nil {
			slog.ErrorContext(ctx, "delete orphaned avatar objects", slog.Any("error", err), slog.String("user_id", userID.String()))
			return domain.NewError(502, "STORAGE_DELETE_FAILED", "avatar object storage cleanup failed")
		}
		return nil
	}
	if err := s.storage.DeleteByURL(ctx, *previousURL); err != nil {
		slog.ErrorContext(ctx, "delete avatar object after database update", slog.Any("error", err), slog.String("user_id", userID.String()))
		return domain.NewError(502, "STORAGE_DELETE_FAILED", "avatar reference was removed but object storage cleanup failed")
	}
	return nil
}

func (s *profileService) GetPublicProfile(ctx context.Context, userID uuid.UUID) (repository.PublicProfile, error) {
	profile, err := s.repo.GetPublicProfile(ctx, userID)
	if err != nil {
		var appErr *domain.Error
		if errors.As(err, &appErr) && appErr.Code == "NOT_FOUND" {
			return repository.PublicProfile{}, domain.NewError(404, "NOT_FOUND", "user profile not found")
		}
		return repository.PublicProfile{}, err
	}
	return profile, nil
}
