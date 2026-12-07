package repository

import (
	"context"
	"time"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/domain"
	"skillsApi/internal/dto"

	"github.com/google/uuid"
)

type PostImage struct {
	ID       uuid.UUID `json:"id"`
	URL      string    `json:"url"`
	Position int16     `json:"position"`
}

type PostDetail struct {
	ID           uuid.UUID   `json:"id"`
	UserID       uuid.UUID   `json:"user_id"`
	Username     string      `json:"username"`
	AvatarURL    *string     `json:"avatar_url"`
	SkillID      int32       `json:"skill_id"`
	SkillName    string      `json:"skill_name"`
	Type         string      `json:"type"`
	Description  string      `json:"description"`
	LikeCount    int32       `json:"like_count"`
	CreatedAt    time.Time   `json:"created_at"`
	AuthorRating float64     `json:"author_rating"`
	LikedByMe    bool        `json:"liked_by_me"`
	Images       []PostImage `json:"images"`
}

type PostCard struct {
	ID          uuid.UUID `json:"id"`
	UserID      uuid.UUID `json:"user_id"`
	Username    string    `json:"username"`
	AvatarURL   *string   `json:"avatar_url"`
	SkillID     int32     `json:"skill_id"`
	SkillName   string    `json:"skill_name"`
	Type        string    `json:"type"`
	Description string    `json:"description"`
	LikeCount   int32     `json:"like_count"`
	CreatedAt   time.Time `json:"created_at"`
	CoverURL    string    `json:"cover_url"`
}

type PostLike struct {
	UserID    uuid.UUID `json:"user_id"`
	Username  string    `json:"username"`
	AvatarURL *string   `json:"avatar_url"`
	CreatedAt time.Time `json:"created_at"`
}

type PostRepository interface {
	CreateWithImages(ctx context.Context, postID, userID uuid.UUID, request dto.CreatePostRequest, imageURLs []string) error
	FindPost(ctx context.Context, postID, viewerID uuid.UUID) (PostDetail, error)
	Search(ctx context.Context, query string, limit, offset int32) ([]PostCard, error)
	UserPosts(ctx context.Context, targetUser uuid.UUID, limit, offset int32) ([]PostCard, error)
	UpdateDescription(ctx context.Context, postID, userID uuid.UUID, description string) error
	AddImages(ctx context.Context, postID, userID uuid.UUID, imageURLs []string) error
	RemoveImage(ctx context.Context, postID, userID, imageID uuid.UUID) (string, error)
	Archive(ctx context.Context, postID, userID uuid.UUID, purgeMedia bool) ([]string, error)
	Like(ctx context.Context, postID, userID uuid.UUID) error
	Unlike(ctx context.Context, postID, userID uuid.UUID) error
	Likes(ctx context.Context, postID uuid.UUID, limit, offset int32) ([]PostLike, error)
}

type postRepository struct {
	store *database.Store
}

func NewPostRepository(store *database.Store) PostRepository {
	return &postRepository{store: store}
}

func (r *postRepository) CreateWithImages(ctx context.Context, postID, userID uuid.UUID, request dto.CreatePostRequest, imageURLs []string) error {
	return r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.CreatePost(ctx, sqlc.CreatePostParams{
			ID: postID, UserID: userID, SkillID: request.SkillID,
			Type: sqlc.PostType(request.Type), Description: request.Description,
		}); err != nil {
			return mapRepositoryError(err)
		}
		for position, imageURL := range imageURLs {
			if err := q.AddPostImage(ctx, sqlc.AddPostImageParams{
				PostID: postID, Url: imageURL, Position: int16(position),
			}); err != nil {
				return mapRepositoryError(err)
			}
		}
		return nil
	})
}

func (r *postRepository) FindPost(ctx context.Context, postID, viewerID uuid.UUID) (PostDetail, error) {
	row, err := r.store.Queries.GetPost(ctx, sqlc.GetPostParams{PostID: postID, ViewerID: viewerID})
	if err != nil {
		return PostDetail{}, mapRepositoryError(err)
	}
	imageRows, err := r.store.Queries.ListPostImages(ctx, postID)
	if err != nil {
		return PostDetail{}, mapRepositoryError(err)
	}
	images := make([]PostImage, 0, len(imageRows))
	for _, image := range imageRows {
		images = append(images, PostImage{ID: image.ID, URL: image.Url, Position: image.Position})
	}
	return PostDetail{
		ID: row.ID, UserID: row.UserID, Username: row.Username, AvatarURL: textPointer(row.AvatarUrl),
		SkillID: row.SkillID, SkillName: row.SkillName, Type: string(row.Type), Description: row.Description,
		LikeCount: row.LikeCount, CreatedAt: row.CreatedAt.UTC(),
		AuthorRating: row.AuthorRating, LikedByMe: row.LikedByMe, Images: images,
	}, nil
}

func (r *postRepository) Search(ctx context.Context, query string, limit, offset int32) ([]PostCard, error) {
	rows, err := r.store.Queries.SearchPosts(ctx, sqlc.SearchPostsParams{
		Query: query, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]PostCard, 0, len(rows))
	for _, row := range rows {
		result = append(result, PostCard{
			ID: row.ID, UserID: row.UserID, Username: row.Username, AvatarURL: textPointer(row.AvatarUrl),
			SkillID: row.SkillID, SkillName: row.SkillName, Type: string(row.Type),
			Description: row.Description, LikeCount: row.LikeCount,
			CreatedAt: row.CreatedAt.UTC(), CoverURL: row.CoverUrl,
		})
	}
	return result, nil
}

func (r *postRepository) UserPosts(ctx context.Context, targetUser uuid.UUID, limit, offset int32) ([]PostCard, error) {
	if _, err := r.store.Queries.EnsureActiveUser(ctx, targetUser); err != nil {
		return nil, mapRepositoryError(err)
	}
	rows, err := r.store.Queries.GetUserPosts(ctx, sqlc.GetUserPostsParams{
		TargetUser: targetUser, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]PostCard, 0, len(rows))
	for _, row := range rows {
		result = append(result, PostCard{
			ID: row.ID, SkillID: row.SkillID, SkillName: row.SkillName, Type: string(row.Type),
			Description: row.Description, LikeCount: row.LikeCount,
			CreatedAt: row.CreatedAt.UTC(), CoverURL: row.CoverUrl,
		})
	}
	return result, nil
}

func (r *postRepository) UpdateDescription(ctx context.Context, postID, userID uuid.UUID, description string) error {
	_, err := r.store.Queries.UpdatePost(ctx, sqlc.UpdatePostParams{
		ID: postID, UserID: userID, Description: description,
	})
	return mapRepositoryError(err)
}

func (r *postRepository) AddImages(ctx context.Context, postID, userID uuid.UUID, imageURLs []string) error {
	return r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.LockPostForOwner(ctx, sqlc.LockPostForOwnerParams{ID: postID, UserID: userID}); err != nil {
			return mapRepositoryError(err)
		}
		imageCount, err := q.CountPostImages(ctx, postID)
		if err != nil {
			return mapRepositoryError(err)
		}
		if imageCount+int32(len(imageURLs)) > 5 {
			return domain.NewError(422, "IMAGE_COUNT_EXCEEDED", "a post may have no more than five images")
		}
		for _, imageURL := range imageURLs {
			position, err := q.NextAvailablePostImagePosition(ctx, postID)
			if err != nil {
				return mapRepositoryError(err)
			}
			if err := q.AddPostImage(ctx, sqlc.AddPostImageParams{
				PostID: postID, Url: imageURL, Position: position,
			}); err != nil {
				return mapRepositoryError(err)
			}
		}
		return nil
	})
}

func (r *postRepository) RemoveImage(ctx context.Context, postID, userID, imageID uuid.UUID) (string, error) {
	var imageURL string
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.LockPostForOwner(ctx, sqlc.LockPostForOwnerParams{ID: postID, UserID: userID}); err != nil {
			return mapRepositoryError(err)
		}
		var err error
		imageURL, err = q.DeletePostImage(ctx, sqlc.DeletePostImageParams{
			ImageID: imageID, PostID: postID, UserID: userID,
		})
		return mapRepositoryError(err)
	})
	if err != nil {
		return "", err
	}
	return imageURL, nil
}

func (r *postRepository) Archive(ctx context.Context, postID, userID uuid.UUID, purgeMedia bool) ([]string, error) {
	var imageURLs []string
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if _, err := q.LockPostForOwner(ctx, sqlc.LockPostForOwnerParams{ID: postID, UserID: userID}); err != nil {
			return mapRepositoryError(err)
		}
		if purgeMedia {
			urls, err := q.DeletePostImages(ctx, sqlc.DeletePostImagesParams{ID: postID, UserID: userID})
			if err != nil {
				return mapRepositoryError(err)
			}
			imageURLs = urls
		}
		if _, err := q.ArchivePost(ctx, sqlc.ArchivePostParams{ID: postID, UserID: userID}); err != nil {
			return mapRepositoryError(err)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return imageURLs, nil
}

func (r *postRepository) Like(ctx context.Context, postID, userID uuid.UUID) error {
	_, err := r.store.Queries.LikePost(ctx, sqlc.LikePostParams{PostID: postID, UserID: userID})
	return mapRepositoryError(err)
}

func (r *postRepository) Unlike(ctx context.Context, postID, userID uuid.UUID) error {
	_, err := r.store.Queries.UnlikePost(ctx, sqlc.UnlikePostParams{PostID: postID, UserID: userID})
	return mapRepositoryError(err)
}

func (r *postRepository) Likes(ctx context.Context, postID uuid.UUID, limit, offset int32) ([]PostLike, error) {
	if _, err := r.store.Queries.EnsureActivePost(ctx, postID); err != nil {
		return nil, mapRepositoryError(err)
	}
	rows, err := r.store.Queries.ListPostLikes(ctx, sqlc.ListPostLikesParams{
		PostID: postID, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]PostLike, 0, len(rows))
	for _, row := range rows {
		result = append(result, PostLike{
			UserID: row.ID, Username: row.Username, AvatarURL: textPointer(row.AvatarUrl),
			CreatedAt: row.CreatedAt.UTC(),
		})
	}
	return result, nil
}
