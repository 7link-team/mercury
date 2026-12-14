-- +goose Up
-- Built-in notification module (docs/notifications.md, P1). Devices belong to
-- a person instead of an IM session; every send, delivery, provider attempt
-- and configuration change is recorded. push_devices and push_outbox stay so
-- replicas of the previous release keep working during a rolling upgrade; a
-- later release drops them.

CREATE TABLE `notify_devices` (
  `tenant_id` bigint NOT NULL,
  `actor_id` bigint NOT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `installation_id` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `platform` enum('apns','pushkit','fcm') NOT NULL,
  `device_token` varbinary(4096) NOT NULL,
  `device_token_hash` binary(32) NOT NULL,
  `session_hash` binary(32) DEFAULT NULL,
  `locale` varchar(35) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `time_zone` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `registered_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `registered_by` bigint NOT NULL DEFAULT '0',
  `expires_at` datetime(6) NOT NULL,
  `expires_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`app_id`,`actor_id`,`installation_id`,`platform`),
  UNIQUE KEY `notify_device_token` (`tenant_id`,`app_id`,`platform`,`device_token_hash`),
  KEY `notify_device_actor` (`tenant_id`,`actor_id`),
  KEY `notify_device_session` (`session_hash`),
  KEY `notify_device_expiry` (`expires_at`),
  CONSTRAINT `notify_device_actor` FOREIGN KEY (`tenant_id`,`actor_id`) REFERENCES `actors` (`tenant_id`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `notify_categories` (
  `tenant_id` bigint NOT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `category_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `kind` enum('transactional','marketing') NOT NULL,
  `names` json NOT NULL,
  `descriptions` json DEFAULT NULL,
  `default_enabled` tinyint(1) NOT NULL DEFAULT '1',
  `locked` tinyint(1) NOT NULL DEFAULT '0',
  `position` smallint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) DEFAULT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  `disabled_at` datetime(6) DEFAULT NULL,
  `disabled_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`app_id`,`category_key`),
  CONSTRAINT `notify_category_lock` CHECK ((`locked` = 0) or (`default_enabled` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `notify_preferences` (
  `tenant_id` bigint NOT NULL,
  `actor_id` bigint NOT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `category_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `channel` enum('*','push','sms','email') NOT NULL DEFAULT '*',
  `enabled` tinyint(1) NOT NULL,
  `updated_at` datetime(6) NOT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`actor_id`,`app_id`,`category_key`,`channel`),
  CONSTRAINT `notify_preference_actor` FOREIGN KEY (`tenant_id`,`actor_id`) REFERENCES `actors` (`tenant_id`,`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `notify_notifications` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `client_ref` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `category_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `kind` enum('transactional','marketing') NOT NULL,
  `target_kind` enum('actors','topic','tenant') NOT NULL,
  `topic` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `targets` json DEFAULT NULL,
  `target_count` int unsigned NOT NULL DEFAULT '0',
  `priority` enum('normal','high') NOT NULL DEFAULT 'normal',
  `collapse_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `payload` json NOT NULL,
  `send_at` datetime(6) NOT NULL,
  `send_by` bigint NOT NULL DEFAULT '0',
  `expires_at` datetime(6) NOT NULL,
  `expires_by` bigint NOT NULL DEFAULT '0',
  `fanout_cursor` bigint DEFAULT NULL,
  `fanout_at` datetime(6) DEFAULT NULL,
  `fanout_by` bigint NOT NULL DEFAULT '0',
  `canceled_at` datetime(6) DEFAULT NULL,
  `canceled_by` bigint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `notify_notification_ref` (`tenant_id`,`client_ref`),
  KEY `notify_notification_list` (`tenant_id`,`created_at`,`id`),
  KEY `notify_notification_fanout` (`fanout_at`,`send_at`),
  KEY `notify_notification_created` (`created_at`),
  CONSTRAINT `notify_notification_topic` CHECK (((`target_kind` = 'topic') = (`topic` is not null))),
  CONSTRAINT `notify_notification_payload` CHECK ((json_storage_size(`payload`) <= 8192)),
  CONSTRAINT `notify_notification_targets` CHECK (((`targets` is null) or (json_storage_size(`targets`) <= 32768)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `notify_deliveries` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint NOT NULL,
  `actor_id` bigint DEFAULT NULL,
  `channel` enum('apns','pushkit','fcm','sms','email') DEFAULT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `installation_id` char(36) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `endpoint_hash` binary(32) DEFAULT NULL,
  `endpoint_hint` varchar(16) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `notification_id` bigint DEFAULT NULL,
  `conversation_id` bigint DEFAULT NULL,
  `message_seq` bigint DEFAULT NULL,
  `call_id` bigint DEFAULT NULL,
  `state` enum('queued','accepted','delivered','rejected','invalid_endpoint','expired','skipped','canceled') NOT NULL DEFAULT 'queued',
  `reason` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `attempts` tinyint unsigned NOT NULL DEFAULT '0',
  `lease_id` char(36) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `provider_message_id` varchar(128) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `available_at` datetime(6) DEFAULT CURRENT_TIMESTAMP(6),
  `available_by` bigint NOT NULL DEFAULT '0',
  `expires_at` datetime(6) NOT NULL,
  `expires_by` bigint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `finished_at` datetime(6) DEFAULT NULL,
  `finished_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  KEY `next_delivery` (`available_at`,`id`),
  KEY `notify_delivery_notification` (`tenant_id`,`notification_id`,`state`),
  KEY `notify_delivery_list` (`tenant_id`,`created_at`,`id`),
  KEY `notify_delivery_actor` (`tenant_id`,`actor_id`,`created_at`),
  KEY `notify_delivery_message` (`tenant_id`,`conversation_id`,`message_seq`),
  KEY `notify_delivery_call` (`tenant_id`,`call_id`),
  KEY `notify_delivery_created` (`created_at`),
  CONSTRAINT `notify_delivery_notification` FOREIGN KEY (`tenant_id`,`notification_id`) REFERENCES `notify_notifications` (`tenant_id`,`id`) ON DELETE CASCADE,
  CONSTRAINT `notify_delivery_source` CHECK ((((`notification_id` is not null) + (`message_seq` is not null)) + (`call_id` is not null)) = 1),
  CONSTRAINT `notify_delivery_finished` CHECK (((`state` = 'queued') = (`finished_at` is null))),
  CONSTRAINT `notify_delivery_queue` CHECK (((`state` <> 'queued') or ((`available_at` is not null) and (`channel` is not null))))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `notify_delivery_attempts` (
  `delivery_id` bigint NOT NULL,
  `attempt` tinyint unsigned NOT NULL,
  `started_at` datetime(6) NOT NULL,
  `started_by` bigint NOT NULL DEFAULT '0',
  `duration_ms` int unsigned NOT NULL,
  `outcome` enum('accepted','retry','rejected','invalid_endpoint','skipped') NOT NULL,
  `http_status` smallint DEFAULT NULL,
  `reason` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `replica` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  PRIMARY KEY (`delivery_id`,`attempt`),
  CONSTRAINT `notify_attempt_delivery` FOREIGN KEY (`delivery_id`) REFERENCES `notify_deliveries` (`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `notify_audit_events` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint NOT NULL,
  `occurred_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `occurred_by` bigint NOT NULL DEFAULT '0',
  `source` enum('platform','user','console','worker','migration') NOT NULL,
  `entity` enum('device','category','preference','notification','contact','policy','topic') NOT NULL,
  `entity_key` varchar(200) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `action` varchar(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `before_value` json DEFAULT NULL,
  `after_value` json DEFAULT NULL,
  `assertion_hash` binary(32) DEFAULT NULL,
  `client_ip` varbinary(16) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `notify_audit_list` (`tenant_id`,`occurred_at`,`id`),
  KEY `notify_audit_entity` (`tenant_id`,`entity`,`entity_key`,`occurred_at`),
  KEY `notify_audit_occurred` (`occurred_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- IM's own categories, for every organization and app.
INSERT INTO `notify_categories` (`tenant_id`, `app_id`, `category_key`, `kind`, `names`, `descriptions`, `default_enabled`, `locked`, `position`) VALUES
  (0, '*', 'im.message', 'transactional',
   JSON_OBJECT('zh-CN', '客服消息', 'en-US', 'Support messages', 'ms-MY', 'Mesej sokongan'),
   JSON_OBJECT('zh-CN', '客服或客户发来的新消息', 'en-US', 'New messages in your support conversations', 'ms-MY', 'Mesej baharu dalam perbualan sokongan anda'),
   1, 0, 0),
  (0, '*', 'im.call', 'transactional',
   JSON_OBJECT('zh-CN', '语音来电', 'en-US', 'Voice calls', 'ms-MY', 'Panggilan suara'),
   JSON_OBJECT('zh-CN', '客服语音通话的来电提醒', 'en-US', 'Incoming support voice calls', 'ms-MY', 'Panggilan suara sokongan masuk'),
   1, 1, 1);

-- Devices of live sessions move to their owner. Two sessions of one person on
-- one installation keep the first token found; the app registers again on launch.
INSERT INTO `notify_devices` (`tenant_id`, `actor_id`, `app_id`, `installation_id`, `platform`,
  `device_token`, `device_token_hash`, `session_hash`, `expires_at`)
SELECT s.`tenant_id`, s.`actor_id`, 'default', d.`installation_id`, d.`platform`,
  d.`device_token`, d.`device_token_hash`, d.`session_hash`, UTC_TIMESTAMP(6) + INTERVAL 90 DAY
FROM `push_devices` d JOIN `chat_sessions` s ON s.`token_hash` = d.`session_hash`
WHERE s.`expires_at` > UTC_TIMESTAMP()
ON DUPLICATE KEY UPDATE `registered_at` = `notify_devices`.`registered_at`;

INSERT INTO `notify_audit_events` (`tenant_id`, `source`, `entity`, `entity_key`, `action`, `after_value`)
SELECT `tenant_id`, 'migration', 'device',
  CONCAT(`actor_id`, ':', `app_id`, ':', `installation_id`, ':', `platform`), 'register',
  JSON_OBJECT('app', `app_id`, 'platform', `platform`, 'token_hint', RIGHT(CAST(`device_token` AS CHAR CHARACTER SET ascii), 4))
FROM `notify_devices`;

-- +goose Down
DROP TABLE IF EXISTS `notify_audit_events`;
DROP TABLE IF EXISTS `notify_delivery_attempts`;
DROP TABLE IF EXISTS `notify_deliveries`;
DROP TABLE IF EXISTS `notify_notifications`;
DROP TABLE IF EXISTS `notify_preferences`;
DROP TABLE IF EXISTS `notify_categories`;
DROP TABLE IF EXISTS `notify_devices`;
