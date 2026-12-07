package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"skillsApi/internal/service"

	"github.com/gofiber/fiber/v3"
)

type categoryOnlySkillService struct {
	service.SkillService
}

func (categoryOnlySkillService) Categories(context.Context) ([]service.SkillCategory, error) {
	return []service.SkillCategory{}, nil
}

func TestSkillCategoriesRemainPublicAfterProfileRoutesRegister(t *testing.T) {
	app := fiber.New()
	NewProfileHandler(nil, nil, 0).Register(app, nil, nil)
	NewSkillHandler(categoryOnlySkillService{}, nil).Register(app, nil, nil)

	response, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/v1/skills/categories", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", response.StatusCode, http.StatusOK)
	}
}
