package cron

import (
	"context"
	"errors"
	"testing"
	"time"

	"skillsApi/internal/repository"
)

func TestRunNightlyMaintenanceSendsBothReminderTypes(t *testing.T) {
	repo := &maintenanceRepositoryStub{
		deletionWarnings: []repository.DeletionWarning{{Email: "user@example.com", Username: "user"}},
		expiringRequests: []repository.ExpiringRequestReminder{{Email: "user@example.com", Username: "user", Skill: "Guitar"}},
	}
	emailer := &maintenanceMailerStub{}

	if err := RunNightlyMaintenance(context.Background(), repo, emailer); err != nil {
		t.Fatalf("RunNightlyMaintenance() error = %v", err)
	}
	if emailer.deletionWarnings != 1 || emailer.requestReminders != 1 {
		t.Fatalf("sent deletion warnings=%d, request reminders=%d; want one of each",
			emailer.deletionWarnings, emailer.requestReminders)
	}
}

func TestRunNightlyMaintenanceReturnsEmailDeliveryErrors(t *testing.T) {
	emailer := &maintenanceMailerStub{sendErr: errors.New("delivery failed")}

	err := RunNightlyMaintenance(context.Background(), &maintenanceRepositoryStub{
		deletionWarnings: []repository.DeletionWarning{{Email: "user@example.com"}},
	}, emailer)
	if err == nil {
		t.Fatal("RunNightlyMaintenance() error = nil, want delivery error")
	}
}

type maintenanceRepositoryStub struct {
	deletionWarnings []repository.DeletionWarning
	expiringRequests []repository.ExpiringRequestReminder
}

func (*maintenanceRepositoryStub) RunNightlyMaintenance(context.Context) (repository.MaintenanceCounts, error) {
	return repository.MaintenanceCounts{ExpiredRequests: 1}, nil
}
func (s *maintenanceRepositoryStub) ListDeletionWarnings(context.Context) ([]repository.DeletionWarning, error) {
	return s.deletionWarnings, nil
}
func (s *maintenanceRepositoryStub) ListExpiringRequests24h(context.Context) ([]repository.ExpiringRequestReminder, error) {
	return s.expiringRequests, nil
}

type maintenanceMailerStub struct {
	deletionWarnings int
	requestReminders int
	sendErr          error
}

func (*maintenanceMailerStub) SendVerificationOTP(context.Context, string, string, string) error {
	return nil
}
func (*maintenanceMailerStub) SendPasswordResetOTP(context.Context, string, string, string) error {
	return nil
}
func (s *maintenanceMailerStub) SendDeletionWarning(context.Context, string, string, time.Time) error {
	s.deletionWarnings++
	return s.sendErr
}
func (s *maintenanceMailerStub) SendRequestExpiringReminder(context.Context, string, string, string, time.Time) error {
	s.requestReminders++
	return s.sendErr
}

var _ repository.MaintenanceRepository = (*maintenanceRepositoryStub)(nil)
