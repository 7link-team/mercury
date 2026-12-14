-- +goose Up
-- Provider configuration in the console (docs/provider-config.md). One
-- document per kind and name, with secret fields sealed one by one with
-- IM_SETTINGS_KEY, and an audit of every save, reset and test. Kind `secret`
-- holds values the server creates for itself (the unsubscribe link key); the
-- console never lists them. Only adds tables: older binaries ignore them.

CREATE TABLE `provider_configs` (
  `tenant_id` bigint NOT NULL DEFAULT '0',
  `kind` enum('push_app','sms','sms_routes','email','whatsapp','mailbox','storage','rtc','secret') NOT NULL,
  `name` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `document` json NOT NULL,
  `revision` bigint NOT NULL DEFAULT '0',
  `disabled_at` datetime(6) DEFAULT NULL,
  `disabled_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`kind`,`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `provider_config_changes` (
  `id` bigint NOT NULL,
  `tenant_id` bigint NOT NULL DEFAULT '0',
  `kind` enum('push_app','sms','sms_routes','email','whatsapp','mailbox','storage','rtc','secret') NOT NULL,
  `name` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `action` enum('save','disable','reset','test') NOT NULL,
  `old_document` json DEFAULT NULL,
  `new_document` json DEFAULT NULL,
  `result` json DEFAULT NULL,
  `reason` varchar(200) NOT NULL,
  `changed_at` datetime(6) NOT NULL,
  `changed_by` bigint NOT NULL DEFAULT '0',
  `changed_by_login` varchar(64) NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `provider_config_changes_item` (`tenant_id`,`kind`,`name`,`changed_at`,`id`),
  KEY `provider_config_changes_kind` (`tenant_id`,`kind`,`changed_at`,`id`),
  KEY `provider_config_changes_time` (`tenant_id`,`changed_at`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The reason an operator gave for a console change to notification settings.
ALTER TABLE `notify_audit_events` ADD COLUMN `reason` varchar(200) DEFAULT NULL;

-- +goose Down
ALTER TABLE `notify_audit_events` DROP COLUMN `reason`;
DROP TABLE IF EXISTS `provider_config_changes`;
DROP TABLE IF EXISTS `provider_configs`;
