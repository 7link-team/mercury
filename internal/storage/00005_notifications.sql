-- +goose Up
-- Built-in notification module (docs/notifications.md, P1 to P4). Devices belong to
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
  `channel` enum('*','push','sms','email','whatsapp') NOT NULL DEFAULT '*',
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
  `channels` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT 'push',
  `fallback` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `template_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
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
  `channel` enum('apns','pushkit','fcm','sms','email','whatsapp','inbox') DEFAULT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `target_index` smallint unsigned DEFAULT NULL,
  `step` tinyint unsigned NOT NULL DEFAULT '0',
  `endpoint` varchar(320) DEFAULT NULL,
  `locale` varchar(35) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `provider` varchar(32) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `region` varchar(8) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `segments` tinyint unsigned DEFAULT NULL,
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
  KEY `notify_delivery_report` (`channel`,`provider_message_id`),
  KEY `notify_delivery_address` (`endpoint_hash`,`created_at`),
  KEY `notify_delivery_target` (`tenant_id`,`notification_id`,`target_index`,`step`),
  CONSTRAINT `notify_delivery_notification` FOREIGN KEY (`tenant_id`,`notification_id`) REFERENCES `notify_notifications` (`tenant_id`,`id`) ON DELETE CASCADE,
  CONSTRAINT `notify_delivery_source` CHECK ((((`notification_id` is not null) + (`message_seq` is not null)) + (`call_id` is not null)) = 1),
  CONSTRAINT `notify_delivery_finished` CHECK (((`state` = 'queued') = (`finished_at` is null))),
  CONSTRAINT `notify_delivery_queue` CHECK (((`state` <> 'queued') or ((`available_at` is not null) and (`channel` is not null)))),
  CONSTRAINT `notify_delivery_endpoint` CHECK (((`state` = 'queued') or (`endpoint` is null)))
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
  `provider` varchar(32) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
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
  `entity` enum('device','category','preference','notification','contact','template','suppression','policy','topic') NOT NULL,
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

-- Phone and email the integrating platform holds for a person. WhatsApp uses
-- the phone. The address is kept because it is needed to send; the digest
-- finds suppressions and per-address limits.
CREATE TABLE `notify_contacts` (
  `tenant_id` bigint NOT NULL,
  `actor_id` bigint NOT NULL,
  `kind` enum('phone','email') NOT NULL,
  `address` varchar(320) NOT NULL,
  `address_hash` binary(32) NOT NULL,
  `locale` varchar(35) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `updated_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`actor_id`,`kind`),
  KEY `notify_contact_address` (`tenant_id`,`address_hash`),
  CONSTRAINT `notify_contact_actor` FOREIGN KEY (`tenant_id`,`actor_id`) REFERENCES `actors` (`tenant_id`,`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Message templates per channel and locale; tenant 0 holds shared ones and
-- locale '*' matches any. SMS and WhatsApp send only templates. provider_refs
-- names the provider's own approved template, such as an Aliyun template code.
CREATE TABLE `notify_templates` (
  `tenant_id` bigint NOT NULL,
  `template_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `channel` enum('push','inbox','sms','email','whatsapp') NOT NULL,
  `locale` varchar(35) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '*',
  `subject` varchar(200) DEFAULT NULL,
  `body` text NOT NULL,
  `html` mediumtext,
  `variables` json NOT NULL,
  `provider_refs` json DEFAULT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) DEFAULT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  `disabled_at` datetime(6) DEFAULT NULL,
  `disabled_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`template_key`,`channel`,`locale`),
  CONSTRAINT `notify_template_html` CHECK (((`html` is null) or (length(`html`) <= 262144)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Addresses that must not be sent to. 'unsubscribed' stops marketing only;
-- bounces, complaints and manual blocks stop everything.
CREATE TABLE `notify_suppressions` (
  `tenant_id` bigint NOT NULL,
  `channel` enum('sms','email','whatsapp') NOT NULL,
  `address_hash` binary(32) NOT NULL,
  `address_hint` varchar(16) DEFAULT NULL,
  `reason` enum('unsubscribed','bounced','complained','manual') NOT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`channel`,`address_hash`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- The in-app inbox: one row per person and business notification, with its
-- own copy of the content so it outlives the delivery records.
CREATE TABLE `notify_inbox` (
  `tenant_id` bigint NOT NULL,
  `actor_id` bigint NOT NULL,
  `notification_id` bigint NOT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `category_key` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `payload` json NOT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `read_at` datetime(6) DEFAULT NULL,
  `read_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`actor_id`,`notification_id`),
  KEY `notify_inbox_list` (`tenant_id`,`actor_id`,`app_id`,`created_at`,`notification_id`),
  KEY `notify_inbox_created` (`created_at`),
  CONSTRAINT `notify_inbox_actor` FOREIGN KEY (`tenant_id`,`actor_id`) REFERENCES `actors` (`tenant_id`,`id`) ON DELETE CASCADE,
  CONSTRAINT `notify_inbox_payload` CHECK ((json_storage_size(`payload`) <= 8192))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Sends and outcomes per day, organization, channel, provider and dialing
-- region, for cost reports. Kept longer than the delivery records.
CREATE TABLE `notify_usage_daily` (
  `day` date NOT NULL,
  `tenant_id` bigint NOT NULL,
  `channel` enum('apns','pushkit','fcm','sms','email','whatsapp','inbox') NOT NULL,
  `provider` varchar(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  `region` varchar(8) CHARACTER SET ascii COLLATE ascii_bin NOT NULL DEFAULT '',
  `accepted` int unsigned NOT NULL DEFAULT '0',
  `delivered` int unsigned NOT NULL DEFAULT '0',
  `failed` int unsigned NOT NULL DEFAULT '0',
  `segments` int unsigned NOT NULL DEFAULT '0',
  PRIMARY KEY (`day`,`tenant_id`,`channel`,`provider`,`region`),
  KEY `notify_usage_tenant` (`tenant_id`,`day`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Topic subscriptions, kept by the platform; a person may leave a topic.
CREATE TABLE `notify_topic_members` (
  `tenant_id` bigint NOT NULL,
  `app_id` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `topic` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `actor_id` bigint NOT NULL,
  `subscribed_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `subscribed_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`app_id`,`topic`,`actor_id`),
  KEY `notify_topic_actor` (`tenant_id`,`actor_id`),
  CONSTRAINT `notify_topic_actor` FOREIGN KEY (`tenant_id`,`actor_id`) REFERENCES `actors` (`tenant_id`,`id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- Sending policy of an organization; tenant 0 is the default for all. A NULL
-- column inherits the default. Quiet hours and the per-person caps apply to marketing; sms_daily counts every SMS.
CREATE TABLE `notify_policies` (
  `tenant_id` bigint NOT NULL,
  `quiet_start` smallint unsigned DEFAULT NULL,
  `quiet_end` smallint unsigned DEFAULT NULL,
  `time_zone` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `marketing_daily` json DEFAULT NULL,
  `sms_daily` int unsigned DEFAULT NULL,
  `sends_per_minute` int unsigned DEFAULT NULL,
  `updated_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`),
  CONSTRAINT `notify_policy_quiet` CHECK (((`quiet_start` is null) = (`quiet_end` is null)) and ((`quiet_start` is null) or ((`quiet_start` < 1440) and (`quiet_end` < 1440))))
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
DROP TABLE IF EXISTS `notify_policies`;
DROP TABLE IF EXISTS `notify_topic_members`;
DROP TABLE IF EXISTS `notify_usage_daily`;
DROP TABLE IF EXISTS `notify_inbox`;
DROP TABLE IF EXISTS `notify_suppressions`;
DROP TABLE IF EXISTS `notify_templates`;
DROP TABLE IF EXISTS `notify_contacts`;
DROP TABLE IF EXISTS `notify_audit_events`;
DROP TABLE IF EXISTS `notify_delivery_attempts`;
DROP TABLE IF EXISTS `notify_deliveries`;
DROP TABLE IF EXISTS `notify_notifications`;
DROP TABLE IF EXISTS `notify_preferences`;
DROP TABLE IF EXISTS `notify_categories`;
DROP TABLE IF EXISTS `notify_devices`;
