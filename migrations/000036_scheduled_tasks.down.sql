DROP INDEX IF EXISTS idx_scheduled_tasks_global_name_unique;
DROP INDEX IF EXISTS idx_scheduled_tasks_org_name_unique;
DROP INDEX IF EXISTS idx_scheduled_tasks_next_run_at;
DROP INDEX IF EXISTS idx_scheduled_tasks_task_type;
DROP INDEX IF EXISTS idx_scheduled_tasks_org_id;

DROP TABLE IF EXISTS scheduled_tasks;
