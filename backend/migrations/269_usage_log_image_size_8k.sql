-- 8K is a supported billing tier. Keep historical rows and the existing
-- video exceptions intact. Replacing the check does not scan the table.
SET LOCAL lock_timeout = '3s';

ALTER TABLE usage_logs
    DROP CONSTRAINT usage_logs_image_billing_size_check,
    ADD CONSTRAINT usage_logs_image_billing_size_check
    CHECK (
        image_count <= 0
        OR billing_mode = 'video'
        OR COALESCE(video_count, 0) > 0
        OR (
            image_size IS NOT NULL
            AND image_size IN ('1K', '2K', '4K', '8K', 'mixed')
        )
    ) NOT VALID;
