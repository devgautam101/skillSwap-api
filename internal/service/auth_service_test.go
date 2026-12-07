package service

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"testing"
	"time"

	"skillsApi/internal/config"
	"skillsApi/internal/database/sqlc"
	"skillsApi/internal/domain"
	"skillsApi/internal/dto"
	"skillsApi/internal/pkg/security"
	"skillsApi/internal/repository"

	"github.com/google/uuid"
)

type otpLifecycleRepositoryStub struct {
	otpID  uuid.UUID
	events []string
}

func (r *otpLifecycleRepositoryStub) IssueOTP(context.Context, uuid.UUID, sqlc.OtpPurpose, string, time.Time) (uuid.UUID, error) {
	r.events = append(r.events, "issue")
	return r.otpID, nil
}

func (r *otpLifecycleRepositoryStub) FinalizeOTP(context.Context, uuid.UUID, sqlc.OtpPurpose, uuid.UUID) error {
	r.events = append(r.events, "finalize")
	return nil
}

func (r *otpLifecycleRepositoryStub) DiscardOTP(context.Context, uuid.UUID, sqlc.OtpPurpose, uuid.UUID) error {
	r.events = append(r.events, "discard")
	return nil
}

func TestIssueAndDeliverOTPFinalizesAfterDelivery(t *testing.T) {
	repo := &otpLifecycleRepositoryStub{otpID: uuid.New()}
	delivered := false
	err := issueAndDeliverOTP(context.Background(), repo, uuid.New(), sqlc.OtpPurposeEmailVerification,
		"hash", time.Now().Add(time.Minute), func() error {
			repo.events = append(repo.events, "deliver")
			delivered = true
			return nil
		})
	if err != nil {
		t.Fatalf("issueAndDeliverOTP() error = %v", err)
	}
	if !delivered {
		t.Fatal("delivery callback was not called")
	}
	if want := []string{"issue", "deliver", "finalize"}; !reflect.DeepEqual(repo.events, want) {
		t.Fatalf("events = %v, want %v", repo.events, want)
	}
}

func TestIssueAndDeliverOTPDiscardsOnlyUndeliveredCode(t *testing.T) {
	repo := &otpLifecycleRepositoryStub{otpID: uuid.New()}
	err := issueAndDeliverOTP(context.Background(), repo, uuid.New(), sqlc.OtpPurposeEmailVerification,
		"hash", time.Now().Add(time.Minute), func() error {
			repo.events = append(repo.events, "deliver")
			return errors.New("provider unavailable")
		})
	var appErr *domain.Error
	if !errors.As(err, &appErr) || appErr.Code != "EMAIL_DELIVERY_FAILED" {
		t.Fatalf("issueAndDeliverOTP() error = %v, want EMAIL_DELIVERY_FAILED", err)
	}
	if want := []string{"issue", "deliver", "discard"}; !reflect.DeepEqual(repo.events, want) {
		t.Fatalf("events = %v, want %v", repo.events, want)
	}
}

type tokenLifecycleRepositoryStub struct {
	repository.AuthRepository
	userID                  uuid.UUID
	loginUser               repository.AuthUser
	storedRefreshExpiresAt  time.Time
	rotatedRefreshExpiresAt time.Time
}

func (r *tokenLifecycleRepositoryStub) GetLoginUser(context.Context, string) (repository.AuthUser, error) {
	return r.loginUser, nil
}

func (*tokenLifecycleRepositoryStub) MarkUserLoggedIn(context.Context, uuid.UUID) error {
	return nil
}

func (r *tokenLifecycleRepositoryStub) StoreRefreshToken(_ context.Context, _, _ uuid.UUID, _, _ string, _ netip.Addr, expiresAt time.Time) error {
	r.storedRefreshExpiresAt = expiresAt
	return nil
}

func (r *tokenLifecycleRepositoryStub) RotateRefreshToken(_ context.Context, _, _ string, _ string, _ netip.Addr, expiresAt time.Time) (uuid.UUID, error) {
	r.rotatedRefreshExpiresAt = expiresAt
	return r.userID, nil
}

func (*tokenLifecycleRepositoryStub) AuthRole(context.Context, uuid.UUID) (string, error) {
	return "user", nil
}

func TestLoginAndRefreshUseConfiguredTokenLifetimes(t *testing.T) {
	const accessTTL = 30 * time.Minute
	const refreshTTL = 30 * 24 * time.Hour
	userID := uuid.New()
	passwordHash, err := security.HashPassword("Strong-test-password-1")
	if err != nil {
		t.Fatal(err)
	}
	repo := &tokenLifecycleRepositoryStub{
		userID: userID,
		loginUser: repository.AuthUser{
			ID: userID, Email: "test@example.com", Role: "user", PasswordHash: passwordHash,
		},
	}
	issuer, err := security.NewJWTIssuer("01234567890123456789012345678901", "skillswap-test", accessTTL)
	if err != nil {
		t.Fatal(err)
	}
	svc := &authService{
		repo: repo, tokens: issuer,
		cfg: config.Config{JWTAccessTTL: accessTTL, RefreshTokenTTL: refreshTTL},
	}

	loginStartedAt := time.Now().UTC()
	loginResponse, err := svc.Login(context.Background(), dto.LoginRequest{
		Email: "test@example.com", Password: "Strong-test-password-1",
	}, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	assertTokenExpiry(t, repo.storedRefreshExpiresAt, loginStartedAt, refreshTTL)
	assertTokenResponseExpiries(t, issuer, loginResponse, loginStartedAt, accessTTL, refreshTTL)

	refreshStartedAt := time.Now().UTC()
	refreshResponse, err := svc.Refresh(context.Background(), loginResponse.RefreshToken, "test-agent", "127.0.0.1")
	if err != nil {
		t.Fatalf("Refresh() error = %v", err)
	}
	if refreshResponse.RefreshToken == loginResponse.RefreshToken {
		t.Fatal("Refresh() returned the same refresh token instead of rotating it")
	}
	assertTokenExpiry(t, repo.rotatedRefreshExpiresAt, refreshStartedAt, refreshTTL)
	assertTokenResponseExpiries(t, issuer, refreshResponse, refreshStartedAt, accessTTL, refreshTTL)
}

func assertTokenResponseExpiries(t *testing.T, issuer security.TokenIssuer, response dto.TokenResponse, start time.Time, accessTTL, refreshTTL time.Duration) {
	t.Helper()
	claims, err := issuer.ParseAccessToken(response.AccessToken)
	if err != nil {
		t.Fatalf("ParseAccessToken() error = %v", err)
	}
	assertTokenExpiry(t, claims.ExpiresAt.Time, start, accessTTL)

	refreshExpiresAt, err := time.Parse(time.RFC3339, response.RefreshExpiresAt)
	if err != nil {
		t.Fatalf("parse refresh_expires_at: %v", err)
	}
	assertTokenExpiry(t, refreshExpiresAt, start, refreshTTL)
}

func assertTokenExpiry(t *testing.T, got, start time.Time, ttl time.Duration) {
	t.Helper()
	delta := got.Sub(start.Add(ttl))
	if delta < -time.Second || delta > time.Second {
		t.Fatalf("token expires at %s, expected approximately %s", got, start.Add(ttl))
	}
}
