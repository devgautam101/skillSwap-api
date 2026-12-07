package repository

import (
	"context"
	"strings"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/dto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type CatalogSkill struct {
	ID           int32  `json:"id"`
	Name         string `json:"name"`
	Slug         string `json:"slug"`
	CategoryID   int16  `json:"category_id"`
	CategoryName string `json:"category_name"`
}

type CatalogCategory struct {
	ID   int16  `json:"id"`
	Name string `json:"name"`
}

type SkillRepository interface {
	ListCategories(ctx context.Context) ([]CatalogCategory, error)
	ListCatalog(ctx context.Context) ([]CatalogSkill, error)
	Autocomplete(ctx context.Context, query string) ([]CatalogSkill, error)
	Suggest(ctx context.Context, userID uuid.UUID, categoryID int16, name, slug string) (int32, error)
	GetOffered(ctx context.Context, userID uuid.UUID) ([]SkillSummary, error)
	GetWanted(ctx context.Context, userID uuid.UUID) ([]SkillSummary, error)
	UpsertOffered(ctx context.Context, userID uuid.UUID, request dto.UpsertOfferedSkillRequest) error
	DeleteOffered(ctx context.Context, userID uuid.UUID, skillID int32) error
	UpsertWanted(ctx context.Context, userID uuid.UUID, request dto.UpsertWantedSkillRequest) error
	DeleteWanted(ctx context.Context, userID uuid.UUID, skillID int32) error
}

type skillRepository struct {
	store *database.Store
}

func NewSkillRepository(store *database.Store) SkillRepository {
	return &skillRepository{store: store}
}

func (r *skillRepository) ListCategories(ctx context.Context) ([]CatalogCategory, error) {
	rows, err := r.store.Queries.ListSkillCategories(ctx)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]CatalogCategory, 0, len(rows))
	for _, row := range rows {
		result = append(result, CatalogCategory{ID: row.ID, Name: row.Name})
	}
	return result, nil
}

func (r *skillRepository) ListCatalog(ctx context.Context) ([]CatalogSkill, error) {
	rows, err := r.store.Queries.ListApprovedSkills(ctx)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]CatalogSkill, 0, len(rows))
	for _, row := range rows {
		result = append(result, CatalogSkill{
			ID: row.ID, Name: row.Name, Slug: row.Slug, CategoryID: row.CategoryID, CategoryName: row.CategoryName,
		})
	}
	return result, nil
}

func (r *skillRepository) Autocomplete(ctx context.Context, query string) ([]CatalogSkill, error) {
	rows, err := r.store.Queries.SearchSkillsAutocomplete(ctx, strings.TrimSpace(query))
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]CatalogSkill, 0, len(rows))
	for _, row := range rows {
		result = append(result, CatalogSkill{ID: row.ID, Name: row.Name, Slug: row.Slug})
	}
	return result, nil
}

func (r *skillRepository) Suggest(ctx context.Context, userID uuid.UUID, categoryID int16, name, slug string) (int32, error) {
	_ = userID
	id, err := r.store.Queries.SuggestSkill(ctx, sqlc.SuggestSkillParams{
		CategoryID: categoryID, Name: name, Slug: slug,
	})
	if err != nil {
		return 0, mapRepositoryError(err)
	}
	return id, nil
}

func (r *skillRepository) GetOffered(ctx context.Context, userID uuid.UUID) ([]SkillSummary, error) {
	rows, err := r.store.Queries.GetOfferedSkillsForUser(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]SkillSummary, 0, len(rows))
	for _, row := range rows {
		result = append(result, SkillSummary{
			ID: row.SkillID, Name: row.Name, Slug: row.Slug, Level: string(row.Level),
			YearsExperience: int16Pointer(row.YearsExperience), Description: textPointer(row.Description),
		})
	}
	return result, nil
}

func (r *skillRepository) GetWanted(ctx context.Context, userID uuid.UUID) ([]SkillSummary, error) {
	rows, err := r.store.Queries.GetWantedSkillsForUser(ctx, userID)
	if err != nil {
		return nil, mapRepositoryError(err)
	}
	result := make([]SkillSummary, 0, len(rows))
	for _, row := range rows {
		result = append(result, SkillSummary{ID: row.SkillID, Name: row.Name, Slug: row.Slug, Note: textPointer(row.Note)})
	}
	return result, nil
}

func (r *skillRepository) UpsertOffered(ctx context.Context, userID uuid.UUID, request dto.UpsertOfferedSkillRequest) error {
	var years pgtype.Int2
	if request.YearsExperience != nil {
		years = pgtype.Int2{Int16: *request.YearsExperience, Valid: true}
	}
	_, err := r.store.Queries.UpsertOfferedSkill(ctx, sqlc.UpsertOfferedSkillParams{
		UserID: userID, SkillID: request.SkillID, Level: sqlc.SkillLevel(request.Level),
		YearsExperience: years, Description: nullableText(request.Description),
	})
	return mapRepositoryError(err)
}

func (r *skillRepository) DeleteOffered(ctx context.Context, userID uuid.UUID, skillID int32) error {
	return mapRepositoryError(r.store.Queries.DeleteOfferedSkill(ctx, sqlc.DeleteOfferedSkillParams{
		UserID: userID, SkillID: skillID,
	}))
}

func (r *skillRepository) UpsertWanted(ctx context.Context, userID uuid.UUID, request dto.UpsertWantedSkillRequest) error {
	_, err := r.store.Queries.UpsertWantedSkill(ctx, sqlc.UpsertWantedSkillParams{
		UserID: userID, SkillID: request.SkillID, Note: nullableText(request.Note),
	})
	return mapRepositoryError(err)
}

func (r *skillRepository) DeleteWanted(ctx context.Context, userID uuid.UUID, skillID int32) error {
	return mapRepositoryError(r.store.Queries.DeleteWantedSkill(ctx, sqlc.DeleteWantedSkillParams{
		UserID: userID, SkillID: skillID,
	}))
}
