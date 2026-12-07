package middleware

import (
	"context"
	"errors"
	"strings"

	"skillsApi/internal/domain"
	"skillsApi/internal/pkg/security"

	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
)

const (
	userIDLocal   = "auth_user_id"
	userRoleLocal = "auth_user_role"
)

type AuthStateRepository interface {
	AuthRole(ctx context.Context, userID uuid.UUID) (string, error)
}

func RequireAuth(tokens security.TokenIssuer, repository AuthStateRepository) fiber.Handler {
	return func(c fiber.Ctx) error {
		scheme, tokenString, ok := strings.Cut(strings.TrimSpace(c.Get(fiber.HeaderAuthorization)), " ")
		if !ok || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(tokenString) == "" {
			return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "a valid bearer token is required")
		}
		claims, err := tokens.ParseAccessToken(strings.TrimSpace(tokenString))
		if err != nil {
			return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "access token is invalid or expired")
		}
		userID, err := uuid.Parse(claims.Subject)
		if err != nil {
			return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "access token subject is invalid")
		}
		role, err := repository.AuthRole(c, userID)
		if err != nil {
			var appErr *domain.Error
			if errors.As(err, &appErr) && appErr.Code != "NOT_FOUND" && appErr.Status >= 500 {
				return err
			}
			return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "account is inactive or unverified")
		}
		c.Locals(userIDLocal, userID)
		c.Locals(userRoleLocal, role)
		return c.Next()
	}
}

func RequireAdmin() fiber.Handler {
	return func(c fiber.Ctx) error {
		role, ok := c.Locals(userRoleLocal).(string)
		if !ok || role != "admin" {
			return domain.NewError(fiber.StatusForbidden, "FORBIDDEN", "administrator access is required")
		}
		return c.Next()
	}
}

func AuthenticatedUserID(c fiber.Ctx) (uuid.UUID, bool) {
	userID, ok := c.Locals(userIDLocal).(uuid.UUID)
	return userID, ok
}
