package handler

import (
	"skillsApi/internal/domain"
	"skillsApi/internal/pkg/storage"

	"github.com/gofiber/fiber/v3"
)

type MediaHandler struct {
	storage storage.ObjectStorage
}

func NewMediaHandler(storage storage.ObjectStorage) *MediaHandler {
	return &MediaHandler{storage: storage}
}

func (h *MediaHandler) Register(app fiber.Router) {
	app.Get("/api/v1/media/*", h.Get)
}

func (h *MediaHandler) Get(c fiber.Ctx) error {
	object, contentType, size, err := h.storage.GetObject(c, c.Params("*"))
	if err != nil {
		appErr := domain.MapError(err)
		return appErr
	}
	defer object.Close()

	c.Set(fiber.HeaderContentType, contentType)
	c.Set(fiber.HeaderCacheControl, "public, max-age=31536000, immutable")
	return c.SendStream(object, int(size))
}
