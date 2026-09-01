# Data Model: Scheduled Tasks

**Feature**: `030-scheduled-tasks`

## ER Diagram

```mermaid
erDiagram
    scheduled_tasks {
        uuid id PK
        uuid organization_id FK "nullable"
        string name
        string description
        string task_type
        string cron_expression
        string timezone
        jsonb payload
        boolean is_active
        timestamp last_run_at
        timestamp next_run_at
        string last_status
        string last_error
        uuid created_by FK
        uuid updated_by FK
        timestamp created_at
        timestamp updated_at
        timestamp deleted_at "Soft delete"
    }

    organizations ||--o{ scheduled_tasks : "scopes"
    users ||--o{ scheduled_tasks : "creates"
    users ||--o{ scheduled_tasks : "updates"
```

## Entity Definition

### ScheduledTask

```go
package domain

import (
    "encoding/json"
    "time"

    "github.com/google/uuid"
    "gorm.io/gorm"
)

// ScheduledTask defines a recurring automated job schedule.
type ScheduledTask struct {
    ID             uuid.UUID       `gorm:"type:uuid;primaryKey;default:gen_random_uuid()"`
    OrganizationID *uuid.UUID      `gorm:"type:uuid;index;null"`
    Name           string          `gorm:"type:varchar(255);not null"`
    Description    string          `gorm:"type:text"`
    TaskType       string          `gorm:"type:varchar(100);not null;index"`
    CronExpression string          `gorm:"type:varchar(100);not null"`
    Timezone       string          `gorm:"type:varchar(50);not null;default:'UTC'"`
    Payload        json.RawMessage `gorm:"type:jsonb"`
    IsActive       bool            `gorm:"not null;default:true;index"`
    LastRunAt      *time.Time
    NextRunAt      *time.Time      `gorm:"index"`
    LastStatus     string          `gorm:"type:varchar(50)"`
    LastError      string          `gorm:"type:text"`

    CreatedBy      uuid.UUID       `gorm:"type:uuid;not null"`
    UpdatedBy      uuid.UUID       `gorm:"type:uuid;not null"`
    CreatedAt      time.Time
    UpdatedAt      time.Time
    DeletedAt      gorm.DeletedAt  `gorm:"index" json:"-"`
}

// TableName returns the table name explicitly.
func (ScheduledTask) TableName() string {
    return "scheduled_tasks"
}
```

### Constraints & Indexes

1. **Primary Key**: `id` UUID.
2. **Indexes**:
   - `idx_scheduled_tasks_next_run_at` on `(next_run_at)` WHERE `is_active = true` AND `deleted_at IS NULL` for fast scheduler polling.
   - `idx_scheduled_tasks_org_id` on `(organization_id)`.
   - `idx_scheduled_tasks_task_type` on `(task_type)`.
3. **Foreign Keys**:
   - `organization_id` -> `organizations.id` (ON DELETE CASCADE)
   - `created_by` -> `users.id`
   - `updated_by` -> `users.id`
4. **Soft Delete**: `deleted_at` fully supported natively as per `AGENTS.md` and Constitution.
5. **Unique Constraint**: Optionally, unique `(organization_id, name)` where `deleted_at IS NULL`.
