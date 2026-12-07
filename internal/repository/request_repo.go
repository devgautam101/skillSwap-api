package repository

import (
	"context"
	"time"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/dto"

	"github.com/google/uuid"
)

type Wallet struct {
	Balance int32 `json:"balance"`
	Held    int32 `json:"held"`
}

type CreditTransaction struct {
	ID           int64      `json:"id"`
	Type         string     `json:"type"`
	DeltaBalance int32      `json:"delta_balance"`
	DeltaHeld    int32      `json:"delta_held"`
	Note         *string    `json:"note"`
	RequestID    *uuid.UUID `json:"request_id"`
	CreatedAt    time.Time  `json:"created_at"`
}

type SkillRequest struct {
	ID              uuid.UUID  `json:"id"`
	Skill           string     `json:"skill"`
	Status          string     `json:"status"`
	Message         *string    `json:"message"`
	CreatedAt       time.Time  `json:"created_at"`
	ExpiresAt       time.Time  `json:"expires_at"`
	TimeLeftToMatch int32      `json:"time_left_to_match"`
	MatchedUserID   *uuid.UUID `json:"matched_user_id"`
	MatchedUsername *string    `json:"matched_username"`
	MatchedAvatar   *string    `json:"matched_avatar"`
}

type TeachingRequest struct {
	ID                uuid.UUID  `json:"id"`
	Skill             string     `json:"skill"`
	Status            string     `json:"status"`
	Message           *string    `json:"message"`
	CreatedAt         time.Time  `json:"created_at"`
	MatchedAt         *time.Time `json:"matched_at"`
	RequesterID       uuid.UUID  `json:"requester_id"`
	RequesterUsername string     `json:"requester_username"`
	RequesterAvatar   *string    `json:"requester_avatar"`
}

type OpenSkillRequest struct {
	ID          uuid.UUID `json:"id"`
	Skill       string    `json:"skill"`
	Message     *string   `json:"message"`
	ExpiresAt   time.Time `json:"expires_at"`
	RequesterID uuid.UUID `json:"requester_id"`
	Requester   string    `json:"requester"`
	RatingScore float64   `json:"rating_score"`
}

type RequestCandidate struct {
	UserID        uuid.UUID `json:"user_id"`
	Username      string    `json:"username"`
	AvatarURL     *string   `json:"avatar_url"`
	RatingAverage float64   `json:"rating_average"`
	RatingScore   float64   `json:"rating_score"`
	Reciprocal    bool      `json:"reciprocal"`
}

type PendingRating struct {
	RequestID   uuid.UUID  `json:"request_id"`
	Skill       string     `json:"skill"`
	CompletedAt *time.Time `json:"completed_at"`
	OtherUserID uuid.UUID  `json:"other_user_id"`
	Username    string     `json:"username"`
	AvatarURL   *string    `json:"avatar_url"`
}

type UserReview struct {
	ID               uuid.UUID `json:"id"`
	Score            int16     `json:"score"`
	Comment          *string   `json:"comment"`
	CreatedAt        time.Time `json:"created_at"`
	ReviewerID       uuid.UUID `json:"reviewer_id"`
	ReviewerUsername string    `json:"reviewer_username"`
	ReviewerAvatar   *string   `json:"reviewer_avatar"`
	Skill            string    `json:"skill"`
}

type MaintenanceCounts struct {
	DeletedUsers     int32
	ExpiredRequests  int32
	PurgedUnverified int32
	PurgedOTPs       int32
	PurgedTokens     int32
}

type DeletionWarning struct {
	Email    string
	Username string
	DeleteAt time.Time
}

type ExpiringRequestReminder struct {
	Email     string
	Username  string
	Skill     string
	ExpiresAt time.Time
}

type RequestRepository interface {
	Create(ctx context.Context, userID uuid.UUID, request dto.CreateSkillRequestDTO, postID uuid.NullUUID) (uuid.UUID, error)
	MyRequests(ctx context.Context, userID uuid.UUID) ([]SkillRequest, error)
	TeachingRequests(ctx context.Context, userID uuid.UUID) ([]TeachingRequest, error)
	OpenRequests(ctx context.Context, userID uuid.UUID) ([]OpenSkillRequest, error)
	Candidates(ctx context.Context, userID, requestID uuid.UUID, limit, offset int32) ([]RequestCandidate, error)
	Accept(ctx context.Context, userID, requestID uuid.UUID) error
	Complete(ctx context.Context, userID, requestID uuid.UUID) error
	Cancel(ctx context.Context, userID, requestID uuid.UUID) error
}

type WalletRepository interface {
	GetWallet(ctx context.Context, userID uuid.UUID) (Wallet, error)
	ListTransactions(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]CreditTransaction, error)
}

type RatingRepository interface {
	CreateRating(ctx context.Context, userID, requestID, rateeID uuid.UUID, request dto.CreateRatingDTO) (uuid.UUID, error)
	PendingRatings(ctx context.Context, userID uuid.UUID) ([]PendingRating, error)
	Reviews(ctx context.Context, rateeID uuid.UUID, limit, offset int32) ([]UserReview, error)
}

type MaintenanceRepository interface {
	RunNightlyMaintenance(ctx context.Context) (MaintenanceCounts, error)
	ListDeletionWarnings(ctx context.Context) ([]DeletionWarning, error)
	ListExpiringRequests24h(ctx context.Context) ([]ExpiringRequestReminder, error)
}

type requestRepository struct {
	store *database.Store
}

func NewRequestRepository(store *database.Store) RequestRepository {
	return &requestRepository{store: store}
}

func NewWalletRepository(store *database.Store) WalletRepository {
	return &requestRepository{store: store}
}

func NewRatingRepository(store *database.Store) RatingRepository {
	return &requestRepository{store: store}
}

func NewMaintenanceRepository(store *database.Store) MaintenanceRepository {
	return &requestRepository{store: store}
}

func (r *requestRepository) Create(ctx context.Context, userID uuid.UUID, request dto.CreateSkillRequestDTO, postID uuid.NullUUID) (uuid.UUID, error) {
	requestID, err := r.store.Queries.CreateSkillRequest(ctx, sqlc.CreateSkillRequestParams{
		RequesterID: userID, SkillID: request.SkillID, PostID: postID, Message: nullableText(request.Message),
	})
	if err != nil {
		return uuid.Nil, mapRepositoryError(err)
	}
	return requestID, nil
}

func (r *requestRepository) MyRequests(ctx context.Context, userID uuid.UUID) ([]SkillRequest, error) {
	rows, err := r.store.Queries.ListMyRequests(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]SkillRequest, 0, len(rows))
	for _, row := range rows {
		result = append(result, SkillRequest{
			ID: row.ID, Skill: row.Skill, Status: string(row.Status), Message: textPointer(row.Message),
			CreatedAt: row.CreatedAt.UTC(), ExpiresAt: row.ExpiresAt.UTC(), TimeLeftToMatch: row.TimeLeftToMatch,
			MatchedUserID: nullableUUIDPointer(row.MatchedUserID), MatchedUsername: textPointer(row.MatchedUsername),
			MatchedAvatar: textPointer(row.MatchedAvatar),
		})
	}
	return result, nil
}

func (r *requestRepository) TeachingRequests(ctx context.Context, userID uuid.UUID) ([]TeachingRequest, error) {
	rows, err := r.store.Queries.ListTeachingRequests(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]TeachingRequest, 0, len(rows))
	for _, row := range rows {
		result = append(result, TeachingRequest{
			ID: row.ID, Skill: row.Skill, Status: string(row.Status), Message: textPointer(row.Message),
			CreatedAt: row.CreatedAt.UTC(), MatchedAt: utcTimePointer(row.MatchedAt),
			RequesterID: row.RequesterID, RequesterUsername: row.RequesterUsername,
			RequesterAvatar: textPointer(row.RequesterAvatar),
		})
	}
	return result, nil
}

func (r *requestRepository) OpenRequests(ctx context.Context, userID uuid.UUID) ([]OpenSkillRequest, error) {
	rows, err := r.store.Queries.ListOpenRequestsICanFulfil(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]OpenSkillRequest, 0, len(rows))
	for _, row := range rows {
		result = append(result, OpenSkillRequest{
			ID: row.ID, Skill: row.Skill, Message: textPointer(row.Message), ExpiresAt: row.ExpiresAt.UTC(),
			RequesterID: row.RequesterID, Requester: row.Requester, RatingScore: row.RatingScore,
		})
	}
	return result, nil
}

func (r *requestRepository) Candidates(ctx context.Context, userID, requestID uuid.UUID, limit, offset int32) ([]RequestCandidate, error) {
	rows, err := r.store.Queries.ListRequestCandidates(ctx, sqlc.ListRequestCandidatesParams{
		RequestID: requestID, RequesterID: userID, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]RequestCandidate, 0, len(rows))
	for _, row := range rows {
		result = append(result, RequestCandidate{
			UserID: row.ID, Username: row.Username, AvatarURL: textPointer(row.AvatarUrl),
			RatingAverage: row.RatingAverage, RatingScore: row.RatingScore, Reciprocal: row.Reciprocal,
		})
	}
	return result, nil
}

func (r *requestRepository) Accept(ctx context.Context, userID, requestID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.AcceptSkillRequest(ctx, sqlc.AcceptSkillRequestParams{
		PRequest: requestID, PProvider: userID,
	}))
}

func (r *requestRepository) Complete(ctx context.Context, userID, requestID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.CompleteSkillRequest(ctx, sqlc.CompleteSkillRequestParams{
		PRequest: requestID, PRequester: userID,
	}))
}

func (r *requestRepository) Cancel(ctx context.Context, userID, requestID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.CancelSkillRequest(ctx, sqlc.CancelSkillRequestParams{
		PRequest: requestID, PRequester: userID,
	}))
}

func (r *requestRepository) GetWallet(ctx context.Context, userID uuid.UUID) (Wallet, error) {
	row, err := r.store.Queries.GetWallet(ctx, userID)
	if err != nil {
		return Wallet{}, mapRepositoryError(err)
	}
	return Wallet{Balance: row.Balance, Held: row.Held}, nil
}

func (r *requestRepository) ListTransactions(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]CreditTransaction, error) {
	rows, err := r.store.Queries.ListCreditTransactions(ctx, sqlc.ListCreditTransactionsParams{
		UserID: userID, Limit: limit, Offset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]CreditTransaction, 0, len(rows))
	for _, row := range rows {
		result = append(result, CreditTransaction{
			ID: row.ID, Type: string(row.Type), DeltaBalance: row.DeltaBalance, DeltaHeld: row.DeltaHeld,
			Note: textPointer(row.Note), RequestID: nullableUUIDPointer(row.RequestID), CreatedAt: row.CreatedAt.UTC(),
		})
	}
	return result, nil
}

func (r *requestRepository) CreateRating(ctx context.Context, userID, requestID, rateeID uuid.UUID, request dto.CreateRatingDTO) (uuid.UUID, error) {
	id, err := r.store.Queries.CreateRating(ctx, sqlc.CreateRatingParams{
		RequestID: requestID, RaterID: userID, RateeID: rateeID,
		Score: request.Score, Comment: nullableText(request.Comment),
	})
	if err != nil {
		return uuid.Nil, mapRepositoryError(err)
	}
	return id, nil
}

func (r *requestRepository) PendingRatings(ctx context.Context, userID uuid.UUID) ([]PendingRating, error) {
	rows, err := r.store.Queries.ListPendingRatings(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]PendingRating, 0, len(rows))
	for _, row := range rows {
		result = append(result, PendingRating{
			RequestID: row.RequestID, Skill: row.Skill, CompletedAt: utcTimePointer(row.CompletedAt),
			OtherUserID: row.OtherUserID, Username: row.OtherUsername, AvatarURL: textPointer(row.OtherAvatar),
		})
	}
	return result, nil
}

func (r *requestRepository) Reviews(ctx context.Context, rateeID uuid.UUID, limit, offset int32) ([]UserReview, error) {
	if _, err := r.store.Queries.EnsureActiveUser(ctx, rateeID); err != nil {
		return nil, mapRepositoryError(err)
	}
	rows, err := r.store.Queries.ListUserReviews(ctx, sqlc.ListUserReviewsParams{
		RateeID: rateeID, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]UserReview, 0, len(rows))
	for _, row := range rows {
		result = append(result, UserReview{
			ID: row.ID, Score: row.Score, Comment: textPointer(row.Comment), CreatedAt: row.CreatedAt.UTC(),
			ReviewerID: row.ReviewerID, ReviewerUsername: row.ReviewerUsername,
			ReviewerAvatar: textPointer(row.ReviewerAvatar), Skill: row.Skill,
		})
	}
	return result, nil
}

func (r *requestRepository) RunNightlyMaintenance(ctx context.Context) (MaintenanceCounts, error) {
	rows, err := r.store.Queries.RunNightlyMaintenance(ctx)
	if err != nil {
		return MaintenanceCounts{}, mapRepositoryError(err)
	}
	if len(rows) == 0 {
		return MaintenanceCounts{}, nil
	}
	row := rows[0]
	return MaintenanceCounts{
		DeletedUsers: row.DeletedUsers, ExpiredRequests: row.ExpiredRequests,
		PurgedUnverified: row.PurgedUnverified, PurgedOTPs: row.PurgedOtps,
		PurgedTokens: row.PurgedTokens,
	}, nil
}

func (r *requestRepository) ListDeletionWarnings(ctx context.Context) ([]DeletionWarning, error) {
	rows, err := r.store.Queries.ListDeletionWarnings(ctx)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]DeletionWarning, 0, len(rows))
	for _, row := range rows {
		result = append(result, DeletionWarning{
			Email: row.Email, Username: row.Username, DeleteAt: row.DeleteAt.UTC(),
		})
	}
	return result, nil
}

func (r *requestRepository) ListExpiringRequests24h(ctx context.Context) ([]ExpiringRequestReminder, error) {
	rows, err := r.store.Queries.ListExpiringRequests24h(ctx)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]ExpiringRequestReminder, 0, len(rows))
	for _, row := range rows {
		result = append(result, ExpiringRequestReminder{
			Email: row.Email, Username: row.Username, Skill: row.Skill, ExpiresAt: row.ExpiresAt.UTC(),
		})
	}
	return result, nil
}

func nullableUUIDPointer(value uuid.NullUUID) *uuid.UUID {
	if !value.Valid {
		return nil
	}
	id := value.UUID
	return &id
}

func utcTimePointer(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	utc := value.UTC()
	return &utc
}
