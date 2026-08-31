DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conrelid = 'external_pull_request'::regclass
          AND contype = 'p'
    ) THEN
        ALTER TABLE external_pull_request
            ADD CONSTRAINT external_pull_request_pkey
            PRIMARY KEY USING INDEX external_pull_request_pkey;
    END IF;
END
$$;
