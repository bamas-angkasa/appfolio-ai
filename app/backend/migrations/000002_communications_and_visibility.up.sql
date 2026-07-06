CREATE TABLE communication_runs (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations,
  status sync_status NOT NULL DEFAULT 'pending',
  parties_total integer NOT NULL DEFAULT 0,
  parties_succeeded integer NOT NULL DEFAULT 0,
  parties_failed integer NOT NULL DEFAULT 0,
  pages_fetched integer NOT NULL DEFAULT 0,
  records_received integer NOT NULL DEFAULT 0,
  records_upserted integer NOT NULL DEFAULT 0,
  records_failed integer NOT NULL DEFAULT 0,
  cookie_status text NOT NULL DEFAULT 'unknown' CHECK(cookie_status IN ('unknown','valid','expired')),
  error_summary text,
  created_at timestamptz NOT NULL DEFAULT now(),
  started_at timestamptz,
  finished_at timestamptz
);

CREATE UNIQUE INDEX one_active_communication_run
  ON communication_runs(organization_id)
  WHERE status IN ('pending','running');

CREATE TABLE communication_run_errors (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations,
  run_id uuid NOT NULL REFERENCES communication_runs ON DELETE CASCADE,
  party_id uuid REFERENCES people,
  channel text CHECK(channel IN ('email','sms')),
  code text NOT NULL,
  safe_message text NOT NULL,
  created_at timestamptz NOT NULL DEFAULT now()
);

ALTER TABLE communications
  ADD COLUMN party_id uuid REFERENCES people,
  ADD COLUMN run_id uuid REFERENCES communication_runs,
  ADD COLUMN direction text,
  ADD COLUMN status text,
  ADD COLUMN sender text,
  ADD COLUMN recipients jsonb NOT NULL DEFAULT '[]',
  ADD COLUMN subject text,
  ADD COLUMN remote_href text,
  ADD COLUMN thread_id text,
  ADD COLUMN raw_checksum text,
  ADD COLUMN first_seen_at timestamptz NOT NULL DEFAULT now(),
  ADD COLUMN last_seen_at timestamptz NOT NULL DEFAULT now(),
  ADD COLUMN last_synced_at timestamptz NOT NULL DEFAULT now();

CREATE INDEX communications_feed_idx
  ON communications(organization_id,occurred_at DESC,id DESC);
CREATE INDEX communications_party_idx
  ON communications(organization_id,party_id,occurred_at DESC);

CREATE TABLE communication_attachments (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id uuid NOT NULL REFERENCES organizations,
  communication_id uuid NOT NULL REFERENCES communications ON DELETE CASCADE,
  external_id text,
  filename text NOT NULL,
  content_type text,
  byte_size bigint,
  remote_url text,
  storage_path text,
  checksum text,
  download_status text NOT NULL DEFAULT 'pending' CHECK(download_status IN ('pending','downloaded','failed','skipped')),
  safe_error text,
  created_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE(communication_id,remote_url)
);

DO $$ DECLARE table_name text; BEGIN
  FOREACH table_name IN ARRAY ARRAY['communication_runs','communication_run_errors','communication_attachments'] LOOP
    EXECUTE format('ALTER TABLE %I ENABLE ROW LEVEL SECURITY',table_name);
    EXECUTE format('ALTER TABLE %I FORCE ROW LEVEL SECURITY',table_name);
    EXECUTE format('CREATE POLICY organization_isolation ON %I USING (organization_id = nullif(current_setting(''app.organization_id'',true),'''')::uuid) WITH CHECK (organization_id = nullif(current_setting(''app.organization_id'',true),'''')::uuid)',table_name);
  END LOOP;
END $$;
