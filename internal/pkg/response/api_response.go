package response

import (
	"time"

	"github.com/gofiber/fiber/v3"
)

type ApiResponse struct {
	Success   bool      `json:"success"`
	Message   string    `json:"message,omitempty"`
	Data      any       `json:"data,omitempty"`
	Meta      *Meta     `json:"meta,omitempty"`
	Error     *ApiError `json:"error,omitempty"`
	Timestamp time.Time `json:"timestamp"`
}

type Meta struct {
	Limit      int    `json:"limit,omitempty"`
	Offset     int    `json:"offset,omitempty"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more,omitempty"`
}

type ApiError struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

func OK(c fiber.Ctx, message string, data any) error {
	return write(c, fiber.StatusOK, ApiResponse{
		Success: true, Message: message, Data: data, Timestamp: time.Now().UTC(),
	})
}

func OKWithMeta(c fiber.Ctx, message string, data any, meta *Meta) error {
	return write(c, fiber.StatusOK, ApiResponse{
		Success: true, Message: message, Data: data, Meta: meta, Timestamp: time.Now().UTC(),
	})
}

func Created(c fiber.Ctx, message string, data any) error {
	return write(c, fiber.StatusCreated, ApiResponse{
		Success: true, Message: message, Data: data, Timestamp: time.Now().UTC(),
	})
}

func Fail(c fiber.Ctx, status int, code, message string, fields map[string]string) error {
	return write(c, status, ApiResponse{
		Success:   false,
		Error:     &ApiError{Code: code, Message: message, Fields: fields},
		Timestamp: time.Now().UTC(),
	})
}

func write(c fiber.Ctx, status int, response ApiResponse) error {
	return c.Status(status).JSON(response)
}
