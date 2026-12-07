package handler

import (
	"log/slog"
	"time"

	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/middleware"
	"skillsApi/internal/pkg/response"
	"skillsApi/internal/pkg/security"
	apivalidator "skillsApi/internal/pkg/validator"
	"skillsApi/internal/service"

	"github.com/gofiber/fiber/v3"
)

type AuthHandler struct {
	service   service.AuthService
	validator *apivalidator.Validator
}

func NewAuthHandler(authService service.AuthService, requestValidator *apivalidator.Validator) *AuthHandler {
	return &AuthHandler{service: authService, validator: requestValidator}
}

func (h *AuthHandler) Register(app fiber.Router, tokens security.TokenIssuer, authRepository middleware.AuthStateRepository) {
	auth := app.Group("/api/v1/auth")
	public := auth.Group("", middleware.RateLimit(10, time.Minute))
	public.Get("/check-availability", h.checkAvailability)
	public.Post("/register", h.register)
	public.Post("/resend-otp", h.resendOTP)
	public.Post("/verify-email", h.verifyEmail)
	public.Post("/login", h.login)
	public.Post("/refresh", h.refresh)
	public.Post("/forgot-password", h.forgotPassword)
	public.Post("/reset-password", h.resetPassword)

	protected := auth.Group("", middleware.RequireAuth(tokens, authRepository))
	protected.Post("/logout", h.logout)
	protected.Post("/logout-all", h.logoutAll)
	protected.Post("/change-password", h.changePassword)
	protected.Delete("/account", h.deleteAccount)
}

func (h *AuthHandler) checkAvailability(c fiber.Ctx) error {
	var request dto.CheckAvailabilityQuery
	if err := c.Bind().Query(&request); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_QUERY", "query parameters are invalid")
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if request.Email == "" && request.Username == "" {
		return &apivalidator.ValidationError{Fields: map[string]string{
			"email": "provide an email address or username",
		}}
	}
	availability, err := h.service.CheckAvailability(c, request.Email, request.Username)
	if err != nil {
		return err
	}
	return response.OK(c, "availability checked", fiber.Map{
		"email_available":    request.Email == "" || !availability.EmailTaken,
		"username_available": request.Username == "" || !availability.UsernameTaken,
	})
}

func (h *AuthHandler) register(c fiber.Ctx) error {
	var request dto.RegisterRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	userID, err := h.service.Register(c, request)
	if err != nil {
		return err
	}
	return response.Created(c, "registration started; verify your email", fiber.Map{
		"user_id": userID, "email_verification_required": true,
	})
}

func (h *AuthHandler) resendOTP(c fiber.Ctx) error {
	var request dto.ResendOTPRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if request.Purpose == "" {
		request.Purpose = "email_verification"
	}
	if err := h.service.ResendOTP(c, request.Email, request.Purpose); err != nil {
		return err
	}
	return response.OK(c, "if the account is eligible, a code has been sent", nil)
}

func (h *AuthHandler) verifyEmail(c fiber.Ctx) error {
	var request dto.VerifyEmailRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if err := h.service.VerifyEmail(c, request.Email, request.OTP); err != nil {
		return err
	}
	return response.OK(c, "email verified", nil)
}

func (h *AuthHandler) login(c fiber.Ctx) error {
	var request dto.LoginRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	tokens, err := h.service.Login(c, request, c.Get(fiber.HeaderUserAgent), c.IP())
	if err != nil {
		return err
	}
	return response.OK(c, "signed in", tokens)
}

func (h *AuthHandler) refresh(c fiber.Ctx) error {
	var request dto.RefreshRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	tokens, err := h.service.Refresh(c, request.RefreshToken, c.Get(fiber.HeaderUserAgent), c.IP())
	if err != nil {
		return err
	}
	return response.OK(c, "tokens refreshed", tokens)
}

func (h *AuthHandler) logout(c fiber.Ctx) error {
	var request dto.LogoutRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.Logout(c, userID, request.RefreshToken); err != nil {
		return err
	}
	return response.OK(c, "signed out", nil)
}

func (h *AuthHandler) logoutAll(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.LogoutAll(c, userID); err != nil {
		return err
	}
	return response.OK(c, "all sessions signed out", nil)
}

func (h *AuthHandler) forgotPassword(c fiber.Ctx) error {
	var request dto.ForgotPasswordRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if err := h.service.ForgotPassword(c, request.Email); err != nil {
		slog.ErrorContext(c, "password reset request failed", slog.Any("error", err))
	}
	return response.OK(c, "if the account exists, a reset code has been sent", nil)
}

func (h *AuthHandler) resetPassword(c fiber.Ctx) error {
	var request dto.ResetPasswordRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	if err := h.service.ResetPassword(c, request); err != nil {
		return err
	}
	return response.OK(c, "password reset; sign in with your new password", nil)
}

func (h *AuthHandler) changePassword(c fiber.Ctx) error {
	var request dto.ChangePasswordRequest
	if err := bindBody(c, &request); err != nil {
		return err
	}
	if err := h.validator.Validate(request); err != nil {
		return err
	}
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.ChangePassword(c, userID, request); err != nil {
		return err
	}
	return response.OK(c, "password changed; all refresh sessions were revoked", nil)
}

func (h *AuthHandler) deleteAccount(c fiber.Ctx) error {
	userID, ok := middleware.AuthenticatedUserID(c)
	if !ok {
		return domain.NewError(fiber.StatusUnauthorized, "UNAUTHORIZED", "authentication is required")
	}
	if err := h.service.RequestAccountDeletion(c, userID); err != nil {
		return err
	}
	return response.OK(c, "account deletion requested", nil)
}

func bindBody(c fiber.Ctx, destination any) error {
	if err := c.Bind().Body(destination); err != nil {
		return domain.NewError(fiber.StatusBadRequest, "INVALID_BODY", "request body is invalid")
	}
	return nil
}
