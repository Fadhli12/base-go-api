CREATE TABLE scheduled_tasks (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    organization_id UUID REFERENCES organizations(id) ON DELETE CASCADE,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    task_type VARCHAR(100) NOT NULL,
    cron_expression VARCHAR(100) NOT NULL,
    timezone VARCHAR(50) NOT NULL DEFAULT 'UTC',
    payload JSONB,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    last_run_at TIMESTAMP WITH TIME ZONE,
    next_run_at TIMESTAMP WITH TIME ZONE,
    last_status VARCHAR(50),
    last_error TEXT,
    created_by UUID NOT NULL REFERENCES users(id),
    updated_by UUID NOT NULL REFERENCES users(id),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    deleted_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX idx_scheduled_tasks_org_id ON scheduled_tasks(organization_id);
CREATE INDEX idx_scheduled_tasks_task_type ON scheduled_tasks(task_type);

-- Partial index for fast scheduler polling
CREATE INDEX idx_scheduled_tasks_next_run_at 
ON scheduled_tasks(next_run_at) 
WHERE is_active = true AND deleted_at IS NULL;

-- Optional unique constraint on (organization_id, name) if deleted_at is null
CREATE UNIQUE INDEX idx_scheduled_tasks_org_name_unique 
ON scheduled_tasks(organization_id, name) 
WHERE deleted_at IS NULL AND organization_id IS NOT NULL;

-- Same for global tasks (organization_id IS NULL)
CREATE UNIQUE INDEX idx_scheduled_tasks_global_name_unique
ON scheduled_tasks(name)
WHERE deleted_at IS NULL AND organization_id IS NULL;
