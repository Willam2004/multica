-- Qwen Code includes cache_read_tokens in input_tokens. Multica stores token
-- tiers as disjoint buckets, so historical Qwen rows written before this fix
-- double-count cached input in dashboard totals and fallback cost estimates.
--
-- This customization originally ran locally as
-- 328_normalize_qwen_cached_input. The guard prevents an upgraded database
-- from applying the irreversible correction twice, while fresh v0.4.36+
-- installations still receive it under the collision-free version 446.
DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM schema_migrations
        WHERE version = '328_normalize_qwen_cached_input'
    ) THEN
        UPDATE task_usage
        SET input_tokens = GREATEST(input_tokens - cache_read_tokens, 0),
            updated_at = now()
        WHERE provider = 'qwen'
          AND cache_read_tokens > 0
          AND created_at < statement_timestamp();

        -- Refresh every hourly bucket touched by the correction immediately.
        PERFORM rollup_task_usage_hourly_window(
            now() - interval '1 second',
            now() + interval '1 second'
        );
    END IF;
END
$$;
