package handler

import (
	"strconv"
	"strings"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/middleware"
	"skillsApi/internal/pkg/response"
	"skillsApi/internal/pkg/security"
	apivalidator "skillsApi/internal/pkg/validator"
	"skillsApi/internal/service"

	"github.com/gofiber/fiber/v3"
)

type AdminHandler struct {
	service   service.AdminService
	validator *apivalidator.Validator
}

func NewAdminHandler(adminService service.AdminService, requestValidator *apivalidator.Validator) *AdminHandler {
	return &AdminHandler{service: adminService, validator: requestValidator}
}

func (h *AdminHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	admin := app.Group("/api/v1/admin",
		middleware.RequireAuth(tokens, authRepository),
		middleware.RequireAdmin(),
	)
	admin.Get("/stats", h.dashboard)
	admin.Get("/users", h.listUsers)
	admin.Get("/users/:id", h.userDetail)
	admin.Patch("/users/:id", h.updateUser)
	admin.Post("/users/:id/credits", h.adjustCredits)
	admin.Delete("/users/:id", h.deleteUser)
	admin.Post("/categories", h.createCategory)
	admin.Get("/skills", h.listSkills)
	admin.Patch("/skills/:id/approve", h.approveSkill)
	admin.Delete("/skills/:id", h.rejectSkill)
	admin.Get("/posts", h.listPosts)
	admin.Delete("/posts/:id", h.removePost)
	admin.Get("/leaderboard", h.leaderboard)
	admin.Get("/audit-logs", h.auditLogs)
}

func (h *AdminHandler) dashboard(c fiber.Ctx) error {
	stats, err := h.service.Dashboard(c)
	if err != nil {
		return err
	}
	return response.OK(c, "admin dashboard loaded", stats)
}

func (h *AdminHandler) listUsers(c fiber.Ctx) error {
	var request dto.AdminListUsersQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if request.Limit == 0 {
		request.Limit = 25
	}
	page, err := h.service.ListUsers(c, request)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "admin users loaded", page.Users, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *AdminHandler) userDetail(c fiber.Ctx) error {
	userID, err := parsePostUUID(c.Params("id"), "user id")
	if err != nil {
		return err
	}
	detail, err := h.service.UserDetail(c, userID)
	if err != nil {
		return err
	}
	return response.OK(c, "admin user detail loaded", detail)
}

func (h *AdminHandler) updateUser(c fiber.Ctx) error {
	targetID, err := parsePostUUID(c.Params("id"), "user id")
	if err != nil {
		return err
	}
	var request dto.AdminUpdateUserRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.UpdateUser(c, adminID, targetID, request); err != nil {
		return err
	}
	return response.OK(c, "user updated", nil)
}

func (h *AdminHandler) adjustCredits(c fiber.Ctx) error {
	targetID, err := parsePostUUID(c.Params("id"), "user id")
	if err != nil {
		return err
	}
	var request dto.AdminAdjustCreditsRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	balance, err := h.service.AdjustCredits(c, adminID, targetID, request)
	if err != nil {
		return err
	}
	return response.OK(c, "credits adjusted", fiber.Map{"balance": balance})
}

func (h *AdminHandler) deleteUser(c fiber.Ctx) error {
	targetID, err := parsePostUUID(c.Params("id"), "user id")
	if err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.DeleteUser(c, adminID, targetID); err != nil {
		return err
	}
	return response.OK(c, "user deleted", nil)
}

func (h *AdminHandler) listSkills(c fiber.Ctx) error {
	skills, err := h.service.ListSkills(c)
	if err != nil {
		return err
	}
	return response.OK(c, "admin skills loaded", skills)
}

func (h *AdminHandler) createCategory(c fiber.Ctx) error {
	var request dto.AdminCreateCategoryRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	request.Name = strings.TrimSpace(request.Name)
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	category, err := h.service.CreateCategory(c, adminID, request)
	if err != nil {
		return err
	}
	return response.Created(c, "skill category created", category)
}

func (h *AdminHandler) approveSkill(c fiber.Ctx) error {
	skillID, err := parsePositiveInt(c.Params("id"), "skill id")
	if err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.ApproveSkill(c, adminID, skillID); err != nil {
		return err
	}
	return response.OK(c, "skill approved", fiber.Map{"id": skillID})
}

func (h *AdminHandler) rejectSkill(c fiber.Ctx) error {
	skillID, err := parsePositiveInt(c.Params("id"), "skill id")
	if err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.RejectSkillSuggestion(c, adminID, skillID); err != nil {
		return err
	}
	return response.OK(c, "skill suggestion deleted", nil)
}

func (h *AdminHandler) listPosts(c fiber.Ctx) error {
	var request dto.AdminPaginationQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if request.Limit == 0 {
		request.Limit = 25
	}
	page, err := h.service.ListPosts(c, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "admin posts loaded", page.Posts, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func (h *AdminHandler) removePost(c fiber.Ctx) error {
	postID, err := parsePostUUID(c.Params("id"), "post id")
	if err != nil {
		return err
	}
	adminID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.RemovePost(c, adminID, postID); err != nil {
		return err
	}
	return response.OK(c, "post removed", nil)
}

func (h *AdminHandler) leaderboard(c fiber.Ctx) error {
	var request dto.AdminLeaderboardQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if request.Limit == 0 {
		request.Limit = 10
	}
	entries, err := h.service.Leaderboard(c, request.Limit)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "admin leaderboard loaded", entries, &response.Meta{Limit: int(request.Limit)})
}

func (h *AdminHandler) auditLogs(c fiber.Ctx) error {
	var request dto.AdminPaginationQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if request.Limit == 0 {
		request.Limit = 50
	}
	page, err := h.service.AuditLogs(c, request.Limit, request.Offset)
	if err != nil {
		return err
	}
	return response.OKWithMeta(c, "admin audit logs loaded", page.Logs, &response.Meta{
		Limit: int(request.Limit), Offset: int(request.Offset), HasMore: page.HasMore,
	})
}

func parsePositiveInt(value, name string) (int32, error) {
	id, err := strconv.ParseInt(value, 10, 32)
	if err != nil || id <= 0 {
		return 0, domain.NewError(fiber.StatusBadRequest, "INVALID_INPUT", name+" must be a positive integer")
	}
	return int32(id), nil
}
