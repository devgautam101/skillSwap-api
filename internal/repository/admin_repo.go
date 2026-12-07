package repository

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/dto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type AdminStats struct {
	TotalUsers               int64 `json:"total_users"`
	ActiveUsers              int64 `json:"active_users"`
	SuspendedUsers           int64 `json:"suspended_users"`
	PendingDeletionUsers     int64 `json:"pending_deletion_users"`
	VerifiedUsers            int64 `json:"verified_users"`
	UnverifiedUsers          int64 `json:"unverified_users"`
	NewUsersLast7d           int64 `json:"new_users_last_7d"`
	DailyActiveUsers         int64 `json:"daily_active_users"`
	TotalUsersSharingSkills  int64 `json:"total_users_sharing_skills"`
	TotalUsersLearningSkills int64 `json:"total_users_learning_skills"`
	ApprovedSkillsCount      int64 `json:"approved_skills_count"`
	PendingSkillApprovals    int64 `json:"pending_skill_approvals"`
	ActivePosts              int64 `json:"active_posts"`
	OpenRequests             int64 `json:"open_requests"`
	MatchedRequests          int64 `json:"matched_requests"`
	CompletedSessions        int64 `json:"completed_sessions"`
	TotalSpendableCredits    int64 `json:"total_spendable_credits"`
	TotalHeldCredits         int64 `json:"total_held_credits"`
}

type AdminUser struct {
	ID                uuid.UUID  `json:"id"`
	Email             string     `json:"email"`
	Username          string     `json:"username"`
	FullName          *string    `json:"full_name"`
	AvatarURL         *string    `json:"avatar_url"`
	City              *string    `json:"city"`
	Country           *string    `json:"country"`
	Role              string     `json:"role"`
	Status            string     `json:"status"`
	IsEmailVerified   bool       `json:"is_email_verified"`
	RatingAverage     float64    `json:"rating_average"`
	RatingCount       int32      `json:"rating_count"`
	CreditsBalance    *int32     `json:"credits_balance"`
	CreditsHeld       *int32     `json:"credits_held"`
	SkillsSharedCount int64      `json:"skills_shared_count"`
	SkillsWantedCount int64      `json:"skills_wanted_count"`
	ActivePostsCount  int64      `json:"active_posts_count"`
	LastLoginAt       *time.Time `json:"last_login_at"`
	LastActiveAt      time.Time  `json:"last_active_at"`
	CreatedAt         time.Time  `json:"created_at"`
}

type AdminUserDetail struct {
	ID              uuid.UUID  `json:"id"`
	Email           string     `json:"email"`
	Username        string     `json:"username"`
	Role            string     `json:"role"`
	Status          string     `json:"status"`
	IsEmailVerified bool       `json:"is_email_verified"`
	RatingSum       int32      `json:"rating_sum"`
	RatingCount     int32      `json:"rating_count"`
	RatingAverage   float64    `json:"rating_average"`
	LastLoginAt     *time.Time `json:"last_login_at"`
	LastActiveAt    time.Time  `json:"last_active_at"`
	CreatedAt       time.Time  `json:"created_at"`
	FullName        *string    `json:"full_name"`
	Bio             *string    `json:"bio"`
	AvatarURL       *string    `json:"avatar_url"`
	City            *string    `json:"city"`
	Country         *string    `json:"country"`
	Timezone        *string    `json:"timezone"`
	CreditsBalance  int32      `json:"credits_balance"`
	CreditsHeld     int32      `json:"credits_held"`
}

type AdminSkill struct {
	Category       string `json:"category"`
	SkillID        int32  `json:"skill_id"`
	Skill          string `json:"skill"`
	IsApproved     bool   `json:"is_approved"`
	UsersSharing   int64  `json:"users_sharing"`
	UsersWanting   int64  `json:"users_wanting"`
	CompletedSwaps int64  `json:"completed_swaps"`
}

type AdminCategory struct {
	ID   int16  `json:"id"`
	Name string `json:"name"`
}

type AdminPost struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	Skill       string    `json:"skill"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Status      string    `json:"status"`
	LikeCount   int32     `json:"like_count"`
	CreatedAt   time.Time `json:"created_at"`
	CoverURL    string    `json:"cover_url"`
}

type AdminLeaderboardEntry struct {
	Kind              string    `json:"kind"`
	UserID            uuid.UUID `json:"user_id"`
	Username          string    `json:"username"`
	RatingScore       float64   `json:"rating_score"`
	CompletedSessions int64     `json:"completed_sessions"`
}

type AdminAuditLog struct {
	ID            int64           `json:"id"`
	Action        string          `json:"action"`
	TargetUser    *uuid.UUID      `json:"target_user"`
	Details       json.RawMessage `json:"details"`
	CreatedAt     time.Time       `json:"created_at"`
	AdminUsername *string         `json:"admin_username"`
}

type AdminRepository interface {
	Dashboard(ctx context.Context) (AdminStats, error)
	ListUsers(ctx context.Context, request dto.AdminListUsersQuery, limit, offset int32) ([]AdminUser, error)
	UserDetail(ctx context.Context, userID uuid.UUID) (AdminUserDetail, error)
	UpdateUser(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminUpdateUserRequest) error
	AdjustCredits(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminAdjustCreditsRequest) (int32, error)
	DeleteUser(ctx context.Context, adminID, targetUserID uuid.UUID) ([]string, error)
	ListSkills(ctx context.Context) ([]AdminSkill, error)
	CreateCategory(ctx context.Context, adminID uuid.UUID, name string) (AdminCategory, error)
	ApproveSkill(ctx context.Context, adminID uuid.UUID, skillID int32) error
	RejectSkillSuggestion(ctx context.Context, adminID uuid.UUID, skillID int32) error
	ListPosts(ctx context.Context, limit, offset int32) ([]AdminPost, error)
	RemovePost(ctx context.Context, adminID, postID uuid.UUID) error
	Leaderboard(ctx context.Context, limit int32) ([]AdminLeaderboardEntry, error)
	AuditLogs(ctx context.Context, limit, offset int32) ([]AdminAuditLog, error)
}

type adminRepository struct {
	store *database.Store
}

func NewAdminRepository(store *database.Store) AdminRepository {
	return &adminRepository{store: store}
}

func (r *adminRepository) Dashboard(ctx context.Context) (AdminStats, error) {
	row, err := r.store.Queries.AdminGetDashboardKPIs(ctx)
	if err != nil {
		return AdminStats{}, mapRepositoryError(err)
	}
	return AdminStats{
		TotalUsers: row.TotalUsers, ActiveUsers: row.ActiveUsers, SuspendedUsers: row.SuspendedUsers,
		PendingDeletionUsers: row.PendingDeletionUsers, VerifiedUsers: row.VerifiedUsers,
		UnverifiedUsers: row.UnverifiedUsers, NewUsersLast7d: row.NewUsersLast7d,
		DailyActiveUsers: row.DailyActiveUsers, TotalUsersSharingSkills: row.TotalUsersSharingSkills,
		TotalUsersLearningSkills: row.TotalUsersLearningSkills, ApprovedSkillsCount: row.ApprovedSkillsCount,
		PendingSkillApprovals: row.PendingSkillApprovals, ActivePosts: row.ActivePosts,
		OpenRequests: row.OpenRequests, MatchedRequests: row.MatchedRequests,
		CompletedSessions: row.CompletedSessions, TotalSpendableCredits: row.TotalSpendableCredits,
		TotalHeldCredits: row.TotalHeldCredits,
	}, nil
}

func (r *adminRepository) ListUsers(ctx context.Context, request dto.AdminListUsersQuery, limit, offset int32) ([]AdminUser, error) {
	params := sqlc.AdminListUsersParams{
		Search:     nullableText(adminOptionalString(request.Search)),
		PageOffset: offset, PageLimit: limit,
	}
	if request.Status != "" {
		params.Status = sqlc.NullAccountStatus{AccountStatus: sqlc.AccountStatus(request.Status), Valid: true}
	}
	if request.Role != "" {
		params.Role = sqlc.NullUserRole{UserRole: sqlc.UserRole(request.Role), Valid: true}
	}
	rows, err := r.store.Queries.AdminListUsers(ctx, params)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]AdminUser, 0, len(rows))
	for _, row := range rows {
		result = append(result, AdminUser{
			ID: row.ID, Email: row.Email, Username: row.Username, FullName: textPointer(row.FullName),
			AvatarURL: textPointer(row.AvatarUrl), City: textPointer(row.City), Country: textPointer(row.Country),
			Role: string(row.Role), Status: string(row.Status), IsEmailVerified: row.IsEmailVerified,
			RatingAverage: row.RatingAvg, RatingCount: row.RatingCount,
			CreditsBalance: int4Pointer(row.CreditsBalance), CreditsHeld: int4Pointer(row.CreditsHeld),
			SkillsSharedCount: row.SkillsSharedCount, SkillsWantedCount: row.SkillsWantedCount,
			ActivePostsCount: row.ActivePostsCount, LastLoginAt: row.LastLoginAt,
			LastActiveAt: row.LastActiveAt.UTC(), CreatedAt: row.CreatedAt.UTC(),
		})
	}
	return result, nil
}

func (r *adminRepository) UserDetail(ctx context.Context, userID uuid.UUID) (AdminUserDetail, error) {
	row, err := r.store.Queries.AdminGetUserDetail(ctx, userID)
	if err != nil {
		return AdminUserDetail{}, mapRepositoryError(err)
	}
	return AdminUserDetail{
		ID: row.ID, Email: row.Email, Username: row.Username, Role: string(row.Role), Status: string(row.Status),
		IsEmailVerified: row.IsEmailVerified, RatingSum: row.RatingSum, RatingCount: row.RatingCount,
		RatingAverage: row.RatingAverage, LastLoginAt: utcTimePointer(row.LastLoginAt),
		LastActiveAt: row.LastActiveAt.UTC(), CreatedAt: row.CreatedAt.UTC(),
		FullName: textPointer(row.FullName), Bio: textPointer(row.Bio), AvatarURL: textPointer(row.AvatarUrl),
		City: textPointer(row.City), Country: textPointer(row.Country), Timezone: textPointer(row.Timezone),
		CreditsBalance: row.CreditsBalance, CreditsHeld: row.CreditsHeld,
	}, nil
}

func (r *adminRepository) UpdateUser(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminUpdateUserRequest) error {
	params := sqlc.AdminUpdateUserParams{
		TargetUserID: targetUserID,
		AdminID:      uuid.NullUUID{UUID: adminID, Valid: true},
		FullName:     nullableText(request.FullName), City: nullableText(request.City), Country: nullableText(request.Country),
	}
	if request.Role != nil {
		params.Role = sqlc.NullUserRole{UserRole: sqlc.UserRole(*request.Role), Valid: true}
	}
	if request.Status != nil {
		params.Status = sqlc.NullAccountStatus{AccountStatus: sqlc.AccountStatus(*request.Status), Valid: true}
	}
	if request.IsEmailVerified != nil {
		params.IsEmailVerified = pgtype.Bool{Bool: *request.IsEmailVerified, Valid: true}
	}
	_, err := r.store.Queries.AdminUpdateUser(ctx, params)
	return mapRepositoryError(err)
}

func (r *adminRepository) AdjustCredits(ctx context.Context, adminID, targetUserID uuid.UUID, request dto.AdminAdjustCreditsRequest) (int32, error) {
	balance, err := r.store.Queries.AdminAdjustCredits(ctx, sqlc.AdminAdjustCreditsParams{
		TargetUserID: targetUserID, AdminID: adminID, Delta: request.Delta, Note: request.Note,
	})
	if err != nil {
		return 0, mapRepositoryError(err)
	}
	return balance, nil
}

func (r *adminRepository) DeleteUser(ctx context.Context, adminID, targetUserID uuid.UUID) ([]string, error) {
	var urls []string
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.AdminLockUser(ctx, targetUserID); err != nil {
			return mapRepositoryError(err)
		}
		rows, err := q.AdminGetUserMedia(ctx, targetUserID)
		if err != nil {
			return mapRepositoryError(err)
		}
		urls = make([]string, 0, len(rows))
		for _, row := range rows {
			if !row.Valid {
				return errors.New("admin media query returned a null URL")
			}
			urls = append(urls, row.String)
		}
		if err := q.AdminDeleteUser(ctx, sqlc.AdminDeleteUserParams{
			TargetUserID: targetUserID, AdminID: adminID,
		}); err != nil {
			return mapRepositoryError(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return urls, nil
}

func (r *adminRepository) ListSkills(ctx context.Context) ([]AdminSkill, error) {
	rows, err := r.store.Queries.AdminSkillStats(ctx)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]AdminSkill, 0, len(rows))
	for _, row := range rows {
		result = append(result, AdminSkill{
			Category: row.Category, SkillID: row.SkillID, Skill: row.Skill, IsApproved: row.IsApproved,
			UsersSharing: row.UsersSharing, UsersWanting: row.UsersWanting, CompletedSwaps: row.CompletedSwaps,
		})
	}
	return result, nil
}

func (r *adminRepository) CreateCategory(ctx context.Context, adminID uuid.UUID, name string) (AdminCategory, error) {
	category, err := r.store.Queries.AdminCreateSkillCategory(ctx, sqlc.AdminCreateSkillCategoryParams{
		AdminID: uuid.NullUUID{UUID: adminID, Valid: true},
		Name:    name,
	})
	if err != nil {
		return AdminCategory{}, mapRepositoryError(err)
	}
	return AdminCategory{ID: category.ID, Name: category.Name}, nil
}

func (r *adminRepository) ApproveSkill(ctx context.Context, adminID uuid.UUID, skillID int32) error {
	_, err := r.store.Queries.AdminApproveSkill(ctx, sqlc.AdminApproveSkillParams{
		SkillID: skillID, AdminID: uuid.NullUUID{UUID: adminID, Valid: true},
	})
	return mapRepositoryError(err)
}

func (r *adminRepository) RejectSkillSuggestion(ctx context.Context, adminID uuid.UUID, skillID int32) error {
	_, err := r.store.Queries.AdminDeleteSkillSuggestion(ctx, sqlc.AdminDeleteSkillSuggestionParams{
		SkillID: skillID, AdminID: uuid.NullUUID{UUID: adminID, Valid: true},
	})
	return mapRepositoryError(err)
}

func (r *adminRepository) ListPosts(ctx context.Context, limit, offset int32) ([]AdminPost, error) {
	rows, err := r.store.Queries.AdminListPosts(ctx, sqlc.AdminListPostsParams{
		PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]AdminPost, 0, len(rows))
	for _, row := range rows {
		result = append(result, AdminPost{
			ID: row.ID, UserID: row.UserID, Username: row.Username, Skill: row.Skill,
			Type: string(row.Type), Description: row.Description, Status: string(row.Status),
			LikeCount: row.LikeCount, CreatedAt: row.CreatedAt.UTC(), CoverURL: row.CoverUrl,
		})
	}
	return result, nil
}

func (r *adminRepository) RemovePost(ctx context.Context, adminID, postID uuid.UUID) error {
	_, err := r.store.Queries.AdminRemovePost(ctx, sqlc.AdminRemovePostParams{
		PostID: postID, AdminID: uuid.NullUUID{UUID: adminID, Valid: true},
	})
	return mapRepositoryError(err)
}

func (r *adminRepository) Leaderboard(ctx context.Context, limit int32) ([]AdminLeaderboardEntry, error) {
	rows, err := r.store.Queries.AdminLeaderboard(ctx, limit)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]AdminLeaderboardEntry, 0, len(rows))
	for _, row := range rows {
		result = append(result, AdminLeaderboardEntry{
			Kind: row.Kind, UserID: row.UserID, Username: row.Username,
			RatingScore: row.RatingScore, CompletedSessions: row.CompletedSessions,
		})
	}
	return result, nil
}

func (r *adminRepository) AuditLogs(ctx context.Context, limit, offset int32) ([]AdminAuditLog, error) {
	rows, err := r.store.Queries.AdminListAuditLogs(ctx, sqlc.AdminListAuditLogsParams{
		Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]AdminAuditLog, 0, len(rows))
	for _, row := range rows {
		result = append(result, AdminAuditLog{
			ID: row.ID, Action: row.Action, TargetUser: nullableUUIDPointer(row.TargetUser),
			Details: json.RawMessage(row.Details), CreatedAt: row.CreatedAt.UTC(),
			AdminUsername: textPointer(row.AdminUsername),
		})
	}
	return result, nil
}

func adminOptionalString(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func int4Pointer(value pgtype.Int4) *int32 {
	if !value.Valid {
		return nil
	}
	result := value.Int32
	return &result
}
