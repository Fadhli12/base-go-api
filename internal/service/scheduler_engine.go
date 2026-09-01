package service

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/example/go-api-base/internal/repository"
	"github.com/robfig/cron/v3"
)

// SchedulerEngine is a background goroutine that finds due tasks, executes them,
// and updates their NextRunAt fields based on their cron expressions.
type SchedulerEngine struct {
	repo       repository.ScheduledTaskRepository
	eventBus   *domain.EventBus
	log        *slog.Logger
	ctx        context.Context
	cancel     context.CancelFunc
	wg         sync.WaitGroup
	cronParser cron.Parser
	interval   time.Duration
}

// NewSchedulerEngine creates a new SchedulerEngine instance.
func NewSchedulerEngine(
	repo repository.ScheduledTaskRepository,
	eventBus *domain.EventBus,
	log *slog.Logger,
	interval time.Duration,
) *SchedulerEngine {
	if interval <= 0 {
		interval = 60 * time.Second
	}
	return &SchedulerEngine{
		repo:       repo,
		eventBus:   eventBus,
		log:        log,
		interval:   interval,
		cronParser: cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow | cron.Descriptor),
	}
}

// Start begins the engine goroutine, which runs on a ticker interval.
func (e *SchedulerEngine) Start(ctx context.Context) {
	e.ctx, e.cancel = context.WithCancel(ctx)

	e.wg.Add(1)
	go func() {
		defer e.wg.Done()
		ticker := time.NewTicker(e.interval)
		defer ticker.Stop()

		e.log.Info("scheduler engine started",
			slog.Duration("interval", e.interval),
		)

		for {
			select {
			case <-e.ctx.Done():
				e.log.Info("scheduler engine stopped")
				return
			case <-ticker.C:
				e.run()
			}
		}
	}()
}

// Stop cancels the engine context and waits for the goroutine to finish.
func (e *SchedulerEngine) Stop() {
	if e.cancel != nil {
		e.cancel()
	}
	e.wg.Wait()
	e.log.Info("scheduler engine shutdown complete")
}

// run executes a single pass of finding due tasks and dispatching them.
func (e *SchedulerEngine) run() {
	now := time.Now()
	tasks, err := e.repo.FindDueTasks(e.ctx, now)
	if err != nil {
		e.log.Error("scheduler engine failed to find due tasks", slog.String("error", err.Error()))
		return
	}

	for _, t := range tasks {
		// Avoid reusing the loop variable pointer
		task := t

		// Calculate the next run time
		schedule, err := e.cronParser.Parse(task.CronExpression)
		var nextRunAt *time.Time
		if err == nil {
			next := schedule.Next(now)
			nextRunAt = &next
		} else {
			e.log.Warn("scheduler engine failed to parse cron expression for task",
				slog.String("task_id", task.ID.String()),
				slog.String("error", err.Error()),
			)
			// NextRunAt left unchanged or could be nullified. For robustness, if it fails to parse, 
			// it shouldn't just spam. We simply don't update it to a valid next, maybe zero value logic?
			// The original implementation assumes validity at Create/Update.
		}

		task.LastRunAt = &now
		task.NextRunAt = nextRunAt
		task.LastStatus = "scheduled"

		err = e.repo.Update(e.ctx, &task)
		if err != nil {
			e.log.Error("scheduler engine failed to update task NextRunAt",
				slog.String("task_id", task.ID.String()),
				slog.String("error", err.Error()),
			)
			continue
		}

		// Dispatch Event
		if e.eventBus != nil {
			payload := task.ToResponse()
			_ = e.eventBus.Publish(domain.WebhookEvent{
				Type:    domain.EventScheduledTaskExecuted,
				OrgID:   task.OrganizationID,
				Payload: payload,
			})
		}
		
		e.log.Info("scheduler engine dispatched task",
			slog.String("task_id", task.ID.String()),
			slog.String("task_type", task.TaskType),
		)
	}
}
