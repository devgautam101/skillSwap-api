package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"time"

	"skillsApi/internal/config"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/pkg/mailer"
	"skillsApi/internal/pkg/security"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type AuthService interface {
	CheckAvailability(ctx context.Context, email, username string) (repository.Availability, error)
	Register(ctx context.Context, request dto.RegisterRequest) (uuid.UUID, error)
	ResendOTP(ctx context.Context, email, purpose string) error
	VerifyEmail(ctx context.Context, email, otp string) error
	Login(ctx context.Context, request dto.LoginRequest, userAgent, ip string) (dto.TokenResponse, error)
	Refresh(ctx context.Context, refreshToken, userAgent, ip string) (dto.TokenResponse, error)
	Logout(ctx context.Context, userID uuid.UUID, refreshToken string) error
	LogoutAll(ctx context.Context, userID uuid.UUID) error
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, request dto.ResetPasswordRequest) error
	ChangePassword(ctx context.Context, userID uuid.UUID, request dto.ChangePasswordRequest) error
	RequestAccountDeletion(ctx context.Context, userID uuid.UUID) error
}

type authService struct {
	repo   repository.AuthRepository
	mailer mailer.Mailer
	tokens security.TokenIssuer
	cfg    config.Config
}

type otpLifecycleRepository interface {
	IssueOTP(context.Context, uuid.UUID, sqlc.OtpPurpose, string, time.Time) (uuid.UUID, error)
	FinalizeOTP(context.Context, uuid.UUID, sqlc.OtpPurpose, uuid.UUID) error
	DiscardOTP(context.Context, uuid.UUID, sqlc.OtpPurpose, uuid.UUID) error
}

func issueAndDeliverOTP(
	ctx context.Context,
	repo otpLifecycleRepository,
	userID uuid.UUID,
	purpose sqlc.OtpPurpose,
	otpHash string,
	expiresAt time.Time,
	deliver func() error,
) error {
	otpID, err := repo.IssueOTP(ctx, userID, purpose, otpHash, expiresAt)
	if err != nil {
		return err
	}
	if err := deliver(); err != nil {
		if discardErr := repo.DiscardOTP(ctx, userID, purpose, otpID); discardErr != nil {
			slog.ErrorContext(ctx, "failed to discard undelivered OTP", slog.Any("error", discardErr))
		}
		slog.ErrorContext(ctx, "OTP email delivery failed", slog.Any("error", err))
		message := "verification email could not be sent"
		if purpose == sqlc.OtpPurposePasswordReset {
			message = "password reset email could not be sent"
		}
		return domain.NewError(502, "EMAIL_DELIVERY_FAILED", message)
	}
	if err := repo.FinalizeOTP(ctx, userID, purpose, otpID); err != nil {
		return fmt.Errorf("finalize delivered OTP: %w", err)
	}
	return nil
}

func NewAuthService(repo repository.AuthRepository, emailer mailer.Mailer, cfg config.Config) (AuthService, error) {
	tokens, err := security.NewJWTIssuer(cfg.JWTAccessSecret, cfg.JWTIssuer, cfg.JWTAccessTTL)
	if err != nil {
		return nil, err
	}
	return &authService{repo: repo, mailer: emailer, tokens: tokens, cfg: cfg}, nil
}

func (s *authService) CheckAvailability(ctx context.Context, email, username string) (repository.Availability, error) {
	return s.repo.CheckAvailability(ctx, strings.TrimSpace(email), strings.TrimSpace(username))
}

func (s *authService) Register(ctx context.Context, request dto.RegisterRequest) (uuid.UUID, error) {
	passwordHash, err := security.HashPassword(request.Password)
	if err != nil {
		return uuid.Nil, fmt.Errorf("hash password: %w", err)
	}
	otp, err := security.GenerateOTP()
	if err != nil {
		return uuid.Nil, err
	}
	user := repository.AuthUser{
		Email: strings.TrimSpace(request.Email), Username: strings.TrimSpace(request.Username),
		PasswordHash: passwordHash,
	}
	if available, err := s.repo.CheckAvailability(ctx, user.Email, user.Username); err != nil {
		return uuid.Nil, err
	} else if available.EmailTaken {
		return uuid.Nil, domain.NewError(409, "EMAIL_ALREADY_EXISTS", "email is already registered")
	} else if available.UsernameTaken {
		return uuid.Nil, domain.NewError(409, "USERNAME_ALREADY_EXISTS", "username is already taken")
	}

	userID, err := s.repo.Register(ctx, user, strings.TrimSpace(request.FullName),
		security.HashOTP(otp, s.cfg.OTPPepper), time.Now().UTC().Add(s.cfg.OTPTTL))
	if err != nil {
		return uuid.Nil, err
	}
	if err := s.mailer.SendVerificationOTP(ctx, user.Email, user.Username, otp); err != nil {
		slog.ErrorContext(ctx, "registration verification email delivery failed", slog.Any("error", err))
		return uuid.Nil, domain.NewError(502, "EMAIL_DELIVERY_FAILED", "verification email could not be sent")
	}
	return userID, nil
}

func (s *authService) ResendOTP(ctx context.Context, email, purpose string) error {
	user, err := s.repo.FindByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}
	otpPurpose, err := parseOTPPurpose(purpose)
	if err != nil {
		return err
	}
	if otpPurpose == sqlc.OtpPurposeEmailVerification && user.IsEmailVerified {
		return nil
	}
	if otpPurpose == sqlc.OtpPurposePasswordReset && !user.IsEmailVerified {
		return nil
	}
	otp, err := security.GenerateOTP()
	if err != nil {
		return err
	}
	deliver := func() error {
		if otpPurpose == sqlc.OtpPurposeEmailVerification {
			return s.mailer.SendVerificationOTP(ctx, user.Email, user.Username, otp)
		}
		return s.mailer.SendPasswordResetOTP(ctx, user.Email, user.Username, otp)
	}
	return issueAndDeliverOTP(
		ctx, s.repo, user.ID, otpPurpose,
		security.HashOTP(otp, s.cfg.OTPPepper), time.Now().UTC().Add(s.cfg.OTPTTL),
		deliver,
	)
}

func (s *authService) VerifyEmail(ctx context.Context, email, otp string) error {
	verified, err := s.repo.VerifyEmailOTP(ctx, strings.TrimSpace(email), security.HashOTP(otp, s.cfg.OTPPepper))
	if err != nil {
		return err
	}
	if !verified {
		return domain.NewError(400, "INVALID_OR_EXPIRED_OTP", "verification code is invalid or expired")
	}
	return nil
}

func (s *authService) Login(ctx context.Context, request dto.LoginRequest, userAgent, ip string) (dto.TokenResponse, error) {
	user, err := s.repo.GetLoginUser(ctx, strings.TrimSpace(request.Email))
	if err != nil {
		if isNotFound(err) {
			return dto.TokenResponse{}, invalidCredentials()
		}
		return dto.TokenResponse{}, err
	}
	ok, err := security.VerifyPassword(request.Password, user.PasswordHash)
	if err != nil {
		return dto.TokenResponse{}, fmt.Errorf("verify stored password hash: %w", err)
	}
	if !ok {
		return dto.TokenResponse{}, invalidCredentials()
	}

	if err := s.repo.MarkUserLoggedIn(ctx, user.ID); err != nil {
		return dto.TokenResponse{}, err
	}
	return s.issueSession(ctx, user.ID, user.Role, userAgent, ip)
}

func (s *authService) Refresh(ctx context.Context, refreshToken, userAgent, ip string) (dto.TokenResponse, error) {
	if strings.TrimSpace(refreshToken) == "" {
		return dto.TokenResponse{}, invalidRefreshToken()
	}
	replacement, err := security.GenerateRefreshToken()
	if err != nil {
		return dto.TokenResponse{}, err
	}
	now := time.Now().UTC()
	refreshExpiresAt := now.Add(s.cfg.RefreshTokenTTL)
	parsedIP, _ := netip.ParseAddr(ip)
	userID, err := s.repo.RotateRefreshToken(ctx, security.HashRefreshToken(refreshToken),
		security.HashRefreshToken(replacement), userAgent, parsedIP, refreshExpiresAt)
	if err != nil {
		if isNotFound(err) || errors.Is(err, pgx.ErrNoRows) {
			if revokeErr := s.repo.RevokeTokenFamilyOnReuse(ctx, security.HashRefreshToken(refreshToken)); revokeErr != nil {
				slog.ErrorContext(ctx, "revoke reused refresh-token family", slog.Any("error", revokeErr))
			}
			return dto.TokenResponse{}, invalidRefreshToken()
		}
		return dto.TokenResponse{}, err
	}
	role, err := s.repo.AuthRole(ctx, userID)
	if err != nil {
		_ = s.repo.RevokeAllTokens(ctx, userID)
		return dto.TokenResponse{}, invalidRefreshToken()
	}
	access, expiresAt, err := s.tokens.IssueAccessToken(userID.String(), role)
	if err != nil {
		return dto.TokenResponse{}, err
	}
	return dto.TokenResponse{
		AccessToken: access, RefreshToken: replacement, TokenType: "Bearer",
		ExpiresAt: expiresAt.Format(time.RFC3339), RefreshExpiresAt: refreshExpiresAt.Format(time.RFC3339),
	}, nil
}

func (s *authService) Logout(ctx context.Context, userID uuid.UUID, refreshToken string) error {
	return s.repo.RevokeRefreshToken(ctx, userID, security.HashRefreshToken(refreshToken))
}

func (s *authService) LogoutAll(ctx context.Context, userID uuid.UUID) error {
	return s.repo.RevokeAllTokens(ctx, userID)
}

func (s *authService) ForgotPassword(ctx context.Context, email string) error {
	user, err := s.repo.FindByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		if isNotFound(err) {
			return nil
		}
		return err
	}
	if !user.IsEmailVerified {
		return nil
	}
	otp, err := security.GenerateOTP()
	if err != nil {
		return err
	}
	err = issueAndDeliverOTP(ctx, s.repo, user.ID, sqlc.OtpPurposePasswordReset,
		security.HashOTP(otp, s.cfg.OTPPepper), time.Now().UTC().Add(s.cfg.OTPTTL),
		func() error { return s.mailer.SendPasswordResetOTP(ctx, user.Email, user.Username, otp) })
	if err != nil {
		var appErr *domain.Error
		if errors.As(err, &appErr) && appErr.Code == "OTP_RATE_LIMITED" {
			return nil
		}
		if errors.As(err, &appErr) && appErr.Code == "EMAIL_DELIVERY_FAILED" {
			return nil
		}
		return err
	}
	return nil
}

func (s *authService) ResetPassword(ctx context.Context, request dto.ResetPasswordRequest) error {
	passwordHash, err := security.HashPassword(request.NewPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	reset, err := s.repo.ResetPasswordWithOTP(ctx, strings.TrimSpace(request.Email),
		security.HashOTP(request.OTP, s.cfg.OTPPepper), passwordHash)
	if err != nil {
		return err
	}
	if !reset {
		return domain.NewError(400, "INVALID_OR_EXPIRED_OTP", "reset code is invalid or expired")
	}
	return nil
}

func (s *authService) ChangePassword(ctx context.Context, userID uuid.UUID, request dto.ChangePasswordRequest) error {
	user, err := s.repo.GetPasswordUser(ctx, userID)
	if err != nil {
		return err
	}
	ok, err := security.VerifyPassword(request.CurrentPassword, user.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify stored password hash: %w", err)
	}
	if !ok {
		return domain.NewError(400, "CURRENT_PASSWORD_INVALID", "current password is incorrect")
	}
	passwordHash, err := security.HashPassword(request.NewPassword)
	if err != nil {
		return fmt.Errorf("hash new password: %w", err)
	}
	return s.repo.ChangePassword(ctx, userID, passwordHash)
}

func (s *authService) RequestAccountDeletion(ctx context.Context, userID uuid.UUID) error {
	return s.repo.RequestAccountDeletion(ctx, userID)
}

func (s *authService) issueSession(ctx context.Context, userID uuid.UUID, role, userAgent, ip string) (dto.TokenResponse, error) {
	refreshToken, err := security.GenerateRefreshToken()
	if err != nil {
		return dto.TokenResponse{}, err
	}
	parsedIP, _ := netip.ParseAddr(ip)
	familyID := uuid.New()
	refreshExpiresAt := time.Now().UTC().Add(s.cfg.RefreshTokenTTL)
	if err := s.repo.StoreRefreshToken(ctx, userID, familyID, security.HashRefreshToken(refreshToken), userAgent, parsedIP, refreshExpiresAt); err != nil {
		return dto.TokenResponse{}, err
	}
	accessToken, accessExpiresAt, err := s.tokens.IssueAccessToken(userID.String(), role)
	if err != nil {
		_ = s.repo.RevokeRefreshToken(ctx, userID, security.HashRefreshToken(refreshToken))
		return dto.TokenResponse{}, err
	}
	return dto.TokenResponse{
		AccessToken: accessToken, RefreshToken: refreshToken, TokenType: "Bearer",
		ExpiresAt: accessExpiresAt.Format(time.RFC3339), RefreshExpiresAt: refreshExpiresAt.Format(time.RFC3339),
	}, nil
}

func parseOTPPurpose(purpose string) (sqlc.OtpPurpose, error) {
	switch purpose {
	case string(sqlc.OtpPurposeEmailVerification):
		return sqlc.OtpPurposeEmailVerification, nil
	case string(sqlc.OtpPurposePasswordReset):
		return sqlc.OtpPurposePasswordReset, nil
	default:
		return "", domain.NewError(400, "INVALID_OTP_PURPOSE", "OTP purpose is invalid")
	}
}

func isNotFound(err error) bool {
	var appErr *domain.Error
	return errors.As(err, &appErr) && appErr.Code == "NOT_FOUND"
}

func invalidCredentials() *domain.Error {
	return domain.NewError(401, "INVALID_CREDENTIALS", "email or password is incorrect")
}

func invalidRefreshToken() *domain.Error {
	return domain.NewError(401, "INVALID_REFRESH_TOKEN", "refresh token is invalid or expired")
}
