package service

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math"
	"time"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type FeedPage struct {
	Posts      []repository.FeedPost
	HasMore    bool
	NextCursor string
}

type MatchesPage struct {
	Matches []repository.MutualMatch
	HasMore bool
}

type FeedService interface {
	Feed(ctx context.Context, userID uuid.UUID, request dto.FeedQuery) (FeedPage, error)
	Matches(ctx context.Context, userID uuid.UUID, limit, offset int32) (MatchesPage, error)
}

type feedService struct {
	repo repository.FeedRepository
}

func NewFeedService(repo repository.FeedRepository) FeedService {
	return &feedService{repo: repo}
}

func (s *feedService) Feed(ctx context.Context, userID uuid.UUID, request dto.FeedQuery) (FeedPage, error) {
	limit := request.Limit
	if limit == 0 {
		limit = 20
	}
	var cursor *repository.FeedCursor
	if request.Cursor != "" {
		decoded, err := decodeFeedCursor(request.Cursor)
		if err != nil {
			return FeedPage{}, domain.NewError(400, "INVALID_CURSOR", "feed cursor is invalid")
		}
		cursor = &decoded
	}
	var skillID *int32
	if request.SkillID > 0 {
		skillID = &request.SkillID
	}
	var postType *string
	if request.Type != "" {
		postType = &request.Type
	}
	posts, err := s.repo.GetFeedPage(ctx, userID, repository.FeedFilter{
		Cursor: cursor, SkillID: skillID, Type: postType, Limit: limit + 1,
	})
	if err != nil {
		return FeedPage{}, err
	}
	hasMore := int32(len(posts)) > limit
	if hasMore {
		posts = posts[:limit]
	}
	nextCursor := ""
	if hasMore && len(posts) > 0 {
		last := posts[len(posts)-1]
		nextCursor, err = encodeFeedCursor(repository.FeedCursor{
			Tier: last.MatchTier, Score: last.RatingScore, CreatedAt: last.CreatedAt, ID: last.ID,
		})
		if err != nil {
			return FeedPage{}, err
		}
	}
	return FeedPage{Posts: posts, HasMore: hasMore, NextCursor: nextCursor}, nil
}

func (s *feedService) Matches(ctx context.Context, userID uuid.UUID, limit, offset int32) (MatchesPage, error) {
	if limit == 0 {
		limit = 20
	}
	matches, err := s.repo.GetMutualMatches(ctx, userID, limit+1, offset)
	if err != nil {
		return MatchesPage{}, err
	}
	hasMore := int32(len(matches)) > limit
	if hasMore {
		matches = matches[:limit]
	}
	return MatchesPage{Matches: matches, HasMore: hasMore}, nil
}

type feedCursorPayload struct {
	Tier      int32     `json:"tier"`
	Score     float64   `json:"score"`
	CreatedAt time.Time `json:"created_at"`
	ID        uuid.UUID `json:"id"`
}

func encodeFeedCursor(cursor repository.FeedCursor) (string, error) {
	payload, err := json.Marshal(feedCursorPayload{
		Tier: cursor.Tier, Score: cursor.Score, CreatedAt: cursor.CreatedAt.UTC(), ID: cursor.ID,
	})
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(payload), nil
}

func decodeFeedCursor(encoded string) (repository.FeedCursor, error) {
	var cursor repository.FeedCursor
	data, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return cursor, err
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var payload feedCursorPayload
	if err := decoder.Decode(&payload); err != nil {
		return cursor, err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return cursor, errors.New("cursor contains trailing data")
	}
	if payload.Tier < 0 || payload.Tier > 2 || math.IsNaN(payload.Score) ||
		math.IsInf(payload.Score, 0) || payload.Score < 0 || payload.Score > 5 ||
		payload.CreatedAt.IsZero() || payload.ID == uuid.Nil {
		return cursor, errors.New("cursor fields are invalid")
	}
	return repository.FeedCursor{
		Tier: payload.Tier, Score: payload.Score, CreatedAt: payload.CreatedAt.UTC(), ID: payload.ID,
	}, nil
}
