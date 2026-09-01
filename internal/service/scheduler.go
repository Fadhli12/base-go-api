package service

import (
	"context"
	"strings"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/google/uuid"
	"github.com/robfig/cron/v3"
)

// ScheduledTaskService defines operations for managing scheduled tasks
type ScheduledTaskService interface {
	Create(ctx context.Context, task *domain.ScheduledTask) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.ScheduledTask, error)
	FindAllPaginated(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]domain.ScheduledTask, int64, error)
	Update(ctx context.Context, task *domain.ScheduledTask) error
	SoftDelete(ctx context.Context, id uuid.UUID, deletedBy uuid.UUID) error
	Trigger(ctx context.Context, id uuid.UUID, triggeredBy uuid.UUID, eventBus *domain.EventBus) error
}

type scheduledTaskService struct {
	repo         repository.ScheduledTaskRepository
	auditService *AuditService
	cronParser   cron.Parser
}

// NewScheduledTaskService creates a new background job scheduling service
func NewScheduledTaskService(repo repository.ScheduledTaskRepository, auditService *AuditService) ScheduledTaskService {
	return &scheduledTaskService{
		repo:         repo,
		auditService: auditService,
		cronParser:   cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor),
	}
}

func parseCronExpression(parser cron.Parser, expr, tz string) (cron.Schedule, error) {
	if !strings.HasPrefix(expr, "CRON_TZ=") && tz != "" {
		expr = "CRON_TZ=" + tz + " " + expr
	}
	return parser.Parse(expr)
}

// Create inserts a new scheduled task, computing its next run time and storing audit logs
func (s *scheduledTaskService) Create(ctx context.Context, task *domain.ScheduledTask) error {
	schedule, err := parseCronExpression(s.cronParser, task.CronExpression, task.Timezone)
	if err != nil {
		return err
	}

	next := schedule.Next(time.Now())
	task.NextRunAt = &next

	if err := s.repo.Create(ctx, task); err != nil {
		return err
	}

	s.auditService.LogAction(
		ctx,
		task.CreatedBy,
		domain.AuditActionCreate,
		"scheduled_task",
		task.ID.String(),
		nil,
		task,
		"", // IP and UserAgent best handled via context wrapper, omitting for base impl
		"",
	)
	return nil
}

// GetByID returns the task by ID
func (s *scheduledTaskService) GetByID(ctx context.Context, id uuid.UUID) (*domain.ScheduledTask, error) {
	return s.repo.FindByID(ctx, id)
}

// FindAllPaginated returns a paginated list of tasks matching the org context
func (s *scheduledTaskService) FindAllPaginated(ctx context.Context, orgID *uuid.UUID, page, pageSize int) ([]domain.ScheduledTask, int64, error) {
	return s.repo.FindAllPaginated(ctx, orgID, page, pageSize)
}

// Update mutates an existing scheduled task, evaluating its NextRunAt based on potentially updated expression
func (s *scheduledTaskService) Update(ctx context.Context, task *domain.ScheduledTask) error {
	existing, err := s.repo.FindByID(ctx, task.ID)
	if err != nil {
		return err
	}

	schedule, err := parseCronExpression(s.cronParser, task.CronExpression, task.Timezone)
	if err != nil {
		return err
	}

	next := schedule.Next(time.Now())
	task.NextRunAt = &next

	if err := s.repo.Update(ctx, task); err != nil {
		return err
	}

	s.auditService.LogAction(
		ctx,
		task.UpdatedBy,
		domain.AuditActionUpdate,
		"scheduled_task",
		task.ID.String(),
		existing,
		task,
		"",
		"",
	)
	return nil
}

// SoftDelete soft deletes a scheduled task and logs the action
func (s *scheduledTaskService) SoftDelete(ctx context.Context, id uuid.UUID, deletedBy uuid.UUID) error {
	existing, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.repo.SoftDelete(ctx, id); err != nil {
		return err
	}

	s.auditService.LogAction(
		ctx,
		deletedBy,
		domain.AuditActionDelete,
		"scheduled_task",
		id.String(),
		existing,
		nil,
		"",
		"",
	)
	return nil
}

// Trigger manually executes the scheduled task logic regardless of NextRunAt.
func (s *scheduledTaskService) Trigger(ctx context.Context, id uuid.UUID, triggeredBy uuid.UUID, eventBus *domain.EventBus) error {
	task, err := s.repo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if eventBus != nil {
		_ = eventBus.Publish(domain.WebhookEvent{
			Type:    domain.EventScheduledTaskTriggered,
			OrgID:   task.OrganizationID,
			Payload: map[string]interface{}{
				"task":         task.ToResponse(),
				"triggered_by": triggeredBy.String(),
			},
		})
	}
	return nil
}
