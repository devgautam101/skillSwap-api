package repository

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"time"

	"skillsApi/internal/database"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

type Availability struct {
	EmailTaken    bool
	UsernameTaken bool
}

type AuthUser struct {
	ID              uuid.UUID
	Email           string
	Username        string
	Role            string
	Status          string
	PasswordHash    string
	IsEmailVerified bool
}

type AuthRepository interface {
	CheckAvailability(ctx context.Context, email, username string) (Availability, error)
	Register(ctx context.Context, user AuthUser, fullName, otpHash string, otpExpiresAt time.Time) (uuid.UUID, error)
	FindByEmail(ctx context.Context, email string) (AuthUser, error)
	CanResendOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose) (bool, error)
	IssueOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose, otpHash string, expiresAt time.Time) (uuid.UUID, error)
	FinalizeOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose, otpID uuid.UUID) error
	DiscardOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose, otpID uuid.UUID) error
	VerifyEmailOTP(ctx context.Context, email, otpHash string) (bool, error)
	GetLoginUser(ctx context.Context, email string) (AuthUser, error)
	MarkUserLoggedIn(ctx context.Context, userID uuid.UUID) error
	StoreRefreshToken(ctx context.Context, userID, familyID uuid.UUID, hash string, userAgent string, ip netip.Addr, expiresAt time.Time) error
	RotateRefreshToken(ctx context.Context, oldHash, newHash, userAgent string, ip netip.Addr, expiresAt time.Time) (uuid.UUID, error)
	RevokeTokenFamilyOnReuse(ctx context.Context, tokenHash string) error
	RevokeRefreshToken(ctx context.Context, userID uuid.UUID, tokenHash string) error
	RevokeAllTokens(ctx context.Context, userID uuid.UUID) error
	AuthRole(ctx context.Context, userID uuid.UUID) (string, error)
	ResetPasswordWithOTP(ctx context.Context, email, otpHash, passwordHash string) (bool, error)
	GetPasswordUser(ctx context.Context, userID uuid.UUID) (AuthUser, error)
	ChangePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error
	RequestAccountDeletion(ctx context.Context, userID uuid.UUID) error
}

type authRepository struct {
	store *database.Store
}

func NewAuthRepository(store *database.Store) AuthRepository {
	return &authRepository{store: store}
}

func (r *authRepository) CheckAvailability(ctx context.Context, email, username string) (Availability, error) {
	row, err := r.store.Queries.CheckAvailability(ctx, sqlc.CheckAvailabilityParams{Email: email, Username: username})
	if err != nil {
		return Availability{}, mapRepositoryError(err)
	}
	return Availability{EmailTaken: row.EmailTaken, UsernameTaken: row.UsernameTaken}, nil
}

func (r *authRepository) Register(ctx context.Context, user AuthUser, fullName, otpHash string, otpExpiresAt time.Time) (uuid.UUID, error) {
	id, err := r.store.Queries.RegisterUserWithOTP(ctx, sqlc.RegisterUserWithOTPParams{
		Email: user.Email, Username: user.Username, PasswordHash: user.PasswordHash,
		FullName: fullName, OtpHash: otpHash, OtpExpiresAt: otpExpiresAt,
	})
	if err != nil {
		return uuid.Nil, mapRepositoryError(err)
	}
	return id, nil
}

func (r *authRepository) FindByEmail(ctx context.Context, email string) (AuthUser, error) {
	row, err := r.store.Queries.GetUserByEmail(ctx, email)
	if err != nil {
		return AuthUser{}, mapRepositoryError(err)
	}
	return AuthUser{
		ID: row.ID, Email: row.Email, Username: row.Username, IsEmailVerified: row.IsEmailVerified,
	}, nil
}

func (r *authRepository) CanResendOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose) (bool, error) {
	ok, err := r.store.Queries.CanResendOTP(ctx, sqlc.CanResendOTPParams{UserID: userID, Purpose: purpose})
	if err != nil {
		return false, mapRepositoryError(err)
	}
	return ok, nil
}

func (r *authRepository) IssueOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose, otpHash string, expiresAt time.Time) (uuid.UUID, error) {
	var otpID uuid.UUID
	err := r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		canResend, err := q.CanResendOTP(ctx, sqlc.CanResendOTPParams{UserID: userID, Purpose: purpose})
		if err != nil {
			return mapRepositoryError(err)
		}
		if !canResend {
			return domain.NewError(429, "OTP_RATE_LIMITED", "wait before requesting another code")
		}
		otpID, err = q.CreateEmailOTP(ctx, sqlc.CreateEmailOTPParams{
			UserID: userID, Purpose: purpose, OtpHash: otpHash, ExpiresAt: expiresAt,
		})
		if err != nil {
			return mapRepositoryError(err)
		}
		return nil
	})
	if err != nil {
		return uuid.Nil, err
	}
	return otpID, nil
}

func (r *authRepository) FinalizeOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose, otpID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.FinalizeEmailOTP(ctx, sqlc.FinalizeEmailOTPParams{
		UserID: userID, Purpose: purpose, ID: otpID,
	}))
}

func (r *authRepository) DiscardOTP(ctx context.Context, userID uuid.UUID, purpose sqlc.OtpPurpose, otpID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.DiscardEmailOTP(ctx, sqlc.DiscardEmailOTPParams{
		ID: otpID, UserID: userID, Purpose: purpose,
	}))
}

func (r *authRepository) VerifyEmailOTP(ctx context.Context, email, otpHash string) (bool, error) {
	ok, err := r.store.Queries.VerifyEmailOTP(ctx, sqlc.VerifyEmailOTPParams{Email: email, OtpHash: otpHash})
	if err != nil {
		return false, mapRepositoryError(err)
	}
	return ok, nil
}

func (r *authRepository) GetLoginUser(ctx context.Context, email string) (AuthUser, error) {
	row, err := r.store.Queries.GetUserForLogin(ctx, email)
	if err != nil {
		return AuthUser{}, mapRepositoryError(err)
	}
	return AuthUser{ID: row.ID, Username: row.Username, Role: string(row.Role), Status: string(row.Status), PasswordHash: row.PasswordHash}, nil
}

func (r *authRepository) MarkUserLoggedIn(ctx context.Context, userID uuid.UUID) error {
	_, err := r.store.Queries.MarkUserLoggedIn(ctx, userID)
	return mapRepositoryError(err)
}

func (r *authRepository) StoreRefreshToken(ctx context.Context, userID, familyID uuid.UUID, hash, userAgent string, ip netip.Addr, expiresAt time.Time) error {
	userAgentValue := pgtype.Text{String: userAgent, Valid: userAgent != ""}
	var ipValue *netip.Addr
	if ip.IsValid() {
		ipValue = &ip
	}
	_, err := r.store.Queries.StoreRefreshToken(ctx, sqlc.StoreRefreshTokenParams{
		UserID: userID, FamilyID: familyID, TokenHash: hash,
		UserAgent: userAgentValue, Ip: ipValue, ExpiresAt: expiresAt,
	})
	return mapRepositoryError(err)
}

func (r *authRepository) RotateRefreshToken(ctx context.Context, oldHash, newHash, userAgent string, ip netip.Addr, expiresAt time.Time) (uuid.UUID, error) {
	userAgentValue := pgtype.Text{String: userAgent, Valid: userAgent != ""}
	var ipValue *netip.Addr
	if ip.IsValid() {
		ipValue = &ip
	}
	row, err := r.store.Queries.RotateRefreshToken(ctx, sqlc.RotateRefreshTokenParams{
		OldTokenHash: oldHash, NewTokenHash: newHash, UserAgent: userAgentValue, Ip: ipValue, ExpiresAt: expiresAt,
	})
	if err != nil {
		return uuid.Nil, mapRepositoryError(err)
	}
	return row.UserID, nil
}

func (r *authRepository) RevokeTokenFamilyOnReuse(ctx context.Context, tokenHash string) error {
	return mapRepositoryError(r.store.Queries.RevokeTokenFamilyOnReuse(ctx, tokenHash))
}

func (r *authRepository) RevokeRefreshToken(ctx context.Context, userID uuid.UUID, tokenHash string) error {
	return mapRepositoryError(r.store.Queries.RevokeRefreshToken(ctx, sqlc.RevokeRefreshTokenParams{
		TokenHash: tokenHash, UserID: userID,
	}))
}

func (r *authRepository) RevokeAllTokens(ctx context.Context, userID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.RevokeAllUserTokens(ctx, userID))
}

func (r *authRepository) AuthRole(ctx context.Context, userID uuid.UUID) (string, error) {
	row, err := r.store.Queries.GetAuthUserStatus(ctx, userID)
	if err != nil {
		return "", mapRepositoryError(err)
	}
	return string(row.Role), nil
}

func (r *authRepository) ResetPasswordWithOTP(ctx context.Context, email, otpHash, passwordHash string) (bool, error) {
	ok, err := r.store.Queries.ResetPasswordWithOTP(ctx, sqlc.ResetPasswordWithOTPParams{
		Email: email, OtpHash: otpHash, NewPasswordHash: passwordHash,
	})
	if err != nil {
		return false, mapRepositoryError(err)
	}
	return ok, nil
}

func (r *authRepository) GetPasswordUser(ctx context.Context, userID uuid.UUID) (AuthUser, error) {
	row, err := r.store.Queries.GetUserForPasswordChange(ctx, userID)
	if err != nil {
		return AuthUser{}, mapRepositoryError(err)
	}
	return AuthUser{ID: row.ID, Email: row.Email, Username: row.Username, PasswordHash: row.PasswordHash}, nil
}

func (r *authRepository) ChangePassword(ctx context.Context, userID uuid.UUID, passwordHash string) error {
	return r.store.ExecTx(ctx, func(q *sqlc.Queries) error {
		if err := q.UpdatePassword(ctx, sqlc.UpdatePasswordParams{ID: userID, PasswordHash: passwordHash}); err != nil {
			return mapRepositoryError(err)
		}
		if err := q.RevokeAllUserTokens(ctx, userID); err != nil {
			return mapRepositoryError(err)
		}
		return nil
	})
}

func (r *authRepository) RequestAccountDeletion(ctx context.Context, userID uuid.UUID) error {
	return mapRepositoryError(r.store.Queries.RequestAccountDeletion(ctx, userID))
}

func mapRepositoryError(err error) error {
	if err == nil {
		return nil
	}
	var appErr *domain.Error
	if errors.As(err, &appErr) {
		return appErr
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.MapError(err)
	}
	mapped := domain.MapError(err)
	if mapped.Status == 500 {
		return fmt.Errorf("%w", mapped)
	}
	return mapped
}
