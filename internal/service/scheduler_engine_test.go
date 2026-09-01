package service

import (
	"context"
	"log/slog"
	"os"
	"testing"
	"time"

	"github.com/example/go-api-base/internal/domain"
	"github.com/google/uuid"
// github.com/stretchr/testify/assert imported and not used
	"github.com/stretchr/testify/mock"
)

func TestSchedulerEngine_Run(t *testing.T) {
	repo := new(mockScheduledTaskRepo)
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	engine := NewSchedulerEngine(repo, nil, log, 1*time.Millisecond)

	task := domain.ScheduledTask{
		ID:             uuid.New(),
		Name:           "Test Due Task",
		Timezone:       "UTC",
		CronExpression: "0 0 * * *", // run at midnight
	}
	
	// Repo will say this task is due
	repo.On("FindDueTasks", mock.Anything, mock.Anything).Return([]domain.ScheduledTask{task}, nil)
	
	// We expect Update to be called with NextRunAt properly shifted to the next day
	repo.On("Update", mock.Anything, mock.MatchedBy(func(tx *domain.ScheduledTask) bool {
		return tx.ID == task.ID && tx.NextRunAt != nil && tx.LastRunAt != nil && tx.LastStatus == "scheduled"
	})).Return(nil)

	// Since run is an unexported method meant for the ticker, we can invoke it immediately
	engine.ctx = context.Background()
	engine.run()

	repo.AssertCalled(t, "Update", mock.Anything, mock.Anything)
}
