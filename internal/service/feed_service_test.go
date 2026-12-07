package service

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

func TestFeedReturnsCursorForLastVisiblePost(t *testing.T) {
	firstID := uuid.New()
	lastID := uuid.New()
	repo := &feedRepositoryStub{posts: []repository.FeedPost{
		{ID: firstID, MatchTier: 2, RatingScore: 4.125, CreatedAt: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
		{ID: lastID, MatchTier: 1, RatingScore: 3.75, CreatedAt: time.Date(2025, 1, 2, 0, 0, 0, 0, time.UTC)},
		{ID: uuid.New(), MatchTier: 0, RatingScore: 3.5, CreatedAt: time.Date(2025, 1, 3, 0, 0, 0, 0, time.UTC)},
	}}
	svc := NewFeedService(repo)

	page, err := svc.Feed(context.Background(), uuid.New(), dto.FeedQuery{Limit: 2})
	if err != nil {
		t.Fatalf("Feed() error = %v", err)
	}
	if !page.HasMore || len(page.Posts) != 2 {
		t.Fatalf("page has_more=%t, posts=%d; want true and 2", page.HasMore, len(page.Posts))
	}
	cursor, err := decodeFeedCursor(page.NextCursor)
	if err != nil {
		t.Fatalf("decode next cursor: %v", err)
	}
	if cursor.ID != lastID || cursor.Tier != 1 || cursor.Score != 3.75 {
		t.Fatalf("cursor = %+v, want last visible post", cursor)
	}
	if repo.filter.Limit != 3 {
		t.Fatalf("repository limit = %d, want limit+1", repo.filter.Limit)
	}
}

func TestFeedRejectsInvalidCursor(t *testing.T) {
	payload, err := json.Marshal(feedCursorPayload{
		Tier: 3, Score: 3.5, CreatedAt: time.Now().UTC(), ID: uuid.New(),
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	_, err = NewFeedService(&feedRepositoryStub{}).Feed(context.Background(), uuid.New(), dto.FeedQuery{
		Cursor: encoded,
	})
	appErr, ok := err.(*domain.Error)
	if !ok || appErr.Code != "INVALID_CURSOR" {
		t.Fatalf("Feed() error = %v, want INVALID_CURSOR", err)
	}
}

type feedRepositoryStub struct {
	posts  []repository.FeedPost
	filter repository.FeedFilter
}

func (s *feedRepositoryStub) GetFeedPage(_ context.Context, _ uuid.UUID, filter repository.FeedFilter) ([]repository.FeedPost, error) {
	s.filter = filter
	return s.posts, nil
}

func (*feedRepositoryStub) GetMutualMatches(context.Context, uuid.UUID, int32, int32) ([]repository.MutualMatch, error) {
	return nil, nil
}

var _ repository.FeedRepository = (*feedRepositoryStub)(nil)
