ALTER TABLE account_performance_monitors
 ADD COLUMN IF NOT EXISTS resume_at TIMESTAMPTZ,
 ADD COLUMN IF NOT EXISTS statistics_since TIMESTAMPTZ;

ALTER TABLE account_performance_events
 DROP CONSTRAINT IF EXISTS account_performance_events_action_check;
ALTER TABLE account_performance_events
 ADD CONSTRAINT account_performance_events_action_check
 CHECK (action IN ('configure','pause','release','resume'));

CREATE INDEX IF NOT EXISTS account_performance_resume_idx
 ON account_performance_monitors(resume_at) WHERE paused AND resume_at IS NOT NULL;
