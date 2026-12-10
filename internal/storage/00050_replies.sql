-- +goose Up
-- Automatic replies in each language. The single-language welcome becomes the
-- welcome for every language, so visitors see what they saw before. The old
-- column stays until the next release so a rolling upgrade keeps working.
ALTER TABLE queue_policies ADD COLUMN replies JSON NULL;
UPDATE queue_policies
    SET replies = JSON_OBJECT('welcome', JSON_OBJECT('zh-CN', welcome, 'en-US', welcome, 'ms-MY', welcome))
    WHERE welcome IS NOT NULL AND TRIM(welcome) <> '';

-- Earlier releases kept conversations and visitor addresses forever. A
-- database that already holds conversations keeps doing so after the upgrade:
-- deletion cannot be undone, so it starts only when an operator chooses a
-- period in the console. New installations use the new defaults.
INSERT INTO runtime_settings (name, value, updated_at, updated_by)
SELECT setting.name, CAST('0' AS JSON), UTC_TIMESTAMP(6), 0
FROM (SELECT 'archive.retention_months' AS name UNION ALL SELECT 'archive.client_ip_days') AS setting
WHERE EXISTS (SELECT 1 FROM conversations)
    AND NOT EXISTS (SELECT 1 FROM runtime_settings AS existing WHERE existing.name = setting.name);
INSERT INTO runtime_setting_changes (id, name, old_value, new_value, reason, changed_at, changed_by, changed_by_login)
SELECT IF(current_row.name = 'archive.retention_months', 1, 2), current_row.name, NULL, current_row.value,
    'Upgrade: earlier releases kept data forever, so deletion stays off until you choose a period here.',
    current_row.updated_at, 0, 'upgrade'
FROM runtime_settings AS current_row
WHERE current_row.name IN ('archive.retention_months', 'archive.client_ip_days') AND current_row.updated_by = 0
    AND NOT EXISTS (SELECT 1 FROM runtime_setting_changes AS seen WHERE seen.id IN (1, 2));

-- +goose Down
DELETE FROM runtime_settings
    WHERE name IN ('archive.retention_months', 'archive.client_ip_days') AND updated_by = 0
    AND EXISTS (SELECT 1 FROM runtime_setting_changes WHERE id IN (1, 2) AND changed_by_login = 'upgrade');
DELETE FROM runtime_setting_changes WHERE id IN (1, 2) AND changed_by_login = 'upgrade';
UPDATE queue_policies
    SET welcome = LEFT(JSON_UNQUOTE(JSON_EXTRACT(replies, '$.welcome."en-US"')), 500)
    WHERE welcome IS NULL AND JSON_EXTRACT(replies, '$.welcome."en-US"') IS NOT NULL;
ALTER TABLE queue_policies DROP COLUMN replies;
