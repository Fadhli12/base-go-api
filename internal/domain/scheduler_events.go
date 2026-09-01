package domain

// Event types for the Scheduler system.
const (
	// EventScheduledTaskCreated is emitted when a new scheduled task is created.
	// Payload will typically be the ScheduledTaskResponse.
	EventScheduledTaskCreated = "scheduler.task.created"

	// EventScheduledTaskUpdated is emitted when a scheduled task is updated (e.g., cron changed).
	// Payload will typically be the ScheduledTaskResponse.
	EventScheduledTaskUpdated = "scheduler.task.updated"

	// EventScheduledTaskDeleted is emitted when a scheduled task is soft-deleted.
	// Payload will typically be map[string]interface{}{"id": taskID}.
	EventScheduledTaskDeleted = "scheduler.task.deleted"

	// EventScheduledTaskTriggered is emitted when a scheduled task is manually triggered.
	// Payload will typically include task ID and user who triggered it.
	EventScheduledTaskTriggered = "scheduler.task.triggered"

	// EventScheduledTaskExecuted is emitted when the SchedulerEngine dispatches a task.
	// Payload will typically be the ScheduledTask itself or its execution context.
	EventScheduledTaskExecuted = "scheduler.task.executed"
)
