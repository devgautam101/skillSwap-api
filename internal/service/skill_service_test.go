package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type skillRepositoryStub struct {
	categories        []repository.CatalogCategory
	catalog           []repository.CatalogSkill
	autocompleteQuery string
	offered           []repository.SkillSummary
	wanted            []repository.SkillSummary
	suggestedUserID   uuid.UUID
	suggestedCategory int16
	suggestedName     string
	suggestedSlug     string
}

func (r *skillRepositoryStub) ListCategories(context.Context) ([]repository.CatalogCategory, error) {
	return r.categories, nil
}

func (r *skillRepositoryStub) ListCatalog(context.Context) ([]repository.CatalogSkill, error) {
	return r.catalog, nil
}

func (r *skillRepositoryStub) Autocomplete(_ context.Context, query string) ([]repository.CatalogSkill, error) {
	r.autocompleteQuery = query
	return nil, nil
}

func (r *skillRepositoryStub) Suggest(_ context.Context, userID uuid.UUID, categoryID int16, name, slug string) (int32, error) {
	r.suggestedUserID = userID
	r.suggestedCategory = categoryID
	r.suggestedName = name
	r.suggestedSlug = slug
	return 42, nil
}

func (r *skillRepositoryStub) GetOffered(context.Context, uuid.UUID) ([]repository.SkillSummary, error) {
	return r.offered, nil
}

func (r *skillRepositoryStub) GetWanted(context.Context, uuid.UUID) ([]repository.SkillSummary, error) {
	return r.wanted, nil
}

func (*skillRepositoryStub) UpsertOffered(context.Context, uuid.UUID, dto.UpsertOfferedSkillRequest) error {
	return nil
}

func (*skillRepositoryStub) DeleteOffered(context.Context, uuid.UUID, int32) error {
	return nil
}

func (*skillRepositoryStub) UpsertWanted(context.Context, uuid.UUID, dto.UpsertWantedSkillRequest) error {
	return nil
}

func (*skillRepositoryStub) DeleteWanted(context.Context, uuid.UUID, int32) error {
	return nil
}

func TestSkillCategoriesGroupsCatalogByCategory(t *testing.T) {
	repo := &skillRepositoryStub{
		categories: []repository.CatalogCategory{
			{ID: 1, Name: "Technology"},
			{ID: 2, Name: "Crafts"},
			{ID: 3, Name: "Music"},
		},
		catalog: []repository.CatalogSkill{
			{ID: 1, Name: "Go", CategoryID: 1, CategoryName: "Technology"},
			{ID: 2, Name: "Rust", CategoryID: 1, CategoryName: "Technology"},
			{ID: 3, Name: "Pottery", CategoryID: 2, CategoryName: "Crafts"},
		},
	}

	categories, err := NewSkillService(repo).Categories(context.Background())
	if err != nil {
		t.Fatalf("Categories() error = %v", err)
	}
	if len(categories) != 3 || categories[0].ID != 1 || categories[1].ID != 2 || categories[2].ID != 3 {
		t.Fatalf("unexpected categories: %+v", categories)
	}
	if len(categories[0].Skills) != 2 || categories[0].Skills[1].Name != "Rust" {
		t.Fatalf("first category skills = %+v, want Go and Rust", categories[0].Skills)
	}
	if len(categories[1].Skills) != 1 || categories[1].Skills[0].Name != "Pottery" {
		t.Fatalf("second category skills = %+v, want Pottery", categories[1].Skills)
	}
	if len(categories[2].Skills) != 0 {
		t.Fatalf("empty category skills = %+v, want no skills", categories[2].Skills)
	}
}

func TestSkillAutocompleteTrimsQuery(t *testing.T) {
	repo := &skillRepositoryStub{}
	if _, err := NewSkillService(repo).Autocomplete(context.Background(), "  pottery  "); err != nil {
		t.Fatalf("Autocomplete() error = %v", err)
	}
	if repo.autocompleteQuery != "pottery" {
		t.Fatalf("query = %q, want trimmed query", repo.autocompleteQuery)
	}
}

func TestSuggestSkillTrimsNameAndCreatesSlug(t *testing.T) {
	repo := &skillRepositoryStub{}
	userID := uuid.New()
	id, err := NewSkillService(repo).Suggest(context.Background(), userID, dto.SuggestSkillRequest{
		CategoryID: 2, Name: "  Pottery for Beginners!  ",
	})
	if err != nil {
		t.Fatalf("Suggest() error = %v", err)
	}
	if id != 42 || repo.suggestedUserID != userID || repo.suggestedCategory != 2 ||
		repo.suggestedName != "Pottery for Beginners!" {
		t.Fatalf("unexpected suggestion forwarded to repository: id=%d repo=%+v", id, repo)
	}
	const slugPrefix = "pottery-for-beginners-"
	if !strings.HasPrefix(repo.suggestedSlug, slugPrefix) {
		t.Fatalf("slug = %q, want prefix %q", repo.suggestedSlug, slugPrefix)
	}
	suffix := strings.TrimPrefix(repo.suggestedSlug, slugPrefix)
	if len(suffix) != 8 {
		t.Fatalf("slug suffix = %q, want 8 hexadecimal characters", suffix)
	}
	if _, err := strconv.ParseUint(suffix, 16, 32); err != nil {
		t.Fatalf("slug suffix = %q, want hexadecimal: %v", suffix, err)
	}
}

func TestSuggestSkillRejectsBlankName(t *testing.T) {
	_, err := NewSkillService(&skillRepositoryStub{}).Suggest(context.Background(), uuid.New(), dto.SuggestSkillRequest{
		CategoryID: 1, Name: "   ",
	})
	var appErr *domain.Error
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("Suggest() error = %v, want VALIDATION_ERROR", err)
	}
}

func TestSkillFormCombinesOfferedAndWantedSelections(t *testing.T) {
	years := int16(4)
	description := "Backend development"
	note := "Looking for a mentor"
	repo := &skillRepositoryStub{
		catalog: []repository.CatalogSkill{
			{ID: 1, Name: "Go", Slug: "go", CategoryID: 1, CategoryName: "Technology"},
			{ID: 2, Name: "Pottery", Slug: "pottery", CategoryID: 2, CategoryName: "Crafts"},
		},
		offered: []repository.SkillSummary{{
			ID: 1, Level: "advanced", YearsExperience: &years, Description: &description,
		}},
		wanted: []repository.SkillSummary{{ID: 1, Note: &note}},
	}

	form, err := NewSkillService(repo).GetForm(context.Background(), uuid.New())
	if err != nil {
		t.Fatalf("GetForm() error = %v", err)
	}
	if len(form) != 2 {
		t.Fatalf("GetForm() returned %d items, want 2", len(form))
	}
	if !form[0].IShare || !form[0].IWant || form[0].Level == nil || *form[0].Level != "advanced" ||
		form[0].YearsExperience == nil || *form[0].YearsExperience != years ||
		form[0].Description == nil || *form[0].Description != description ||
		form[0].Note == nil || *form[0].Note != note {
		t.Fatalf("selected skill form data was not merged: %+v", form[0])
	}
	if form[1].IShare || form[1].IWant {
		t.Fatalf("unselected skill marked selected: %+v", form[1])
	}
}
