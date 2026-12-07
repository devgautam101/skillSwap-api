package service

import (
	"context"
	"log/slog"
	"strings"
	"unicode/utf8"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/pkg/storage"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type AdminUserPage struct {
	Users   []repository.AdminUser
	HasMore bool
}

type AdminPostPage struct {
	Posts   []repository.AdminPost
	HasMore bool
}

type AdminAuditPage struct {
	Logs    []repository.AdminAuditLog
	HasMore bool
}

type AdminUserFullDetail struct {
	repository.AdminUserDetail
	OfferedSkills      []repository.SkillSummary      `json:"offered_skills"`
	WantedSkills       []repository.SkillSummary      `json:"wanted_skills"`
	RecentTransactions []repository.CreditTransaction `json:"recent_transactions"`
}

type AdminService interface {
	Dashboard(ctx context.Context) (repository.AdminStats, error)
	ListUsers(ctx context.Context, request dto.AdminListUsersQuery) (AdminUserPage, error)
	UserDetail(ctx context.Context, userID uuid.UUID) (AdminUserFullDetail, error)
	UpdateUser(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminUpdateUserRequest) error
	AdjustCredits(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminAdjustCreditsRequest) (int32, error)
	DeleteUser(ctx context.Context, adminID, targetUserID uuid.UUID) error
	ListSkills(ctx context.Context) ([]repository.AdminSkill, error)
	CreateCategory(ctx context.Context, adminID uuid.UUID, request dto.AdminCreateCategoryRequest) (repository.AdminCategory, error)
	ApproveSkill(ctx context.Context, adminID uuid.UUID, skillID int32) error
	RejectSkillSuggestion(ctx context.Context, adminID uuid.UUID, skillID int32) error
	ListPosts(ctx context.Context, limit, offset int32) (AdminPostPage, error)
	RemovePost(ctx context.Context, adminID, postID uuid.UUID) error
	Leaderboard(ctx context.Context, limit int32) ([]repository.AdminLeaderboardEntry, error)
	AuditLogs(ctx context.Context, limit, offset int32) (AdminAuditPage, error)
}

type adminService struct {
	repo    repository.AdminRepository
	skills  repository.SkillRepository
	wallet  repository.WalletRepository
	storage storage.ObjectStorage
}

func NewAdminService(repo repository.AdminRepository, skills repository.SkillRepository, wallet repository.WalletRepository, objectStorage storage.ObjectStorage) AdminService {
	return &adminService{repo: repo, skills: skills, wallet: wallet, storage: objectStorage}
}

func (s *adminService) Dashboard(ctx context.Context) (repository.AdminStats, error) {
	return s.repo.Dashboard(ctx)
}

func (s *adminService) ListUsers(ctx context.Context, request dto.AdminListUsersQuery) (AdminUserPage, error) {
	limit := request.Limit
	if limit == 0 {
		limit = 25
	}
	request.Search = strings.TrimSpace(request.Search)
	rows, err := s.repo.ListUsers(ctx, request, limit+1, request.Offset)
	if err != nil {
		return AdminUserPage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return AdminUserPage{Users: rows, HasMore: hasMore}, nil
}

func (s *adminService) UserDetail(ctx context.Context, userID uuid.UUID) (AdminUserFullDetail, error) {
	detail, err := s.repo.UserDetail(ctx, userID)
	if err != nil {
		return AdminUserFullDetail{}, err
	}
	offered, err := s.skills.GetOffered(ctx, userID)
	if err != nil {
		return AdminUserFullDetail{}, err
	}
	wanted, err := s.skills.GetWanted(ctx, userID)
	if err != nil {
		return AdminUserFullDetail{}, err
	}
	transactions, err := s.wallet.ListTransactions(ctx, userID, 10, 0)
	if err != nil {
		return AdminUserFullDetail{}, err
	}
	return AdminUserFullDetail{
		AdminUserDetail: detail, OfferedSkills: offered, WantedSkills: wanted,
		RecentTransactions: transactions,
	}, nil
}

func (s *adminService) UpdateUser(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminUpdateUserRequest) error {
	if request.Role == nil && request.Status == nil && request.IsEmailVerified == nil &&
		request.FullName == nil && request.City == nil && request.Country == nil {
		return domain.NewError(422, "VALIDATION_ERROR", "at least one user field must be provided")
	}
	request.FullName = trimAdminField(request.FullName)
	request.City = trimAdminField(request.City)
	request.Country = trimAdminField(request.Country)
	if request.FullName != nil && utf8.RuneCountInString(*request.FullName) < 2 {
		return domain.NewError(422, "VALIDATION_ERROR", "full_name must contain at least two characters")
	}
	return s.repo.UpdateUser(ctx, adminID, targetUserID, request)
}

func (s *adminService) AdjustCredits(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminAdjustCreditsRequest) (int32, error) {
	request.Note = strings.TrimSpace(request.Note)
	if request.Delta == 0 {
		return 0, domain.NewError(422, "VALIDATION_ERROR", "credit adjustment must not be zero")
	}
	if utf8.RuneCountInString(request.Note) < 3 {
		return 0, domain.NewError(422, "VALIDATION_ERROR", "credit adjustment note must contain at least three characters")
	}
	return s.repo.AdjustCredits(ctx, adminID, targetUserID, request)
}

func (s *adminService) DeleteUser(ctx context.Context, adminID, targetUserID uuid.UUID) error {
	urls, err := s.repo.DeleteUser(ctx, adminID, targetUserID)
	if err != nil {
		return err
	}
	if err := s.storage.DeleteManyByURLs(ctx, urls); err != nil {
		slog.ErrorContext(ctx, "best-effort admin user media cleanup failed", slog.Any("error", err),
			slog.String("target_user_id", targetUserID.String()))
	}
	return nil
}

func (s *adminService) ListSkills(ctx context.Context) ([]repository.AdminSkill, error) {
	return s.repo.ListSkills(ctx)
}

func (s *adminService) CreateCategory(ctx context.Context, adminID uuid.UUID, request dto.AdminCreateCategoryRequest) (repository.AdminCategory, error) {
	request.Name = strings.TrimSpace(request.Name)
	if length := utf8.RuneCountInString(request.Name); length < 2 || length > 80 {
		return repository.AdminCategory{}, domain.NewError(422, "VALIDATION_ERROR", "category name must be 2-80 characters")
	}
	return s.repo.CreateCategory(ctx, adminID, request.Name)
}

func (s *adminService) ApproveSkill(ctx context.Context, adminID uuid.UUID, skillID int32) error {
	return s.repo.ApproveSkill(ctx, adminID, skillID)
}

func (s *adminService) RejectSkillSuggestion(ctx context.Context, adminID uuid.UUID, skillID int32) error {
	return s.repo.RejectSkillSuggestion(ctx, adminID, skillID)
}

func (s *adminService) ListPosts(ctx context.Context, limit, offset int32) (AdminPostPage, error) {
	if limit == 0 {
		limit = 25
	}
	rows, err := s.repo.ListPosts(ctx, limit+1, offset)
	if err != nil {
		return AdminPostPage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return AdminPostPage{Posts: rows, HasMore: hasMore}, nil
}

func (s *adminService) RemovePost(ctx context.Context, adminID, postID uuid.UUID) error {
	return s.repo.RemovePost(ctx, adminID, postID)
}

func (s *adminService) Leaderboard(ctx context.Context, limit int32) ([]repository.AdminLeaderboardEntry, error) {
	if limit == 0 {
		limit = 10
	}
	return s.repo.Leaderboard(ctx, limit)
}

func (s *adminService) AuditLogs(ctx context.Context, limit, offset int32) (AdminAuditPage, error) {
	if limit == 0 {
		limit = 50
	}
	rows, err := s.repo.AuditLogs(ctx, limit+1, offset)
	if err != nil {
		return AdminAuditPage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return AdminAuditPage{Logs: rows, HasMore: hasMore}, nil
}

func trimAdminField(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}
