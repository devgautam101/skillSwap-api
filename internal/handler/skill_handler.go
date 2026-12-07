package handler

import (
	"strconv"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/middleware"
	"skillsApi/internal/pkg/response"
	"skillsApi/internal/pkg/security"
	apivalidator "skillsApi/internal/pkg/validator"
	"skillsApi/internal/service"

	"github.com/gofiber/fiber/v3"
)

type SkillHandler struct {
	service   service.SkillService
	validator *apivalidator.Validator
}

func NewSkillHandler(skillService service.SkillService, requestValidator *apivalidator.Validator) *SkillHandler {
	return &SkillHandler{service: skillService, validator: requestValidator}
}

func (h *SkillHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	skills := app.Group("/api/v1/skills")
	skills.Get("/categories", h.categories)
	skills.Get("/autocomplete", h.autocomplete)

	auth := middleware.RequireAuth(tokens, authRepository)
	app.Post("/api/v1/skills/suggest", auth, h.suggest)
	app.Get("/api/v1/me/skills/form", auth, h.form)
	app.Put("/api/v1/me/skills/offered", auth, h.upsertOffered)
	app.Delete("/api/v1/me/skills/offered/:skillId", auth, h.deleteOffered)
	app.Put("/api/v1/me/skills/wanted", auth, h.upsertWanted)
	app.Delete("/api/v1/me/skills/wanted/:skillId", auth, h.deleteWanted)
}

func (h *SkillHandler) categories(c fiber.Ctx) error {
	categories, err := h.service.Categories(c)
	if err != nil {
		return err
	}
	return response.OK(c, "skill catalog loaded", fiber.Map{
		"categories":   categories,
		"skill_levels": []string{"beginner", "intermediate", "advanced", "expert"},
		"post_types":   []string{"offer", "request"},
	})
}

func (h *SkillHandler) autocomplete(c fiber.Ctx) error {
	var request dto.AutocompleteQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	skills, err := h.service.Autocomplete(c, request.Query)
	if err != nil {
		return err
	}
	return response.OK(c, "skills found", skills)
}

func (h *SkillHandler) suggest(c fiber.Ctx) error {
	var request dto.SuggestSkillRequest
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
	id, err := h.service.Suggest(c, userID, request)
	if err != nil {
		return err
	}
	return response.Created(c, "skill suggestion submitted", fiber.Map{"id": id, "approved": false})
}

func (h *SkillHandler) form(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	skills, err := h.service.GetForm(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "skill form loaded", skills)
}

func (h *SkillHandler) upsertOffered(c fiber.Ctx) error {
	var request dto.UpsertOfferedSkillRequest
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
	if err := h.service.UpsertOffered(c, userID, request); err != nil {
		return err
	}
	return response.OK(c, "offered skill saved", nil)
}

func (h *SkillHandler) deleteOffered(c fiber.Ctx) error {
	skillID, err := parseSkillID(c.Params("skillId"))
	if err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.DeleteOffered(c, userID, skillID); err != nil {
		return err
	}
	return response.OK(c, "offered skill removed", nil)
}

func (h *SkillHandler) upsertWanted(c fiber.Ctx) error {
	var request dto.UpsertWantedSkillRequest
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
	if err := h.service.UpsertWanted(c, userID, request); err != nil {
		return err
	}
	return response.OK(c, "wanted skill saved", nil)
}

func (h *SkillHandler) deleteWanted(c fiber.Ctx) error {
	skillID, err := parseSkillID(c.Params("skillId"))
	if err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.DeleteWanted(c, userID, skillID); err != nil {
		return err
	}
	return response.OK(c, "wanted skill removed", nil)
}

func parseSkillID(value string) (int32, error) {
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil || id <= 0 {
		return 0, domain.NewError(fiber.StatusBadRequest, "INVALID_INPUT", "skill id must be a positive integer")
	}
	return int32(id), nil
}
