-- 000031: GDPR Data Export - Add processing_started_at and partial unique index
-- Extends the existing export_jobs table for GDPR-specific functionality.
-- Adds processing_started_at for stuck export recovery.
-- Adds partial unique index to enforce one-active-export-per-user constraint.

-- Add processing_started_at column for stuck export detection
ALTER TABLE export_jobs ADD COLUMN IF NOT EXISTS processing_started_at TIMESTAMP WITH TIME ZONE;

-- Create index on processing_started_at for reaper queries
CREATE INDEX IF NOT EXISTS idx_export_jobs_processing_started_at
    ON export_jobs(processing_started_at)
    WHERE processing_started_at IS NOT NULL;

-- Partial unique index: only one active export (queued or processing) per user at a time
-- This enforces the GDPR "one active export per user" constraint
CREATE UNIQUE INDEX IF NOT EXISTS idx_export_jobs_one_active_per_user
    ON export_jobs(created_by)
    WHERE status IN ('queued', 'processing') AND deleted_at IS NULL;

-- Create index for finding exports by status and expiry (used by reaper)
CREATE INDEX IF NOT EXISTS idx_export_jobs_expired_not_deleted
    ON export_jobs(file_expires_at)
    WHERE deleted_at IS NULL AND file_expires_at IS NOT NULL;

-- Create index for finding user exports (used by list endpoint)
CREATE INDEX IF NOT EXISTS idx_export_jobs_created_by_status
    ON export_jobs(created_by, status)
    WHERE deleted_at IS NULL;