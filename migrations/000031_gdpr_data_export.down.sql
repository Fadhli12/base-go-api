-- 000031: GDPR Data Export rollback - Remove partial unique index and processing_started_at

-- Drop indexes created in up migration
DROP INDEX IF EXISTS idx_export_jobs_one_active_per_user;
DROP INDEX IF EXISTS idx_export_jobs_expired_not_deleted;
DROP INDEX IF EXISTS idx_export_jobs_created_by_status;
DROP INDEX IF EXISTS idx_export_jobs_processing_started_at;

-- Drop processing_started_at column
ALTER TABLE export_jobs DROP COLUMN IF EXISTS processing_started_at;