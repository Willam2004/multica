ALTER TABLE external_pull_request
    ADD COLUMN IF NOT EXISTS state TEXT NOT NULL DEFAULT 'unknown' CHECK (state IN ('open', 'closed', 'merged', 'draft', 'unknown')),
    ADD COLUMN IF NOT EXISTS source_branch TEXT,
    ADD COLUMN IF NOT EXISTS target_branch TEXT,
    ADD COLUMN IF NOT EXISTS author_login TEXT,
    ADD COLUMN IF NOT EXISTS pr_created_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS pr_updated_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS ready_to_merge BOOLEAN,
    ADD COLUMN IF NOT EXISTS comment_count INTEGER NOT NULL DEFAULT 0 CHECK (comment_count >= 0),
    ADD COLUMN IF NOT EXISTS unresolved_comment_count INTEGER NOT NULL DEFAULT 0 CHECK (unresolved_comment_count >= 0),
    ADD COLUMN IF NOT EXISTS sync_requested_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_sync_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS sync_error TEXT;
