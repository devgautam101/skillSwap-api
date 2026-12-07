package handler

import (
	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/middleware"
	"skillsApi/internal/pkg/response"
	"skillsApi/internal/pkg/security"
	apivalidator "skillsApi/internal/pkg/validator"
	"skillsApi/internal/service"

	"github.com/gofiber/fiber/v3"
)

type FeedHandler struct {
	service   service.FeedService
	validator *apivalidator.Validator
}

func NewFeedHandler(feedService service.FeedService, requestValidator *apivalidator.Validator) *FeedHandler {
	return &FeedHandler{service: feedService, validator: requestValidator}
}

func (h *FeedHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	auth := middleware.RequireAuth(tokens, authRepository)
	app.Get("/api/v1/feed", auth, h.feed)
	app.Get("/api/v1/matches", auth, h.matches)
}

func (h *FeedHandler) feed(c fiber.Ctx) error {
	var request dto.FeedQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	page, err := h.service.Feed(c, userID, request)
	if err != nil {
		return err
	}
	limit := request.Limit
	if limit == 0 {
		limit = 20
	}
	return response.OKWithMeta(c, "feed loaded", page.Posts, &response.Meta{
		Limit: int(limit), NextCursor: page.NextCursor, HasMore: page.HasMore,
	})
}

func (h *FeedHandler) matches(c fiber.Ctx) error {
	var request dto.MatchesQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	page, err := h.service.Matches(c, userID, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	limit := request.Limit
	if limit == 0 {
		limit = 20
	}
	offset := request.Offset
	return response.OKWithMeta(c, "mutual matches loaded", page.Matches, &response.Meta{
		Limit: int(limit), Offset: int(offset), HasMore: page.HasMore,
	})
}
