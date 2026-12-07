package service

import (
	"context"
	"strings"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type CreditTransactionPage struct {
	Transactions []repository.CreditTransaction
	HasMore      bool
}

type CandidatePage struct {
	Candidates []repository.RequestCandidate
	HasMore    bool
}

type ReviewPage struct {
	Reviews []repository.UserReview
	HasMore bool
}

type SwapService interface {
	Wallet(ctx context.Context, userID uuid.UUID) (repository.Wallet, error)
	Transactions(ctx context.Context, userID uuid.UUID, limit, offset int32) (CreditTransactionPage, error)
	CreateRequest(ctx context.Context, userID uuid.UUID, request dto.CreateSkillRequestDTO) (uuid.UUID, error)
	MyRequests(ctx context.Context, userID uuid.UUID) ([]repository.SkillRequest, error)
	TeachingRequests(ctx context.Context, userID uuid.UUID) ([]repository.TeachingRequest, error)
	OpenRequests(ctx context.Context, userID uuid.UUID) ([]repository.OpenSkillRequest, error)
	Candidates(ctx context.Context, userID, requestID uuid.UUID, limit, offset int32) (CandidatePage, error)
	Accept(ctx context.Context, userID, requestID uuid.UUID) error
	Complete(ctx context.Context, userID, requestID uuid.UUID) error
	Cancel(ctx context.Context, userID, requestID uuid.UUID) error
	CreateRating(ctx context.Context, userID uuid.UUID, request dto.CreateRatingDTO) (uuid.UUID, error)
	PendingRatings(ctx context.Context, userID uuid.UUID) ([]repository.PendingRating, error)
	Reviews(ctx context.Context, userID uuid.UUID, limit, offset int32) (ReviewPage, error)
}

type swapService struct {
	requests repository.RequestRepository
	wallet   repository.WalletRepository
	ratings  repository.RatingRepository
}

func NewSwapService(requests repository.RequestRepository, wallet repository.WalletRepository, ratings repository.RatingRepository) SwapService {
	return &swapService{requests: requests, wallet: wallet, ratings: ratings}
}

func (s *swapService) Wallet(ctx context.Context, userID uuid.UUID) (repository.Wallet, error) {
	return s.wallet.GetWallet(ctx, userID)
}

func (s *swapService) Transactions(ctx context.Context, userID uuid.UUID, limit, offset int32) (CreditTransactionPage, error) {
	if limit == 0 {
		limit = 25
	}
	rows, err := s.wallet.ListTransactions(ctx, userID, limit+1, offset)
	if err != nil {
		return CreditTransactionPage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return CreditTransactionPage{Transactions: rows, HasMore: hasMore}, nil
}

func (s *swapService) CreateRequest(ctx context.Context, userID uuid.UUID, request dto.CreateSkillRequestDTO) (uuid.UUID, error) {
	request.Message = trimOptional(request.Message)
	postID := uuid.NullUUID{}
	if request.PostID != "" {
		id, err := uuid.Parse(request.PostID)
		if err != nil {
			return uuid.Nil, domain.NewError(422, "VALIDATION_ERROR", "post_id must be a UUID")
		}
		postID = uuid.NullUUID{UUID: id, Valid: true}
	}
	return s.requests.Create(ctx, userID, request, postID)
}

func (s *swapService) MyRequests(ctx context.Context, userID uuid.UUID) ([]repository.SkillRequest, error) {
	return s.requests.MyRequests(ctx, userID)
}

func (s *swapService) TeachingRequests(ctx context.Context, userID uuid.UUID) ([]repository.TeachingRequest, error) {
	return s.requests.TeachingRequests(ctx, userID)
}

func (s *swapService) OpenRequests(ctx context.Context, userID uuid.UUID) ([]repository.OpenSkillRequest, error) {
	return s.requests.OpenRequests(ctx, userID)
}

func (s *swapService) Candidates(ctx context.Context, userID, requestID uuid.UUID, limit, offset int32) (CandidatePage, error) {
	if limit == 0 {
		limit = 20
	}
	rows, err := s.requests.Candidates(ctx, userID, requestID, limit+1, offset)
	if err != nil {
		return CandidatePage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return CandidatePage{Candidates: rows, HasMore: hasMore}, nil
}

func (s *swapService) Accept(ctx context.Context, userID, requestID uuid.UUID) error {
	return s.requests.Accept(ctx, userID, requestID)
}

func (s *swapService) Complete(ctx context.Context, userID, requestID uuid.UUID) error {
	return s.requests.Complete(ctx, userID, requestID)
}

func (s *swapService) Cancel(ctx context.Context, userID, requestID uuid.UUID) error {
	return s.requests.Cancel(ctx, userID, requestID)
}

func (s *swapService) CreateRating(ctx context.Context, userID uuid.UUID, request dto.CreateRatingDTO) (uuid.UUID, error) {
	requestID, err := uuid.Parse(request.RequestID)
	if err != nil {
		return uuid.Nil, domain.NewError(422, "VALIDATION_ERROR", "request_id must be a UUID")
	}
	rateeID, err := uuid.Parse(request.RateeID)
	if err != nil {
		return uuid.Nil, domain.NewError(422, "VALIDATION_ERROR", "ratee_id must be a UUID")
	}
	return s.ratings.CreateRating(ctx, userID, requestID, rateeID, request)
}

func (s *swapService) PendingRatings(ctx context.Context, userID uuid.UUID) ([]repository.PendingRating, error) {
	return s.ratings.PendingRatings(ctx, userID)
}

func (s *swapService) Reviews(ctx context.Context, userID uuid.UUID, limit, offset int32) (ReviewPage, error) {
	if limit == 0 {
		limit = 20
	}
	rows, err := s.ratings.Reviews(ctx, userID, limit+1, offset)
	if err != nil {
		return ReviewPage{}, err
	}
	hasMore := int32(len(rows)) > limit
	if hasMore {
		rows = rows[:limit]
	}
	return ReviewPage{Reviews: rows, HasMore: hasMore}, nil
}

func trimOptional(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

