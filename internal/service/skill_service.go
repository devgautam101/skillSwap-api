package service

import (
	"context"
	"strings"
	"unicode"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type SkillCategory struct {
	ID     int16                     `json:"id"`
	Name   string                    `json:"name"`
	Skills []repository.CatalogSkill `json:"skills"`
}

type SkillFormItem struct {
	ID              int32   `json:"id"`
	Name            string  `json:"name"`
	Slug            string  `json:"slug"`
	CategoryID      int16   `json:"category_id"`
	CategoryName    string  `json:"category_name"`
	IShare          bool    `json:"i_share"`
	Level           *string `json:"level,omitempty"`
	YearsExperience *int16  `json:"years_experience,omitempty"`
	Description     *string `json:"description,omitempty"`
	IWant           bool    `json:"i_want"`
	Note            *string `json:"note,omitempty"`
}

type SkillService interface {
	Categories(ctx context.Context) ([]SkillCategory, error)
	Autocomplete(ctx context.Context, query string) ([]repository.CatalogSkill, error)
	Suggest(ctx context.Context, userID uuid.UUID, request dto.SuggestSkillRequest) (int32, error)
	GetForm(ctx context.Context, userID uuid.UUID) ([]SkillFormItem, error)
	UpsertOffered(ctx context.Context, userID uuid.UUID, request dto.UpsertOfferedSkillRequest) error
	DeleteOffered(ctx context.Context, userID uuid.UUID, skillID int32) error
	UpsertWanted(ctx context.Context, userID uuid.UUID, request dto.UpsertWantedSkillRequest) error
	DeleteWanted(ctx context.Context, userID uuid.UUID, skillID int32) error
}

type skillService struct {
	repo repository.SkillRepository
}

func NewSkillService(repo repository.SkillRepository) SkillService {
	return &skillService{repo: repo}
}

func (s *skillService) Categories(ctx context.Context) ([]SkillCategory, error) {
	catalogCategories, err := s.repo.ListCategories(ctx)
	if err != nil {
		return nil, err
	}
	skills, err := s.repo.ListCatalog(ctx)
	if err != nil {
		return nil, err
	}
	categories := make([]SkillCategory, 0, len(catalogCategories))
	categoryIndexes := make(map[int16]int)
	for _, category := range catalogCategories {
		categoryIndexes[category.ID] = len(categories)
		categories = append(categories, SkillCategory{
			ID: category.ID, Name: category.Name, Skills: make([]repository.CatalogSkill, 0),
		})
	}
	for _, skill := range skills {
		index, exists := categoryIndexes[skill.CategoryID]
		if !exists {
			index = len(categories)
			categoryIndexes[skill.CategoryID] = index
			categories = append(categories, SkillCategory{
				ID: skill.CategoryID, Name: skill.CategoryName, Skills: make([]repository.CatalogSkill, 0),
			})
		}
		categories[index].Skills = append(categories[index].Skills, skill)
	}
	return categories, nil
}

func (s *skillService) Autocomplete(ctx context.Context, query string) ([]repository.CatalogSkill, error) {
	return s.repo.Autocomplete(ctx, strings.TrimSpace(query))
}

func (s *skillService) Suggest(ctx context.Context, userID uuid.UUID, request dto.SuggestSkillRequest) (int32, error) {
	name := strings.TrimSpace(request.Name)
	if name == "" {
		return 0, domain.NewError(422, "VALIDATION_ERROR", "skill name is required")
	}
	slug := skillSlug(name) + "-" + uuid.NewString()[:8]
	return s.repo.Suggest(ctx, userID, request.CategoryID, name, slug)
}

func (s *skillService) GetForm(ctx context.Context, userID uuid.UUID) ([]SkillFormItem, error) {
	catalog, err := s.repo.ListCatalog(ctx)
	if err != nil {
		return nil, err
	}
	offered, err := s.repo.GetOffered(ctx, userID)
	if err != nil {
		return nil, err
	}
	wanted, err := s.repo.GetWanted(ctx, userID)
	if err != nil {
		return nil, err
	}
	offeredByID := make(map[int32]repository.SkillSummary, len(offered))
	for _, skill := range offered {
		offeredByID[skill.ID] = skill
	}
	wantedByID := make(map[int32]repository.SkillSummary, len(wanted))
	for _, skill := range wanted {
		wantedByID[skill.ID] = skill
	}
	result := make([]SkillFormItem, 0, len(catalog))
	for _, skill := range catalog {
		item := SkillFormItem{
			ID: skill.ID, Name: skill.Name, Slug: skill.Slug,
			CategoryID: skill.CategoryID, CategoryName: skill.CategoryName,
		}
		if existing, ok := offeredByID[skill.ID]; ok {
			item.IShare = true
			level := existing.Level
			item.Level = &level
			item.YearsExperience = existing.YearsExperience
			item.Description = existing.Description
		}
		if existing, ok := wantedByID[skill.ID]; ok {
			item.IWant = true
			item.Note = existing.Note
		}
		result = append(result, item)
	}
	return result, nil
}

func (s *skillService) UpsertOffered(ctx context.Context, userID uuid.UUID, request dto.UpsertOfferedSkillRequest) error {
	return s.repo.UpsertOffered(ctx, userID, request)
}

func (s *skillService) DeleteOffered(ctx context.Context, userID uuid.UUID, skillID int32) error {
	return s.repo.DeleteOffered(ctx, userID, skillID)
}

func (s *skillService) UpsertWanted(ctx context.Context, userID uuid.UUID, request dto.UpsertWantedSkillRequest) error {
	return s.repo.UpsertWanted(ctx, userID, request)
}

func (s *skillService) DeleteWanted(ctx context.Context, userID uuid.UUID, skillID int32) error {
	return s.repo.DeleteWanted(ctx, userID, skillID)
}

func skillSlug(name string) string {
	var slug strings.Builder
	lastHyphen := false
	for _, char := range strings.ToLower(name) {
		if char < unicode.MaxASCII && ((char >= 'a' && char <= 'z') || (char >= '0' && char <= '9')) {
			slug.WriteRune(char)
			lastHyphen = false
			continue
		}
		if slug.Len() > 0 && !lastHyphen {
			slug.WriteByte('-')
			lastHyphen = true
		}
	}
	result := strings.Trim(slug.String(), "-")
	if result == "" {
		return "skill"
	}
	return result
}
