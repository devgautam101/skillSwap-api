package handler

import (
	"context"
	"time"

	"skillsApi/internal/pkg/response"

	"github.com/gofiber/fiber/v3"
)

type pinger interface {
	Ping(ctx context.Context) error
}

type HealthHandler struct {
	database pinger
	storage  pinger
}

func NewHealthHandler(database, storage pinger) *HealthHandler {
	return &HealthHandler{database: database, storage: storage}
}

func (h *HealthHandler) Register(app fiber.Router) {
	app.Get("/health", h.Get)
}

func (h *HealthHandler) Get(c fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c, 2*time.Second)
	defer cancel()
	if err := h.database.Ping(ctx); err != nil {
		return response.Fail(c, fiber.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "database health check failed", nil)
	}
	if err := h.storage.Ping(ctx); err != nil {
		return response.Fail(c, fiber.StatusServiceUnavailable, "STORAGE_UNAVAILABLE", "object storage health check failed", nil)
	}
	return response.OK(c, "healthy", fiber.Map{"status": "ok"})
}
