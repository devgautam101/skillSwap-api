package mailer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"skillsApi/internal/config"

	"github.com/resend/resend-go/v2"
)

type resendMailer struct {
	client *resend.Client
	from   string
	mock   bool
}

func New(cfg config.Config) (Mailer, error) {
	apiKey := strings.TrimSpace(cfg.ResendAPIKey)
	if apiKey == "" {
		if cfg.AppEnv == "development" || cfg.AppEnv == "dev" {
			slog.Warn("RESEND_API_KEY is empty; outbound email is mocked in development")
			return &resendMailer{from: cfg.ResendFromEmail, mock: true}, nil
		}
		return nil, errors.New("RESEND_API_KEY is required outside development")
	}
	if strings.TrimSpace(cfg.ResendFromEmail) == "" {
		return nil, errors.New("RESEND_FROM_EMAIL is required")
	}
	return &resendMailer{client: resend.NewClient(apiKey), from: cfg.ResendFromEmail}, nil
}

func (m *resendMailer) SendVerificationOTP(ctx context.Context, toEmail, username, otp string) error {
	htmlBody, textBody, err := renderOTPEmail(username, otp, "Verify your SkillSwap email")
	if err != nil {
		return err
	}
	return m.send(ctx, toEmail, "Verify your SkillSwap email", htmlBody, textBody, otp, "email verification")
}

func (m *resendMailer) SendPasswordResetOTP(ctx context.Context, toEmail, username, otp string) error {
	htmlBody, textBody, err := renderOTPEmail(username, otp, "Reset your SkillSwap password")
	if err != nil {
		return err
	}
	return m.send(ctx, toEmail, "Reset your SkillSwap password", htmlBody, textBody, otp, "password reset")
}

func (m *resendMailer) SendDeletionWarning(ctx context.Context, toEmail, username string, deleteAt time.Time) error {
	htmlBody, textBody, err := renderNoticeEmail(username,
		"Your account is scheduled for deletion",
		fmt.Sprintf("Your account is scheduled for deletion after %s. Sign in before then to cancel deletion.", deleteAt.UTC().Format(time.RFC1123)),
	)
	if err != nil {
		return err
	}
	return m.send(ctx, toEmail, "Your SkillSwap account is scheduled for deletion", htmlBody, textBody, "", "deletion warning")
}

func (m *resendMailer) SendRequestExpiringReminder(ctx context.Context, toEmail, username, skillName string, expiresAt time.Time) error {
	htmlBody, textBody, err := renderNoticeEmail(username,
		"Your SkillSwap request is expiring",
		fmt.Sprintf("Your request for %s expires at %s. Review it in SkillSwap before then.", skillName, expiresAt.UTC().Format(time.RFC1123)),
	)
	if err != nil {
		return err
	}
	return m.send(ctx, toEmail, "Your SkillSwap request is expiring", htmlBody, textBody, "", "request reminder")
}

func (m *resendMailer) send(ctx context.Context, to, subject, htmlBody, textBody, otp, purpose string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.mock {
		attrs := []any{slog.String("recipient", to), slog.String("purpose", purpose)}
		if otp != "" {
			attrs = append(attrs, slog.String("otp", otp))
		}
		slog.Warn("mock email delivery", attrs...)
		return nil
	}

	params := &resend.SendEmailRequest{
		From:    m.from,
		To:      []string{to},
		Subject: subject,
		Html:    htmlBody,
		Text:    textBody,
	}
	req, err := m.client.NewRequest(ctx, http.MethodPost, "/emails", params)
	if err != nil {
		return fmt.Errorf("create Resend request: %w", err)
	}
	resp, err := m.client.Perform(req, &resend.SendEmailResponse{})
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		return fmt.Errorf("send email via Resend: %w", err)
	}
	return nil
}
