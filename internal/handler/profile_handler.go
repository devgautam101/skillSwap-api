package handler

import (
	"fmt"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/middleware"
	"skillsApi/internal/pkg/response"
	"skillsApi/internal/pkg/security"
	apivalidator "skillsApi/internal/pkg/validator"
	"skillsApi/internal/service"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

type ProfileHandler struct {
	service   service.ProfileService
	validator *apivalidator.Validator
	maxSize   int64
}

func NewProfileHandler(profileService service.ProfileService, requestValidator *apivalidator.Validator, maxImageSize int64) *ProfileHandler {
	return &ProfileHandler{service: profileService, validator: requestValidator, maxSize: maxImageSize}
}

func (h *ProfileHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	auth := middleware.RequireAuth(tokens, authRepository)
	app.Get("/api/v1/me", auth, h.getMe)
	app.Patch("/api/v1/me", auth, h.updateMe)
	app.Put("/api/v1/me/avatar", auth, h.uploadAvatar)
	app.Get("/api/v1/me/avatar", auth, h.getAvatar)
	app.Delete("/api/v1/me/avatar", auth, h.deleteAvatar)
	app.Get("/api/v1/users/:id", auth, h.getPublicProfile)
}

func (h *ProfileHandler) getMe(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	profile, err := h.service.GetMe(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "profile loaded", profile)
}

func (h *ProfileHandler) updateMe(c fiber.Ctx) error {
	var request dto.UpdateProfileRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	profile, err := h.service.UpdateProfile(c, userID, request)
	if err != nil {
		return err
	}
	return response.OK(c, "profile updated", profile)
}

func (h *ProfileHandler) uploadAvatar(c fiber.Ctx) error {
	file, err := c.FormFile("avatar")
	if err != nil {
		return domain.NewError(fiber.StatusBadRequest, "AVATAR_REQUIRED", "multipart file field avatar is required")
	}
	if file.Size <= 0 {
		return domain.NewError(fiber.StatusUnprocessableEntity, "IMAGE_SIZE_INVALID", "image file must not be empty")
	}
	if file.Size > h.maxSize {
		return domain.NewError(fiber.StatusRequestEntityTooLarge, "IMAGE_SIZE_INVALID", "image exceeds the allowed size")
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	source, err := file.Open()
	if err != nil {
		return fmt.Errorf("open uploaded avatar: %w", err)
	}
	defer source.Close()

	uploaded, err := h.service.UploadAvatar(c, userID, source, file.Size)
	if err != nil {
		return err
	}
	return response.OK(c, "avatar uploaded", fiber.Map{
		"url": uploaded.URL, "content_type": uploaded.ContentType, "size": uploaded.Size,
	})
}

func (h *ProfileHandler) getAvatar(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	profile, err := h.service.GetMe(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "avatar loaded", fiber.Map{"url": profile.AvatarURL})
}

func (h *ProfileHandler) deleteAvatar(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.DeleteAvatar(c, userID); err != nil {
		return err
	}
	return response.OK(c, "avatar deleted", nil)
}

func (h *ProfileHandler) getPublicProfile(c fiber.Ctx) error {
	userID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_INPUT", "user id must be a UUID")
	}
	profile, err := h.service.GetPublicProfile(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "public profile loaded", profile)
}
