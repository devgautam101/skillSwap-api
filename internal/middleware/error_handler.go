package middleware

import (
	"errors"
	"log/slog"

	"skillsApi/internal/domain"
	"skillsApi/internal/pkg/response"
	apivalidator "skillsApi/internal/pkg/validator"

	"github.com/gofiber/fiber/v3"
)

func ErrorHandler(c fiber.Ctx, err error) error {
	var validationErr *apivalidator.ValidationError
	if errors.As(err, &validationErr) {
		return response.Fail(c, fiber.StatusUnprocessableEntity, "VALIDATION_ERROR", "request validation failed", validationErr.Fields)
	}

	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		code := "HTTP_ERROR"
		if fiberErr.Code == fiber.StatusNotFound {
			code = "NOT_FOUND"
		}
		return response.Fail(c, fiberErr.Code, code, fiberErr.Message, nil)
	}

	appErr := domain.MapError(err)
	if appErr.Status >= fiber.StatusInternalServerError {
		slog.ErrorContext(c, "request failed", slog.String("error", err.Error()))
	}
	return response.Fail(c, appErr.Status, appErr.Code, appErr.Message, nil)
}
