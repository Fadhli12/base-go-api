# Feature Specification: Scheduled Tasks (Cron) System

**Feature Branch**: `030-scheduled-tasks`  
**Created**: 2026-09-01  
**Status**: Draft  
**Input**: User description: "We need a Scheduled Tasks (Cron) system. Our current job queue is fire-and-forget, but we need recurring "cron" jobs (e.g., "run this every night at 2am" for analytics aggregation, cleanup, reports). It is natural complement to existing job system."

## User Scenarios & Testing *(mandatory)*

### User Story 1 - Create and Manage Scheduled Tasks (Priority: P1)

Platform operators and administrators need to configure recurring jobs using standard cron schedule expressions. They can register a schedule, set the target task type with optional payload parameters, specify a timezone or default to UTC, and enable or disable the schedule. They can also update task parameters or remove obsolete schedules.

**Why this priority**: Without the ability to define and store recurring task schedules, no automated periodic execution can happen. This is the foundational capability that enables everything else.

**Independent Test**: Can be tested by sending a POST request to `/api/v1/scheduled-tasks` with a valid cron expression and task type, verifying the task is stored with its computed next run time, and modifying or deleting the task through PUT and DELETE endpoints.

**Acceptance Scenarios**:

1. **Given** an authenticated user with `scheduler:manage` permission, **When** they submit `POST /api/v1/scheduled-tasks` with name "Daily Analytics", cron expression `0 2 * * *`, task type `analytics.aggregate`, and payload parameters, **Then** the system creates the task, calculates `next_run_at`, sets status to active, and returns 201 Created with the full task representation.
2. **Given** an authenticated user with `scheduler:manage` permission, **When** they submit `POST /api/v1/scheduled-tasks` with an invalid cron expression like `invalid-cron`, **Then** the system returns 400 Bad Request with descriptive validation details and does not persist the task.
3. **Given** an existing scheduled task, **When** an authorized user submits `PUT /api/v1/scheduled-tasks/:id` with an updated cron expression `0 3 * * *` or updated payload, **Then** the system recalculates `next_run_at`, updates the task record, and returns 200 OK.
4. **Given** an existing scheduled task, **When** an authorized user submits `DELETE /api/v1/scheduled-tasks/:id`, **Then** the system soft-deletes the record, stops future automated runs, and returns 200 OK or 204 No Content.
5. **Given** an unauthenticated request or a user lacking `scheduler:manage` permission, **When** they attempt to create, edit, or delete a scheduled task, **Then** the system rejects the request with 401 Unauthorized or 403 Forbidden.

---

### User Story 2 - Automated Recurring Execution and Next Run Tracking (Priority: P2)

The system scheduler evaluates active tasks on a recurring schedule. When a task reaches its computed `next_run_at` timestamp, the system dispatches the corresponding job into the execution queue. It immediately calculates and updates the subsequent `next_run_at` time and updates `last_run_at` and `last_status`.

**Why this priority**: Defining schedules delivers value only when the system runs them on time automatically. This turns static definitions into a working recurring automation engine.

**Independent Test**: Can be tested by configuring a task due in the immediate minute, advancing or awaiting the scheduler tick, and verifying that the task job enters the queue while `last_run_at` and `next_run_at` are updated accurately.

**Acceptance Scenarios**:

1. **Given** an active scheduled task whose `next_run_at` is less than or equal to the current time, **When** the scheduler tick runs, **Then** the system dispatches the background task for execution, records `last_run_at` as the execution timestamp, and updates `next_run_at` to the subsequent scheduled time.
2. **Given** a scheduled task marked as inactive or disabled, **When** the scheduler evaluates pending jobs, **Then** the system skips the inactive task and dispatches nothing.
3. **Given** a scheduled task that completes or fails in the background queue, **When** execution finishes, **Then** the system records `last_status` (such as success or failure) and updates execution summary metadata.
4. **Given** multiple application instances running concurrently, **When** a scheduled task becomes due, **Then** the system coordinates execution so the task runs only once for that interval without duplicate executions.

---

### User Story 3 - Manual On-Demand Task Triggering (Priority: P3)

Operators often need to trigger a scheduled task immediately without waiting for its next cron window. This is common when testing new configurations, re-running failed nightly reports, or backfilling data during maintenance windows.

**Why this priority**: Manual execution lets operators verify tasks, recover from anomalies, and run ad-hoc maintenance jobs without altering the cron schedule cadence.

**Independent Test**: Can be tested by sending a POST request to `/api/v1/scheduled-tasks/:id/trigger` with `scheduler:trigger` permission, verifying that a job is queued right away and returns 202 Accepted.

**Acceptance Scenarios**:

1. **Given** an existing scheduled task, **When** an authorized user sends `POST /api/v1/scheduled-tasks/:id/trigger`, **Then** the system immediately queues the task for execution, updates `last_run_at`, and returns 202 Accepted with the triggered job details.
2. **Given** a non-existent task ID, **When** an authorized user attempts to trigger it, **Then** the system returns 404 Not Found.
3. **Given** an authenticated user who has `scheduler:view` but lacks `scheduler:trigger`, **When** they call the trigger endpoint, **Then** the system returns 403 Forbidden.
4. **Given** an inactive scheduled task, **When** an authorized user triggers it manually, **Then** the system accepts and runs the manual execution without altering the task's disabled recurring status.

---

### User Story 4 - Task List, Inspection, and Operational Visibility (Priority: P4)

Operators need to view all configured scheduled tasks, inspect task definitions, check last run statuses, view error messages from recent runs, and filter tasks by status or category.

**Why this priority**: Operators require visibility to monitor system health, detect failing recurring jobs, and audit scheduled tasks across the organization.

**Independent Test**: Can be tested by calling `GET /api/v1/scheduled-tasks` with pagination and status filters, and `GET /api/v1/scheduled-tasks/:id` to retrieve detailed task metadata.

**Acceptance Scenarios**:

1. **Given** multiple scheduled tasks in the database, **When** a user with `scheduler:view` permission calls `GET /api/v1/scheduled-tasks`, **Then** the system returns a paginated list of tasks with their cron expressions, active states, `last_run_at`, `next_run_at`, and `last_status`.
2. **Given** query filters such as `is_active=true` or `task_type=cleanup`, **When** the list endpoint is queried, **Then** the system returns only matching tasks.
3. **Given** a valid task ID, **When** a user calls `GET /api/v1/scheduled-tasks/:id`, **Then** the system returns the full task detail including configuration parameters, history summary, and timezone information.
4. **Given** an invalid or deleted task ID, **When** a user calls `GET /api/v1/scheduled-tasks/:id`, **Then** the system returns 404 Not Found.

---

### Edge Cases

- What happens when a cron expression specifies February 30 or an impossible calendar date? The validation parser catches impossible calendar schedules and returns 400 Bad Request upon creation or update.
- What happens when daylight saving time shifts forward or backward? Schedules evaluate in UTC by default. When a specific timezone is supplied, the parser computes the next absolute instant in UTC, avoiding skipped or duplicate hour triggers.
- What happens if the scheduler process stops or restarts across a scheduled run window? Upon startup, the scheduler detects overdue tasks whose `next_run_at` is in the past, dispatches them or advances `next_run_at` based on catch-up policy, and logs the catch-up action.
- What happens when a task takes longer to execute than its recurrence interval? The scheduler checks whether a previous instance of the task is still running before launching a new one, preventing unbounded concurrent pileups for the same scheduled task.
- What happens if the task payload exceeds allowable size limits? The system validates payload size at the API boundary and returns 400 Bad Request if it exceeds the maximum supported payload limit.
- What happens when a task is deleted while an active execution is in flight? The in-flight execution completes normally, but no subsequent intervals will be scheduled or executed.

## Requirements *(mandatory)*

### Functional Requirements

- **FR-001**: System MUST allow users with `scheduler:manage` permission to create scheduled tasks with a unique name, standard cron expression (minute, hour, day of month, month, day of week), task type identifier, optional payload, and optional timezone.
- **FR-002**: System MUST validate all cron expressions upon creation and update, returning descriptive validation errors when expressions are invalid.
- **FR-003**: System MUST compute and store the initial `next_run_at` timestamp in UTC whenever a task is created or its schedule expression is updated.
- **FR-004**: System MUST allow users with `scheduler:view` permission to list scheduled tasks with pagination, sorting, and filtering by active status and task type.
- **FR-005**: System MUST allow users with `scheduler:view` permission to retrieve detailed information for a single scheduled task by its unique identifier.
- **FR-006**: System MUST allow users with `scheduler:manage` permission to update an existing task's name, description, cron expression, task type, payload, timezone, and active state.
- **FR-007**: System MUST allow users with `scheduler:manage` permission to soft-delete scheduled tasks, excluding soft-deleted tasks from list queries and recurring evaluation.
- **FR-008**: System MUST allow users with `scheduler:trigger` permission to trigger immediate manual execution of any existing scheduled task via `POST /api/v1/scheduled-tasks/:id/trigger`.
- **FR-009**: System MUST return 202 Accepted with execution reference details when a task is manually triggered.
- **FR-010**: System MUST run a background scheduler loop that evaluates active tasks and queues due jobs when current time meets or exceeds `next_run_at`.
- **FR-011**: System MUST update `last_run_at`, `last_status`, and calculate the next `next_run_at` value each time a task is dispatched or completed.
- **FR-012**: System MUST prevent duplicate concurrent executions of the same scheduled task across multi-instance deployments.
- **FR-013**: System MUST support pausing and resuming tasks by toggling the `is_active` flag.
- **FR-014**: System MUST record audit log entries for all schedule creation, update, deletion, and manual trigger operations.
- **FR-015**: System MUST enforce role-based access control using permissions `scheduler:view`, `scheduler:manage`, and `scheduler:trigger`.
- **FR-016**: System MUST support organization scoping so that tasks can be isolated to specific tenant organizations or configured globally.

### Key Entities *(include if feature involves data)*

- **Scheduled Task (`scheduled_task`)**:
  - `id`: Unique identifier (UUID).
  - `organization_id`: Optional identifier for multi-tenant scoping (UUID, nullable).
  - `name`: Human-readable name for the scheduled task (string, unique per scope).
  - `description`: Optional description of the task purpose (string).
  - `task_type`: Identifier of the task or handler to run, such as `analytics.aggregate`, `cleanup.expired_tokens`, or `reports.generate` (string).
  - `cron_expression`: Standard 5-field cron string defining the schedule cadence (string).
  - `timezone`: Timezone identifier for schedule evaluation, defaulting to `UTC` (string).
  - `payload`: Optional JSON payload passed to the task executor (JSON / structured data).
  - `is_active`: Flag indicating whether recurring automated execution is enabled (boolean, default true).
  - `last_run_at`: Timestamp of the most recent execution attempt (timestamp, nullable).
  - `next_run_at`: Timestamp of the next scheduled execution attempt in UTC (timestamp, indexed).
  - `last_status`: Status of the last execution, such as `pending`, `running`, `success`, or `failed` (string, nullable).
  - `last_error`: Error message or failure summary from the most recent run if it failed (string, nullable).
  - `created_by`: User ID of the creator (UUID).
  - `updated_by`: User ID of the last updater (UUID).
  - `created_at`: Creation timestamp.
  - `updated_at`: Last modification timestamp.
  - `deleted_at`: Soft-delete timestamp (nullable).

## Success Criteria *(mandatory)*

### Measurable Outcomes

- **SC-001**: Operators can create and validate a new scheduled task through the API in under 200 milliseconds.
- **SC-002**: Automated task dispatch occurs within 5 seconds of the scheduled `next_run_at` timestamp under normal operating conditions.
- **SC-003**: 100% of invalid cron expressions are rejected at the API boundary before persistence, preventing runtime scheduler crashes.
- **SC-004**: Manual trigger requests return 202 Accepted and enqueue the job within 100 milliseconds.
- **SC-005**: Zero duplicate job dispatches occur for a single scheduled interval when running across multiple API replicas.
- **SC-006**: All task lifecycle modifications (create, update, delete, trigger) produce structured audit log records with 100% fidelity.

## Assumptions

- Standard 5-field cron syntax (`minute hour day-of-month month day-of-week`) is used for recurrence schedules.
- System clocks across application nodes synchronize via Network Time Protocol (NTP).
- The existing background job queue executes the underlying tasks once the scheduler enqueues them.
- Timezone calculations rely on standard IANA Time Zone database names (e.g., `UTC`, `America/New_York`, `Asia/Tokyo`).
- Default schedule evaluation evaluates in `UTC` when no timezone is specified.
- Recurring evaluation frequency defaults to a 1-second or 1-minute ticker depending on configuration.
