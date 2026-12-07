package service

import (
	"context"
	"errors"
	"testing"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type categoryAdminRepositoryStub struct {
	repository.AdminRepository
	adminID uuid.UUID
	name    string
}

func (r *categoryAdminRepositoryStub) CreateCategory(_ context.Context, adminID uuid.UUID, name string) (repository.AdminCategory, error) {
	r.adminID = adminID
	r.name = name
	return repository.AdminCategory{ID: 7, Name: name}, nil
}

func TestCreateCategoryTrimsNameAndAssociatesAdmin(t *testing.T) {
	repo := &categoryAdminRepositoryStub{}
	adminID := uuid.New()

	category, err := NewAdminService(repo, nil, nil, nil).CreateCategory(context.Background(), adminID, dto.AdminCreateCategoryRequest{
		Name: "  Music  ",
	})
	if err != nil {
		t.Fatalf("CreateCategory() error = %v", err)
	}
	if category.ID != 7 || category.Name != "Music" || repo.adminID != adminID || repo.name != "Music" {
		t.Fatalf("unexpected created category: category=%+v repo=%+v", category, repo)
	}
}

func TestCreateCategoryRejectsBlankName(t *testing.T) {
	repo := &categoryAdminRepositoryStub{}
	_, err := NewAdminService(repo, nil, nil, nil).CreateCategory(context.Background(), uuid.New(), dto.AdminCreateCategoryRequest{
		Name: "   ",
	})
	var appErr *domain.Error
	if !errors.As(err, &appErr) || appErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("CreateCategory() error = %v, want validation error", err)
	}
	if repo.name != "" {
		t.Fatalf("repository called with name %q for blank input", repo.name)
	}
}
