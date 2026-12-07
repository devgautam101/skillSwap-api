package mailer

import (
	"context"
	"time"
)

type Mailer interface {
	SendVerificationOTP(ctx context.Context, toEmail, username, otp string) error
	SendPasswordResetOTP(ctx context.Context, toEmail, username, otp string) error
	SendDeletionWarning(ctx context.Context, toEmail, username string, deleteAt time.Time) error
	SendRequestExpiringReminder(ctx context.Context, toEmail, username, skillName string, expiresAt time.Time) error
}
