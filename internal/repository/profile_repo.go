package repository

import (
	"context"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type SkillSummary struct {
	ID              int32   `json:"id"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	Level           string  `json:"level,omitempty"`
	YearsExperience *int16  `json:"years_experience,omitempty"`
	Description     *string `json:"description,omitempty"`
	Note            *string `json:"note,omitempty"`
}

type MyProfile struct {
	ID               uuid.UUID      `json:"id"`
	Username         string         `json:"username"`
	Email            string         `json:"email"`
	FullName         string         `json:"full_name"`
	Bio              *string        `json:"bio"`
	AvatarURL        *string        `json:"avatar_url"`
	City             *string        `json:"city"`
	Country          *string        `json:"country"`
	Timezone         string         `json:"timezone"`
	RatingAverage    float64        `json:"rating_average"`
	RatingCount      int32          `json:"rating_count"`
	CreditsAvailable int32          `json:"credits_available"`
	CreditsHeld      int32          `json:"credits_held"`
	PostCount        int64          `json:"post_count"`
	OfferedSkills    []SkillSummary `json:"offered_skills"`
	WantedSkills     []SkillSummary `json:"wanted_skills"`
}

type PublicProfile struct {
	ID            uuid.UUID      `json:"id"`
	Username      string         `json:"username"`
	FullName      string         `json:"full_name"`
	Bio           *string        `json:"bio"`
	AvatarURL     *string        `json:"avatar_url"`
	City          *string        `json:"city"`
	Country       *string        `json:"country"`
	RatingAverage float64        `json:"rating_average"`
	RatingCount   int32          `json:"rating_count"`
	PostCount     int64          `json:"post_count"`
	OfferedSkills []SkillSummary `json:"offered_skills"`
	WantedSkills  []SkillSummary `json:"wanted_skills"`
}

type AvatarUpdate struct {
	PreviousURL *string
	AvatarURL   *string
}

type ProfileRepository interface {
	GetMyProfile(ctx context.Context, userID uuid.UUID) (MyProfile, error)
	GetPublicProfile(ctx context.Context, userID uuid.UUID) (PublicProfile, error)
	UpdateProfile(ctx context.Context, userID uuid.UUID, fullName, bio, city, country, timezone *string) error
	ReplaceAvatar(ctx context.Context, userID uuid.UUID, avatarURL string) (AvatarUpdate, error)
	ClearAvatar(ctx context.Context, userID uuid.UUID) (*string, error)
}

type profileRepository struct {
	store *database.Store
}

func NewProfileRepository(store *database.Store) ProfileRepository {
	return &profileRepository{store: store}
}

func (r *profileRepository) GetMyProfile(ctx context.Context, userID uuid.UUID) (MyProfile, error) {
	row, err := r.store.Queries.GetMyProfile(ctx, userID)
	if err != nil {
		return MyProfile{}, mapRepositoryError(err)
	}
	offered, err := r.store.Queries.GetOfferedSkillsForUser(ctx, userID)
	if err != nil {
		return MyProfile{}, mapRepositoryError(err)
	}
	wanted, err := r.store.Queries.GetWantedSkillsForUser(ctx, userID)
	if err != nil {
		return MyProfile{}, mapRepositoryError(err)
	}

	result := MyProfile{
		ID: row.ID, Username: row.Username, Email: row.Email, FullName: row.FullName,
		Bio: textPointer(row.Bio), AvatarURL: textPointer(row.AvatarUrl),
		City: textPointer(row.City), Country: textPointer(row.Country), Timezone: row.Timezone,
		RatingAverage: row.RatingAvg, RatingCount: row.RatingCount,
		CreditsAvailable: row.CreditsAvailable, CreditsHeld: row.CreditsHeld, PostCount: row.PostCount,
		OfferedSkills: make([]SkillSummary, 0, len(offered)),
		WantedSkills:  make([]SkillSummary, 0, len(wanted)),
	}
	for _, skill := range offered {
		result.OfferedSkills = append(result.OfferedSkills, SkillSummary{
			ID: skill.SkillID, Name: skill.Name, Slug: skill.Slug, Level: string(skill.Level),
			YearsExperience: int16Pointer(skill.YearsExperience), Description: textPointer(skill.Description),
		})
	}
	for _, skill := range wanted {
		result.WantedSkills = append(result.WantedSkills, SkillSummary{
			ID: skill.SkillID, Name: skill.Name, Slug: skill.Slug, Note: textPointer(skill.Note),
		})
	}
	return result, nil
}

func (r *profileRepository) GetPublicProfile(ctx context.Context, userID uuid.UUID) (PublicProfile, error) {
	row, err := r.store.Queries.GetPublicProfile(ctx, userID)
	if err != nil {
		return PublicProfile{}, mapRepositoryError(err)
	}
	offered, err := r.store.Queries.GetOfferedSkillsForUser(ctx, userID)
	if err != nil {
		return PublicProfile{}, mapRepositoryError(err)
	}
	wanted, err := r.store.Queries.GetWantedSkillsForUser(ctx, userID)
	if err != nil {
		return PublicProfile{}, mapRepositoryError(err)
	}
	result := PublicProfile{
		ID: row.ID, Username: row.Username, FullName: row.FullName,
		Bio: textPointer(row.Bio), AvatarURL: textPointer(row.AvatarUrl),
		City: textPointer(row.City), Country: textPointer(row.Country),
		RatingAverage: row.RatingAvg, RatingCount: row.RatingCount, PostCount: row.PostCount,
		OfferedSkills: make([]SkillSummary, 0, len(offered)),
		WantedSkills:  make([]SkillSummary, 0, len(wanted)),
	}
	for _, skill := range offered {
		result.OfferedSkills = append(result.OfferedSkills, SkillSummary{
			ID: skill.SkillID, Name: skill.Name, Slug: skill.Slug, Level: string(skill.Level),
			YearsExperience: int16Pointer(skill.YearsExperience), Description: textPointer(skill.Description),
		})
	}
	for _, skill := range wanted {
		result.WantedSkills = append(result.WantedSkills, SkillSummary{
			ID: skill.SkillID, Name: skill.Name, Slug: skill.Slug, Note: textPointer(skill.Note),
		})
	}
	return result, nil
}

func (r *profileRepository) UpdateProfile(ctx context.Context, userID uuid.UUID, fullName, bio, city, country, timezone *string) error {
	_, err := r.store.Queries.UpdateProfile(ctx, sqlc.UpdateProfileParams{
		FullName: nullableText(fullName), Bio: nullableText(bio), City: nullableText(city),
		Country: nullableText(country), Timezone: nullableText(timezone), UserID: userID,
	})
	return mapRepositoryError(err)
}

func (r *profileRepository) ReplaceAvatar(ctx context.Context, userID uuid.UUID, avatarURL string) (AvatarUpdate, error) {
	row, err := r.store.Queries.ReplaceAvatar(ctx, sqlc.ReplaceAvatarParams{
		UserID: userID, AvatarUrl: pgtype.Text{String: avatarURL, Valid: true},
	})
	if err != nil {
		return AvatarUpdate{}, mapRepositoryError(err)
	}
	return AvatarUpdate{PreviousURL: textPointer(row.PreviousAvatarUrl), AvatarURL: textPointer(row.AvatarUrl)}, nil
}

func (r *profileRepository) ClearAvatar(ctx context.Context, userID uuid.UUID) (*string, error) {
	row, err := r.store.Queries.ClearAvatar(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	return textPointer(row.PreviousAvatarUrl), nil
}

func nullableText(value *string) pgtype.Text {
	if value == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *value, Valid: true}
}

func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	result := value.String
	return &result
}

func int16Pointer(value pgtype.Int2) *int16 {
	if !value.Valid {
		return nil
	}
	result := value.Int16
	return &result
}
