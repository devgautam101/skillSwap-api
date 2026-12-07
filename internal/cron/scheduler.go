package cron

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"skillsApi/internal/config"
	"skillsApi/internal/pkg/mailer"
	"skillsApi/internal/repository"

	cronlib "github.com/robfig/cron/v3"
)

type Scheduler struct {
	cron   *cronlib.Cron
	repo   repository.MaintenanceRepository
	mailer mailer.Mailer
}

func NewScheduler(repo repository.MaintenanceRepository, emailer mailer.Mailer, cfg config.Config) (*Scheduler, error) {
	location, err := time.LoadLocation(cfg.CronTimezone)
	if err != nil {
		return nil, fmt.Errorf("load cron timezone %q: %w", cfg.CronTimezone, err)
	}
	scheduler := &Scheduler{
		cron: cronlib.New(cronlib.WithLocation(location)),
		repo: repo, mailer: emailer,
	}
	if _, err := scheduler.cron.AddFunc(cfg.CronNightlySchedule, scheduler.run); err != nil {
		return nil, fmt.Errorf("register nightly schedule %q: %w", cfg.CronNightlySchedule, err)
	}
	return scheduler, nil
}

func (s *Scheduler) Start() {
	s.cron.Start()
	slog.Info("nightly maintenance scheduler started")
}

func (s *Scheduler) Stop(ctx context.Context) error {
	stopped := s.cron.Stop()
	select {
	case <-stopped.Done():
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (s *Scheduler) run() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	if err := RunNightlyMaintenance(ctx, s.repo, s.mailer); err != nil {
		slog.ErrorContext(ctx, "nightly maintenance failed", slog.Any("error", err))
	}
}

func RunNightlyMaintenance(ctx context.Context, repo repository.MaintenanceRepository, emailer mailer.Mailer) error {
	counts, err := repo.RunNightlyMaintenance(ctx)
	if err != nil {
		return fmt.Errorf("run database maintenance: %w", err)
	}
	slog.InfoContext(ctx, "nightly maintenance complete",
		slog.Int("deleted_users", int(counts.DeletedUsers)),
		slog.Int("expired_requests", int(counts.ExpiredRequests)),
		slog.Int("purged_unverified", int(counts.PurgedUnverified)),
		slog.Int("purged_otps", int(counts.PurgedOTPs)),
		slog.Int("purged_tokens", int(counts.PurgedTokens)),
	)

	var sendErrors []error
	deletionWarnings, err := repo.ListDeletionWarnings(ctx)
	if err != nil {
		return fmt.Errorf("list account deletion warnings: %w", err)
	}
	for _, warning := range deletionWarnings {
		if err := emailer.SendDeletionWarning(ctx, warning.Email, warning.Username, warning.DeleteAt); err != nil {
			sendErrors = append(sendErrors, fmt.Errorf("send deletion warning to %s: %w", warning.Email, err))
		}
	}

	expiringRequests, err := repo.ListExpiringRequests24h(ctx)
	if err != nil {
		return fmt.Errorf("list expiring requests: %w", err)
	}
	for _, request := range expiringRequests {
		if err := emailer.SendRequestExpiringReminder(ctx, request.Email, request.Username, request.Skill, request.ExpiresAt); err != nil {
			sendErrors = append(sendErrors, fmt.Errorf("send request reminder to %s: %w", request.Email, err))
		}
	}
	return errors.Join(sendErrors...)
}
