package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"time"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type FeedCursor struct {
	Tier      int32
	Score     float64
	CreatedAt time.Time
	ID        uuid.UUID
}

type FeedFilter struct {
	Cursor  *FeedCursor
	SkillID *int32
	Type    *string
	Limit   int32
}

type FeedPost struct {
	ID           uuid.UUID   `json:"id"`
	Type         string      `json:"type"`
	Description  string      `json:"description"`
	LikeCount    int32       `json:"like_count"`
	CreatedAt    time.Time   `json:"created_at"`
	SkillID      int32       `json:"skill_id"`
	SkillName    string      `json:"skill_name"`
	AuthorID     uuid.UUID   `json:"author_id"`
	Username     string      `json:"username"`
	AvatarURL    *string     `json:"avatar_url"`
	AuthorRating float64     `json:"author_rating"`
	RatingScore  float64     `json:"rating_score"`
	MatchTier    int32       `json:"match_tier"`
	LikedByMe    bool        `json:"liked_by_me"`
	Images       []string    `json:"images"`
}

type MutualMatch struct {
	ID            uuid.UUID `json:"id"`
	Username      string    `json:"username"`
	AvatarURL     *string   `json:"avatar_url"`
	RatingAverage float64   `json:"rating_average"`
	RatingScore   float64   `json:"rating_score"`
	CanTeachMe    []string  `json:"can_teach_me"`
	WantsFromMe   []string  `json:"wants_from_me"`
}

type FeedRepository interface {
	GetFeedPage(ctx context.Context, userID uuid.UUID, filter FeedFilter) ([]FeedPost, error)
	GetMutualMatches(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]MutualMatch, error)
}

type feedRepository struct {
	store *database.Store
}

func NewFeedRepository(store *database.Store) FeedRepository {
	return &feedRepository{store: store}
}

func (r *feedRepository) GetFeedPage(ctx context.Context, userID uuid.UUID, filter FeedFilter) ([]FeedPost, error) {
	params := sqlc.GetReciprocalFeedPageParams{Me: userID, PageLimit: filter.Limit}
	if filter.SkillID != nil {
		params.SkillID = pgtype.Int4{Int32: *filter.SkillID, Valid: true}
	}
	if filter.Type != nil {
		params.PostType = pgtype.Text{String: *filter.Type, Valid: true}
	}
	if filter.Cursor != nil {
		params.CursorID = uuid.NullUUID{UUID: filter.Cursor.ID, Valid: true}
		params.CursorTier = pgtype.Int4{Int32: filter.Cursor.Tier, Valid: true}
		params.CursorScore = pgtype.Numeric{
			Int: big.NewInt(int64(math.Round(filter.Cursor.Score * 1000))),
			Exp: -3, Valid: true,
		}
		createdAt := filter.Cursor.CreatedAt
		params.CursorCreatedAt = &createdAt
	}
	rows, err := r.store.Queries.GetReciprocalFeedPage(ctx, params)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	posts := make([]FeedPost, 0, len(rows))
	for _, row := range rows {
		var images []string
		if err := json.Unmarshal([]byte(row.Images), &images); err != nil {
			return nil, fmt.Errorf("decode feed post images: %w", err)
		}
		if images == nil {
			images = []string{}
		}
		posts = append(posts, FeedPost{
			ID: row.ID, Type: string(row.Type), Description: row.Description, LikeCount: row.LikeCount,
			CreatedAt: row.CreatedAt.UTC(), SkillID: row.SkillID, SkillName: row.SkillName,
			AuthorID: row.AuthorID, Username: row.Username, AvatarURL: textPointer(row.AvatarUrl),
			AuthorRating: row.AuthorRating, RatingScore: row.RatingScore, MatchTier: row.MatchTier,
			LikedByMe: row.LikedByMe, Images: images,
		})
	}
	return posts, nil
}

func (r *feedRepository) GetMutualMatches(ctx context.Context, userID uuid.UUID, limit, offset int32) ([]MutualMatch, error) {
	rows, err := r.store.Queries.GetMutualMatches(ctx, sqlc.GetMutualMatchesParams{
		Me: userID, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	matches := make([]MutualMatch, 0, len(rows))
	for _, row := range rows {
		var canTeachMe, wantsFromMe []string
		if err := json.Unmarshal([]byte(row.CanTeachMe), &canTeachMe); err != nil {
			return nil, fmt.Errorf("decode mutual match skills: %w", err)
		}
		if err := json.Unmarshal([]byte(row.WantsFromMe), &wantsFromMe); err != nil {
			return nil, fmt.Errorf("decode mutual match skills: %w", err)
		}
		if canTeachMe == nil {
			canTeachMe = []string{}
		}
		if wantsFromMe == nil {
			wantsFromMe = []string{}
		}
		matches = append(matches, MutualMatch{
			ID: row.ID, Username: row.Username, AvatarURL: textPointer(row.AvatarUrl),
			RatingAverage: row.RatingAverage, RatingScore: row.RatingScore,
			CanTeachMe: canTeachMe, WantsFromMe: wantsFromMe,
		})
	}
	return matches, nil
}
