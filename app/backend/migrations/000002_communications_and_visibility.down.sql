DROP TABLE IF EXISTS communication_attachments, communication_run_errors;
DROP INDEX IF EXISTS communications_party_idx, communications_feed_idx;
ALTER TABLE communications
  DROP COLUMN IF EXISTS party_id,
  DROP COLUMN IF EXISTS run_id,
  DROP COLUMN IF EXISTS direction,
  DROP COLUMN IF EXISTS status,
  DROP COLUMN IF EXISTS sender,
  DROP COLUMN IF EXISTS recipients,
  DROP COLUMN IF EXISTS subject,
  DROP COLUMN IF EXISTS remote_href,
  DROP COLUMN IF EXISTS thread_id,
  DROP COLUMN IF EXISTS raw_checksum,
  DROP COLUMN IF EXISTS first_seen_at,
  DROP COLUMN IF EXISTS last_seen_at,
  DROP COLUMN IF EXISTS last_synced_at;
DROP TABLE IF EXISTS communication_runs;
