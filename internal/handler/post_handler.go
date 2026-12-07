package handler

import (
	"fmt"
	"io"
	"mime/multipart"
	"strconv"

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

type PostHandler struct {
	service   service.PostService
	validator *apivalidator.Validator
	maxSize   int64
}

func NewPostHandler(postService service.PostService, requestValidator *apivalidator.Validator, maxImageSize int64) *PostHandler {
	return &PostHandler{service: postService, validator: requestValidator, maxSize: maxImageSize}
}

func (h *PostHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	auth := middleware.RequireAuth(tokens, authRepository)
	app.Post("/api/v1/posts", auth, h.create)
	app.Get("/api/v1/posts/search", auth, h.search)
	app.Get("/api/v1/users/:id/posts", auth, h.userPosts)
	app.Get("/api/v1/posts/:id/likes", auth, h.likes)
	app.Post("/api/v1/posts/:id/images", auth, h.addImages)
	app.Delete("/api/v1/posts/:id/images/:imageId", auth, h.removeImage)
	app.Patch("/api/v1/posts/:id", auth, h.update)
	app.Delete("/api/v1/posts/:id", auth, h.archive)
	app.Post("/api/v1/posts/:id/like", auth, h.like)
	app.Delete("/api/v1/posts/:id/like", auth, h.unlike)
	app.Get("/api/v1/posts/:id", auth, h.get)
}

func (h *PostHandler) create(c fiber.Ctx) error {
	form, err := c.MultipartForm()
	if err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_MULTIPART", "request must be multipart form data")
	}
	defer form.RemoveAll()

	skillID, err := strconv.ParseInt(c.FormValue("skill_id"), 10, 32)
	if err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_INPUT", "skill_id must be a positive integer")
	}
	request := dto.CreatePostRequest{
		SkillID: int32(skillID), Type: c.FormValue("type"), Description: c.FormValue("description"),
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	files := form.File["images"]
	if len(files) > 5 {
		return domain.NewError(fiber.StatusUnprocessableEntity, "IMAGE_COUNT_EXCEEDED", "a post may have no more than five images")
	}
	images, cleanup, err := h.openImages(files)
	if err != nil {
		return err
	}
	defer cleanup()

	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	postID, err := h.service.Create(c, userID, request, images)
	if err != nil {
		return err
	}
	return response.Created(c, "post created", fiber.Map{"id": postID})
}

func (h *PostHandler) search(c fiber.Ctx) error {
	var request dto.SearchPostsQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	setPaginationDefaults(&request.Limit, &request.Offset)
	page, err := h.service.Search(c, request.Query, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "posts found", page.Posts, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *PostHandler) userPosts(c fiber.Ctx) error {
	userID, err := parsePostUUID(c.Params("id"), "user id")
	if err != nil {
		return err
	}
	var request dto.PostPageQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	setPaginationDefaults(&request.Limit, &request.Offset)
	page, err := h.service.UserPosts(c, userID, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "user posts loaded", page.Posts, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *PostHandler) get(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	viewerID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	post, err := h.service.Get(c, postID, viewerID)
	if err != nil {
		return err
	}
	return response.OK(c, "post loaded", post)
}

func (h *PostHandler) update(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	var request dto.UpdatePostRequest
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
	if err := h.service.Update(c, postID, userID, request); err != nil {
		return err
	}
	return response.OK(c, "post updated", nil)
}

func (h *PostHandler) addImages(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	form, err := c.MultipartForm()
	if err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_MULTIPART", "request must be multipart form data")
	}
	defer form.RemoveAll()
	files := form.File["images"]
	if len(files) == 0 {
		return domain.NewError(fiber.StatusBadRequest, "IMAGES_REQUIRED", "at least one image is required")
	}
	if len(files) > 5 {
		return domain.NewError(fiber.StatusUnprocessableEntity, "IMAGE_COUNT_EXCEEDED", "a post may have no more than five images")
	}
	images, cleanup, err := h.openImages(files)
	if err != nil {
		return err
	}
	defer cleanup()

	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.AddImages(c, postID, userID, images); err != nil {
		return err
	}
	return response.OK(c, "post images added", nil)
}

func (h *PostHandler) removeImage(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	imageID, err := parsePostUUID(c.Params("imageId"), "image id")
	if err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.RemoveImage(c, postID, userID, imageID); err != nil {
		return err
	}
	return response.OK(c, "post image deleted", nil)
}

func (h *PostHandler) archive(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	purgeMedia := false
	if raw := c.Query("purge_media"); raw != "" {
		purgeMedia, err = strconv.ParseBool(raw)
		if err != nil {
			return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "purge_media must be true or false")
		}
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.Archive(c, postID, userID, purgeMedia); err != nil {
		return err
	}
	return response.OK(c, "post archived", nil)
}

func (h *PostHandler) like(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.Like(c, postID, userID); err != nil {
		return err
	}
	return response.OK(c, "post liked", nil)
}

func (h *PostHandler) unlike(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.Unlike(c, postID, userID); err != nil {
		return err
	}
	return response.OK(c, "post unliked", nil)
}

func (h *PostHandler) likes(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	var request dto.PostPageQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	setPaginationDefaults(&request.Limit, &request.Offset)
	page, err := h.service.Likes(c, postID, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "post likes loaded", page.Likes, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *PostHandler) openImages(files []*multipart.FileHeader) ([]service.PostImageInput, func(), error) {
	for _, file := range files {
		if file.Size <= 0 {
			return nil, func() {}, domain.NewError(fiber.StatusUnprocessableEntity, "IMAGE_SIZE_INVALID", "image file must not be empty")
		}
		if file.Size > h.maxSize {
			return nil, func() {}, domain.NewError(fiber.StatusRequestEntityTooLarge, "IMAGE_SIZE_INVALID", "image exceeds the allowed size")
		}
	}

	inputs := make([]service.PostImageInput, 0, len(files))
	var sources []io.ReadCloser
	cleanup := func() {
		for _, source := range sources {
			_ = source.Close()
		}
	}
	for _, file := range files {
		source, err := file.Open()
		if err != nil {
			cleanup()
			return nil, func() {}, fmt.Errorf("open uploaded post image: %w", err)
		}
		sources = append(sources, source)
		inputs = append(inputs, service.PostImageInput{Reader: source, Size: file.Size})
	}
	return inputs, cleanup, nil
}

func parsePostUUID(value, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(value)
	if err != nil {
		return uuid.Nil, domain.NewError(fiber.StatusBadRequest, "INVALID_INPUT", name+" must be a UUID")
	}
	return id, nil
}

func setPaginationDefaults(limit, offset *int32) {
	if *limit == 0 {
		*limit = 20
	}
	if *offset < 0 {
		*offset = 0
	}
}
