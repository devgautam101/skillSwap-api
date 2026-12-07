package handler

import (
	"context"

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

type SwapHandler struct {
	service   service.SwapService
	validator *apivalidator.Validator
}

func NewSwapHandler(swapService service.SwapService, requestValidator *apivalidator.Validator) *SwapHandler {
	return &SwapHandler{service: swapService, validator: requestValidator}
}

func (h *SwapHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	auth := middleware.RequireAuth(tokens, authRepository)
	app.Get("/api/v1/wallet", auth, h.wallet)
	app.Get("/api/v1/wallet/transactions", auth, h.transactions)
	app.Post("/api/v1/requests", auth, h.createRequest)
	app.Get("/api/v1/requests/mine", auth, h.myRequests)
	app.Get("/api/v1/requests/teaching", auth, h.teachingRequests)
	app.Get("/api/v1/requests/open", auth, h.openRequests)
	app.Get("/api/v1/requests/:id/candidates", auth, h.candidates)
	app.Post("/api/v1/requests/:id/accept", auth, h.accept)
	app.Post("/api/v1/requests/:id/complete", auth, h.complete)
	app.Post("/api/v1/requests/:id/cancel", auth, h.cancel)
	app.Post("/api/v1/ratings", auth, h.createRating)
	app.Get("/api/v1/ratings/pending", auth, h.pendingRatings)
	app.Get("/api/v1/users/:id/reviews", auth, h.reviews)
}

func (h *SwapHandler) wallet(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	wallet, err := h.service.Wallet(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "wallet loaded", wallet)
}

func (h *SwapHandler) transactions(c fiber.Ctx) error {
	var request dto.RequestPageQuery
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
	if request.Limit == 0 {
		request.Limit = 25
	}
	page, err := h.service.Transactions(c, userID, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "wallet transactions loaded", page.Transactions, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *SwapHandler) createRequest(c fiber.Ctx) error {
	var request dto.CreateSkillRequestDTO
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
	id, err := h.service.CreateRequest(c, userID, request)
	if err != nil {
		return err
	}
	return response.Created(c, "skill request created", fiber.Map{"id": id})
}

func (h *SwapHandler) myRequests(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	requests, err := h.service.MyRequests(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "your requests loaded", requests)
}

func (h *SwapHandler) teachingRequests(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	requests, err := h.service.TeachingRequests(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "teaching requests loaded", requests)
}

func (h *SwapHandler) openRequests(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	requests, err := h.service.OpenRequests(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "open requests loaded", requests)
}

func (h *SwapHandler) candidates(c fiber.Ctx) error {
	requestID, err := parsePostUUID(c.Params("id"), "request id")
	if err != nil {
		return err
	}
	var request dto.RequestPageQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	setPaginationDefaults(&request.Limit, &request.Offset)
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	page, err := h.service.Candidates(c, userID, requestID, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "request candidates loaded", page.Candidates, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *SwapHandler) accept(c fiber.Ctx) error {
	return h.transition(c, h.service.Accept, "request accepted")
}

func (h *SwapHandler) complete(c fiber.Ctx) error {
	return h.transition(c, h.service.Complete, "request completed")
}

func (h *SwapHandler) cancel(c fiber.Ctx) error {
	return h.transition(c, h.service.Cancel, "request cancelled")
}

func (h *SwapHandler) transition(c fiber.Ctx, action func(ctx context.Context, userID, requestID uuid.UUID) error, message string) error {
	requestID, err := parsePostUUID(c.Params("id"), "request id")
	if err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := action(c, userID, requestID); err != nil {
		return err
	}
	return response.OK(c, message, nil)
}

func (h *SwapHandler) createRating(c fiber.Ctx) error {
	var request dto.CreateRatingDTO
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
	id, err := h.service.CreateRating(c, userID, request)
	if err != nil {
		return err
	}
	return response.Created(c, "rating submitted", fiber.Map{"id": id})
}

func (h *SwapHandler) pendingRatings(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	pending, err := h.service.PendingRatings(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "pending ratings loaded", pending)
}

func (h *SwapHandler) reviews(c fiber.Ctx) error {
	userID, err := uuid.Parse(c.Params("id"))
	if err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_INPUT", "user id must be a UUID")
	}
	var request dto.RequestPageQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	setPaginationDefaults(&request.Limit, &request.Offset)
	page, err := h.service.Reviews(c, userID, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "user reviews loaded", page.Reviews, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}
