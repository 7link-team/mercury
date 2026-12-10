-- +goose Up
-- The complete schema of the first release. Later changes are new numbered
-- migrations; this file is never edited once released.

CREATE TABLE `tenants` (
  `id` bigint NOT NULL,
  `slug` varchar(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `display_name` varchar(160) NOT NULL,
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `kind` varchar(32) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `parent_id` bigint DEFAULT NULL,
  `origin` enum('local','platform') NOT NULL DEFAULT 'local',
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) DEFAULT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  `disabled_at` datetime(6) DEFAULT NULL,
  `disabled_by` bigint NOT NULL DEFAULT '0',
  `operator_at` datetime(6) DEFAULT NULL,
  `operator_by` bigint NOT NULL DEFAULT '0',
  `operator_slot` tinyint GENERATED ALWAYS AS (if((`operator_at` is null),NULL,1)) STORED,
  `guests_open_at` datetime(6) DEFAULT NULL,
  `guests_open_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`),
  UNIQUE KEY `tenants_slug_uq` (`slug`),
  UNIQUE KEY `tenant_operator` (`operator_slot`),
  KEY `tenant_parent` (`parent_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `actors` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `role` enum('guest','agent','bot') NOT NULL,
  `is_admin` tinyint(1) NOT NULL DEFAULT '0',
  `enabled` tinyint(1) NOT NULL DEFAULT '1',
  `capacity` smallint unsigned NOT NULL DEFAULT '10',
  `schedule_enabled` tinyint(1) NOT NULL DEFAULT '0',
  `schedule_revision` bigint NOT NULL DEFAULT '0',
  `last_seen_at` datetime(6) DEFAULT NULL,
  `last_seen_by` bigint NOT NULL DEFAULT '0',
  `position` varchar(64) DEFAULT NULL,
  `disabled_at` datetime(6) DEFAULT NULL,
  `disabled_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  KEY `actor_role` (`tenant_id`,`role`),
  CONSTRAINT `actors_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `actor_capacity_range` CHECK ((`capacity` between 1 and 100))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `support_queues` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `name` varchar(100) NOT NULL,
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `queue_name` (`tenant_id`,`name`),
  CONSTRAINT `support_queues_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `chat_sessions` (
  `token_hash` binary(32) NOT NULL,
  `tenant_id` bigint NOT NULL,
  `actor_id` bigint NOT NULL,
  `expires_at` timestamp NOT NULL,
  `requester_queue_id` bigint DEFAULT NULL,
  `parent_hash` binary(32) DEFAULT NULL,
  PRIMARY KEY (`token_hash`),
  KEY `chat_sessions_expiry` (`expires_at`),
  KEY `chat_session_requester_queue` (`tenant_id`,`requester_queue_id`),
  KEY `chat_sessions_ibfk_1` (`tenant_id`,`actor_id`),
  KEY `chat_session_parent` (`parent_hash`),
  CONSTRAINT `chat_session_requester_queue` FOREIGN KEY (`tenant_id`, `requester_queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`),
  CONSTRAINT `chat_sessions_ibfk_1` FOREIGN KEY (`tenant_id`, `actor_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `agent_presence` (
  `token_hash` binary(32) NOT NULL,
  `valid_until` timestamp NOT NULL,
  PRIMARY KEY (`token_hash`),
  CONSTRAINT `agent_presence_ibfk_1` FOREIGN KEY (`token_hash`) REFERENCES `chat_sessions` (`token_hash`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `agent_shifts` (
  `tenant_id` bigint NOT NULL,
  `agent_id` bigint NOT NULL,
  `starts_at` datetime(6) NOT NULL,
  `starts_by` bigint NOT NULL DEFAULT '0',
  `ends_at` datetime(6) NOT NULL,
  `ends_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`agent_id`,`starts_at`),
  CONSTRAINT `agent_shifts_ibfk_1` FOREIGN KEY (`tenant_id`, `agent_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `agent_shifts_chk_1` CHECK ((`starts_at` < `ends_at`))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversations` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `requester_id` bigint NOT NULL,
  `agent_id` bigint DEFAULT NULL,
  `request_key` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `subject` varchar(160) NOT NULL,
  `last_seq` bigint NOT NULL DEFAULT '0',
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `closed_at` timestamp(6) NULL DEFAULT NULL,
  `closed_by` bigint DEFAULT NULL,
  `queue_id` bigint DEFAULT NULL,
  `first_response_due_at` datetime(6) DEFAULT NULL,
  `first_response_due_by` bigint NOT NULL DEFAULT '0',
  `first_response_at` datetime(6) DEFAULT NULL,
  `first_response_by` bigint NOT NULL DEFAULT '0',
  `first_response_seq` bigint DEFAULT NULL,
  `first_response_escalated_at` datetime(6) DEFAULT NULL,
  `first_response_escalated_by` bigint NOT NULL DEFAULT '0',
  `first_assigned_at` datetime(6) DEFAULT NULL,
  `first_assigned_by` bigint NOT NULL DEFAULT '0',
  `close_reason` enum('closed','abandoned') DEFAULT NULL,
  `left_message_at` datetime(6) DEFAULT NULL,
  `left_message_by` bigint NOT NULL DEFAULT '0',
  `offered_message_at` datetime(6) DEFAULT NULL,
  `offered_message_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `conversation_request` (`tenant_id`,`requester_id`,`request_key`),
  KEY `conversation_queue` (`tenant_id`,`agent_id`,`created_at`,`id`),
  KEY `conversation_requester` (`tenant_id`,`requester_id`,`created_at`,`id`),
  KEY `conversation_named_queue` (`tenant_id`,`queue_id`,`agent_id`,`closed_at`,`created_at`),
  KEY `first_response_escalation` (`first_response_escalated_at`,`first_response_at`,`closed_at`,`first_response_due_at`),
  KEY `conversation_report` (`tenant_id`,`created_at`,`queue_id`),
  KEY `conversations_ibfk_3` (`tenant_id`,`closed_by`),
  KEY `conversation_closed` (`tenant_id`,`closed_at`),
  KEY `conversation_waiting` (`closed_at`,`agent_id`,`left_message_at`,`created_at`),
  CONSTRAINT `conversation_support_queue` FOREIGN KEY (`tenant_id`, `queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`),
  CONSTRAINT `conversations_ibfk_1` FOREIGN KEY (`tenant_id`, `requester_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `conversations_ibfk_2` FOREIGN KEY (`tenant_id`, `agent_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `conversations_ibfk_3` FOREIGN KEY (`tenant_id`, `closed_by`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `calls` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `caller_id` bigint NOT NULL,
  `callee_id` bigint NOT NULL,
  `request_key` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `provider` varchar(32) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `provider_version` varchar(48) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `state` enum('ringing','accepted','declined','ended','expired') NOT NULL,
  `deadline` timestamp(6) NOT NULL,
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `active_conversation` bigint GENERATED ALWAYS AS ((case when (`state` in (_utf8mb4'ringing',_utf8mb4'accepted')) then `conversation_id` end)) STORED,
  `caller_session_hash` binary(32) DEFAULT NULL,
  `callee_session_hash` binary(32) DEFAULT NULL,
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `call_request` (`tenant_id`,`conversation_id`,`caller_id`,`request_key`),
  UNIQUE KEY `call_active` (`tenant_id`,`active_conversation`),
  KEY `call_history` (`tenant_id`,`conversation_id`,`created_at`,`id`),
  KEY `call_caller_active` (`tenant_id`,`caller_id`,`state`,`deadline`),
  KEY `call_callee_active` (`tenant_id`,`callee_id`,`state`,`deadline`),
  CONSTRAINT `calls_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`),
  CONSTRAINT `calls_ibfk_2` FOREIGN KEY (`tenant_id`, `caller_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `calls_ibfk_3` FOREIGN KEY (`tenant_id`, `callee_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversation_archives` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `object_key` varchar(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `message_count` int NOT NULL,
  `last_seq` bigint NOT NULL,
  `bytes` bigint NOT NULL,
  `sha256` binary(32) NOT NULL,
  `archived_at` datetime(6) NOT NULL,
  `archived_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`conversation_id`),
  CONSTRAINT `conversation_archive_conversation` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `messages` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `seq` bigint NOT NULL,
  `author_id` bigint NOT NULL,
  `request_key` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `body` text NOT NULL,
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `id` bigint NOT NULL,
  `kind` enum('chat','bot','card') NOT NULL DEFAULT 'chat',
  `bot` json DEFAULT NULL,
  `card` json DEFAULT NULL,
  PRIMARY KEY (`tenant_id`,`conversation_id`,`seq`),
  UNIQUE KEY `message_request` (`tenant_id`,`conversation_id`,`author_id`,`request_key`),
  CONSTRAINT `messages_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversation_attachments` (
  `object_id` bigint NOT NULL,
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `message_seq` bigint DEFAULT NULL,
  `file_name` varchar(180) NOT NULL,
  `kind` enum('file','voice') NOT NULL,
  `media_type` varchar(32) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
  `size_bytes` int NOT NULL,
  `digest` binary(32) NOT NULL,
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`object_id`),
  UNIQUE KEY `message_attachment` (`tenant_id`,`conversation_id`,`message_seq`),
  KEY `uncommitted_attachments` (`message_seq`,`created_at`,`object_id`),
  CONSTRAINT `conversation_attachments_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`, `message_seq`) REFERENCES `messages` (`tenant_id`, `conversation_id`, `seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversation_contacts` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `name` varchar(80) NOT NULL DEFAULT '',
  `email` varchar(254) DEFAULT NULL,
  `phone` varchar(32) DEFAULT NULL,
  `note` varchar(500) NOT NULL DEFAULT '',
  `created_at` datetime(6) NOT NULL,
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`conversation_id`),
  CONSTRAINT `conversation_contact_conversation` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversation_contexts` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `client_ip` varchar(45) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `country_code` char(2) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `region` varchar(128) DEFAULT NULL,
  `city` varchar(128) DEFAULT NULL,
  `geo_sources` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `geo_checked` tinyint unsigned NOT NULL DEFAULT '0',
  `user_agent` varchar(512) DEFAULT NULL,
  `channel` enum('web','h5','app','desktop','mini_program') DEFAULT NULL,
  `app_name` varchar(64) DEFAULT NULL,
  `app_version` varchar(32) DEFAULT NULL,
  `app_platform` varchar(32) DEFAULT NULL,
  `page_url` varchar(2048) DEFAULT NULL,
  `page_title` varchar(200) DEFAULT NULL,
  `referrer` varchar(2048) DEFAULT NULL,
  `locale` varchar(35) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `time_zone` varchar(64) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `item_type` enum('product','order','service','other') DEFAULT NULL,
  `item_id` varchar(128) DEFAULT NULL,
  `item_title` varchar(200) DEFAULT NULL,
  `item_url` varchar(2048) DEFAULT NULL,
  `item_price` varchar(32) DEFAULT NULL,
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `client_ip_held` tinyint GENERATED ALWAYS AS ((`client_ip` is not null)) VIRTUAL /*!80023 INVISIBLE */,
  PRIMARY KEY (`tenant_id`,`conversation_id`),
  KEY `conversation_context_created` (`created_at`),
  KEY `conversation_context_ip` (`client_ip_held`,`created_at`),
  CONSTRAINT `conversation_context_conversation` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversation_reads` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `actor_id` bigint NOT NULL,
  `last_read_seq` bigint NOT NULL,
  PRIMARY KEY (`tenant_id`,`conversation_id`,`actor_id`),
  KEY `conversation_reads_ibfk_2` (`tenant_id`,`actor_id`),
  CONSTRAINT `conversation_reads_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`),
  CONSTRAINT `conversation_reads_ibfk_2` FOREIGN KEY (`tenant_id`, `actor_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `conversation_transfers` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `from_agent_id` bigint NOT NULL,
  `to_agent_id` bigint NOT NULL,
  `created_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `id` bigint NOT NULL,
  PRIMARY KEY (`id`),
  KEY `conversation_transfers_ibfk_1` (`tenant_id`,`conversation_id`),
  KEY `conversation_transfers_ibfk_2` (`tenant_id`,`from_agent_id`),
  KEY `conversation_transfers_ibfk_3` (`tenant_id`,`to_agent_id`),
  CONSTRAINT `conversation_transfers_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`),
  CONSTRAINT `conversation_transfers_ibfk_2` FOREIGN KEY (`tenant_id`, `from_agent_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `conversation_transfers_ibfk_3` FOREIGN KEY (`tenant_id`, `to_agent_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `email_conversations` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `mailbox` varchar(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `sender` varchar(254) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin NOT NULL,
  PRIMARY KEY (`tenant_id`,`conversation_id`),
  CONSTRAINT `email_conversations_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `inbound_email_messages` (
  `tenant_id` bigint NOT NULL,
  `mailbox` varchar(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `message_id` varbinary(255) NOT NULL,
  `conversation_id` bigint NOT NULL,
  `message_seq` bigint NOT NULL,
  `payload_hash` binary(32) NOT NULL,
  PRIMARY KEY (`tenant_id`,`mailbox`,`message_id`),
  KEY `inbound_email_messages_ibfk_1` (`tenant_id`,`conversation_id`,`message_seq`),
  CONSTRAINT `inbound_email_messages_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`, `message_seq`) REFERENCES `messages` (`tenant_id`, `conversation_id`, `seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `knowledge_articles` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `revision` bigint NOT NULL DEFAULT '1',
  `draft_title` varchar(160) NOT NULL,
  `draft_body` text NOT NULL,
  `live_title` varchar(160) DEFAULT NULL,
  `live_body` text,
  PRIMARY KEY (`tenant_id`,`id`),
  FULLTEXT KEY `knowledge_search` (`live_title`,`live_body`) /*!50100 WITH PARSER `ngram` */ ,
  CONSTRAINT `knowledge_articles_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `object_deletions` (
  `id` bigint NOT NULL,
  `kind` varchar(16) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `object_key` varchar(255) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `attempts` int NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL,
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `outbound_email_messages` (
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `message_seq` bigint NOT NULL,
  `mailbox` varchar(63) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `message_id` varbinary(255) NOT NULL,
  `in_reply_to` varbinary(255) NOT NULL,
  `state` enum('queued','accepted','failed') NOT NULL DEFAULT 'queued',
  `attempts` int NOT NULL DEFAULT '0',
  `available_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `available_by` bigint NOT NULL DEFAULT '0',
  `lease_id` char(36) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  PRIMARY KEY (`tenant_id`,`conversation_id`,`message_seq`),
  UNIQUE KEY `outbound_message_id` (`tenant_id`,`mailbox`,`message_id`),
  KEY `outbound_claim` (`state`,`available_at`),
  CONSTRAINT `outbound_email_messages_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`, `message_seq`) REFERENCES `messages` (`tenant_id`, `conversation_id`, `seq`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `platform_assertions` (
  `jti_hash` binary(32) NOT NULL,
  `expires_at` datetime(6) NOT NULL,
  `expires_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`jti_hash`),
  KEY `platform_assertion_expiry` (`expires_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `push_devices` (
  `session_hash` binary(32) NOT NULL,
  `installation_id` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `platform` enum('apns','pushkit','fcm') NOT NULL,
  `device_token` varbinary(4096) NOT NULL,
  `device_token_hash` binary(32) NOT NULL,
  PRIMARY KEY (`session_hash`,`installation_id`,`platform`),
  UNIQUE KEY `push_provider_token` (`platform`,`device_token_hash`),
  CONSTRAINT `push_devices_ibfk_1` FOREIGN KEY (`session_hash`) REFERENCES `chat_sessions` (`token_hash`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `push_outbox` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `tenant_id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `message_seq` bigint DEFAULT NULL,
  `session_hash` binary(32) NOT NULL,
  `installation_id` char(36) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `platform` enum('apns','pushkit','fcm') NOT NULL,
  `device_token_hash` binary(32) NOT NULL,
  `expires_at` datetime(6) NOT NULL,
  `expires_by` bigint NOT NULL DEFAULT '0',
  `available_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `available_by` bigint NOT NULL DEFAULT '0',
  `attempts` int NOT NULL DEFAULT '0',
  `lease_id` char(36) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `call_id` bigint DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `next_push` (`available_at`,`id`),
  KEY `session_hash` (`session_hash`,`installation_id`,`platform`),
  KEY `push_outbox_ibfk_3` (`tenant_id`,`call_id`),
  KEY `push_outbox_ibfk_2` (`tenant_id`,`conversation_id`,`message_seq`),
  CONSTRAINT `push_outbox_ibfk_1` FOREIGN KEY (`session_hash`, `installation_id`, `platform`) REFERENCES `push_devices` (`session_hash`, `installation_id`, `platform`) ON DELETE CASCADE,
  CONSTRAINT `push_outbox_ibfk_2` FOREIGN KEY (`tenant_id`, `conversation_id`, `message_seq`) REFERENCES `messages` (`tenant_id`, `conversation_id`, `seq`),
  CONSTRAINT `push_outbox_ibfk_3` FOREIGN KEY (`tenant_id`, `call_id`) REFERENCES `calls` (`tenant_id`, `id`),
  CONSTRAINT `push_outbox_chk_1` CHECK (((`message_seq` is null) <> (`call_id` is null)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `queue_policies` (
  `tenant_id` bigint NOT NULL,
  `queue_id` bigint NOT NULL DEFAULT '0',
  `abandon_minutes` smallint unsigned DEFAULT NULL,
  `message_minutes` smallint unsigned DEFAULT NULL,
  `bot` tinyint(1) DEFAULT NULL,
  `updated_at` datetime(6) NOT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  `replies` json DEFAULT NULL,
  PRIMARY KEY (`tenant_id`,`queue_id`),
  CONSTRAINT `queue_policy_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `queue_policy_abandon` CHECK (((`abandon_minutes` is null) or (`abandon_minutes` <= 1440))),
  CONSTRAINT `queue_policy_message` CHECK (((`message_minutes` is null) or (`message_minutes` <= 1440)))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `realtime_outbox` (
  `id` bigint NOT NULL AUTO_INCREMENT,
  `channel_name` varchar(100) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `enqueued_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `enqueued_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `request_limits` (
  `bucket_hash` binary(32) NOT NULL,
  `window_until` timestamp NOT NULL,
  `attempts` smallint unsigned NOT NULL,
  PRIMARY KEY (`bucket_hash`),
  KEY `request_limits_expiry` (`window_until`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `requester_identities` (
  `tenant_id` bigint NOT NULL,
  `kind` enum('customer','merchant') NOT NULL,
  `subject_key` binary(32) NOT NULL,
  `actor_id` bigint NOT NULL,
  `shop` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `display_name` varchar(160) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `attributes` json DEFAULT NULL,
  `kind_label` varchar(32) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  PRIMARY KEY (`tenant_id`,`kind`,`subject_key`),
  UNIQUE KEY `requester_actor` (`tenant_id`,`actor_id`),
  CONSTRAINT `requester_identities_ibfk_1` FOREIGN KEY (`tenant_id`, `actor_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `retention_runs` (
  `id` bigint NOT NULL,
  `started_at` datetime(6) NOT NULL,
  `started_by` bigint NOT NULL DEFAULT '0',
  `finished_at` datetime(6) DEFAULT NULL,
  `finished_by` bigint NOT NULL DEFAULT '0',
  `conversations` int NOT NULL DEFAULT '0',
  `objects` int NOT NULL DEFAULT '0',
  `error` varchar(500) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `retention_run_started` (`started_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `runtime_setting_changes` (
  `id` bigint NOT NULL,
  `name` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `old_value` json DEFAULT NULL,
  `new_value` json DEFAULT NULL,
  `reason` varchar(200) NOT NULL,
  `changed_at` datetime(6) NOT NULL,
  `changed_by` bigint NOT NULL DEFAULT '0',
  `changed_by_login` varchar(64) NOT NULL DEFAULT '',
  PRIMARY KEY (`id`),
  KEY `runtime_setting_changes_name` (`name`,`changed_at`,`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `runtime_settings` (
  `name` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `value` json NOT NULL,
  `updated_at` datetime(6) NOT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`name`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `session_handoffs` (
  `code_hash` binary(32) NOT NULL,
  `session_hash` binary(32) NOT NULL,
  `expires_at` datetime(6) NOT NULL,
  `expires_by` bigint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`code_hash`),
  KEY `session_handoff_expiry` (`expires_at`),
  KEY `session_handoff_session` (`session_hash`),
  CONSTRAINT `session_handoff_session` FOREIGN KEY (`session_hash`) REFERENCES `chat_sessions` (`token_hash`) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `setup_codes` (
  `id` tinyint unsigned NOT NULL,
  `code` char(12) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `staff_accounts` (
  `tenant_id` bigint NOT NULL,
  `login_name` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `actor_id` bigint NOT NULL,
  `salt` binary(16) NOT NULL,
  `password_hash` binary(32) NOT NULL,
  `display_name` varchar(160) DEFAULT NULL,
  PRIMARY KEY (`tenant_id`,`login_name`),
  UNIQUE KEY `staff_actor` (`tenant_id`,`actor_id`),
  CONSTRAINT `staff_accounts_ibfk_1` FOREIGN KEY (`tenant_id`, `actor_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `staff_identities` (
  `tenant_id` bigint NOT NULL,
  `subject_key` binary(32) NOT NULL,
  `actor_id` bigint NOT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`subject_key`),
  UNIQUE KEY `staff_identity_actor` (`tenant_id`,`actor_id`),
  CONSTRAINT `staff_identity_actor` FOREIGN KEY (`tenant_id`, `actor_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `staff_invitations` (
  `token_hash` binary(32) NOT NULL,
  `tenant_id` bigint NOT NULL,
  `login_name` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `expires_at` timestamp NOT NULL,
  `accepted_at` timestamp NULL DEFAULT NULL,
  PRIMARY KEY (`token_hash`),
  KEY `staff_invitations_ibfk_1` (`tenant_id`),
  CONSTRAINT `staff_invitations_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `support_queue_members` (
  `tenant_id` bigint NOT NULL,
  `queue_id` bigint NOT NULL,
  `agent_id` bigint NOT NULL,
  PRIMARY KEY (`tenant_id`,`queue_id`,`agent_id`),
  KEY `queue_member` (`tenant_id`,`agent_id`,`queue_id`),
  CONSTRAINT `queue_member_queue` FOREIGN KEY (`tenant_id`, `queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`),
  CONSTRAINT `support_queue_members_ibfk_2` FOREIGN KEY (`tenant_id`, `agent_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `support_tickets` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `conversation_id` bigint NOT NULL,
  `queue_id` bigint DEFAULT NULL,
  `subject` varchar(160) NOT NULL,
  `status` enum('open','pending','resolved') NOT NULL DEFAULT 'open',
  `revision` bigint NOT NULL DEFAULT '1',
  `assignee_id` bigint DEFAULT NULL,
  `priority` enum('low','normal','high','urgent') NOT NULL DEFAULT 'normal',
  `sla_minutes` int NOT NULL DEFAULT '0',
  `sla_due_at` datetime(6) DEFAULT NULL,
  `sla_due_by` bigint NOT NULL DEFAULT '0',
  `sla_resolved_at` datetime(6) DEFAULT NULL,
  `sla_resolved_by` bigint NOT NULL DEFAULT '0',
  `sla_business_hours` json DEFAULT NULL,
  `sla_escalated_at` datetime(6) DEFAULT NULL,
  `sla_escalated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `ticket_conversation` (`tenant_id`,`conversation_id`),
  KEY `ticket_queue_status` (`tenant_id`,`queue_id`,`status`,`id`),
  KEY `ticket_assignee` (`tenant_id`,`assignee_id`,`id`),
  KEY `ticket_sla_due` (`tenant_id`,`sla_resolved_at`,`sla_due_at`,`id`),
  KEY `resolution_escalation` (`sla_escalated_at`,`sla_resolved_at`,`sla_due_at`),
  CONSTRAINT `support_tickets_ibfk_1` FOREIGN KEY (`tenant_id`, `conversation_id`) REFERENCES `conversations` (`tenant_id`, `id`),
  CONSTRAINT `support_tickets_ibfk_3` FOREIGN KEY (`tenant_id`, `assignee_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `ticket_support_queue` FOREIGN KEY (`tenant_id`, `queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `support_ticket_events` (
  `tenant_id` bigint NOT NULL,
  `ticket_id` bigint NOT NULL,
  `revision` bigint NOT NULL,
  `actor_id` bigint DEFAULT NULL,
  `status` enum('open','pending','resolved') NOT NULL,
  `occurred_at` timestamp(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `occurred_by` bigint NOT NULL DEFAULT '0',
  `event_kind` enum('status','assignment','priority','note','sla_escalation') NOT NULL DEFAULT 'status',
  `assignee_id` bigint DEFAULT NULL,
  `priority` enum('low','normal','high','urgent') NOT NULL DEFAULT 'normal',
  `note` varchar(2000) DEFAULT NULL,
  `sla_due_at` datetime(6) DEFAULT NULL,
  `sla_due_by` bigint NOT NULL DEFAULT '0',
  `sla_resolved_at` datetime(6) DEFAULT NULL,
  `sla_resolved_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`ticket_id`,`revision`),
  KEY `support_ticket_events_ibfk_2` (`tenant_id`,`actor_id`),
  KEY `support_ticket_events_ibfk_3` (`tenant_id`,`assignee_id`),
  CONSTRAINT `support_ticket_events_ibfk_1` FOREIGN KEY (`tenant_id`, `ticket_id`) REFERENCES `support_tickets` (`tenant_id`, `id`),
  CONSTRAINT `support_ticket_events_ibfk_2` FOREIGN KEY (`tenant_id`, `actor_id`) REFERENCES `actors` (`tenant_id`, `id`),
  CONSTRAINT `support_ticket_events_ibfk_3` FOREIGN KEY (`tenant_id`, `assignee_id`) REFERENCES `actors` (`tenant_id`, `id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

CREATE TABLE `ticket_sla_policies` (
  `tenant_id` bigint NOT NULL,
  `queue_key` bigint NOT NULL,
  `resolution_minutes` int NOT NULL,
  `first_response_minutes` int NOT NULL DEFAULT '0',
  `business_hours` json DEFAULT NULL,
  `escalate_overdue` tinyint(1) NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`queue_key`),
  CONSTRAINT `ticket_sla_policies_ibfk_1` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `ticket_sla_policies_chk_1` CHECK ((`resolution_minutes` between 0 and 43200)),
  CONSTRAINT `ticket_sla_policies_chk_2` CHECK ((`first_response_minutes` between 0 and 43200))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS `ticket_sla_policies`;
DROP TABLE IF EXISTS `support_ticket_events`;
DROP TABLE IF EXISTS `support_tickets`;
DROP TABLE IF EXISTS `support_queue_members`;
DROP TABLE IF EXISTS `staff_invitations`;
DROP TABLE IF EXISTS `staff_identities`;
DROP TABLE IF EXISTS `staff_accounts`;
DROP TABLE IF EXISTS `setup_codes`;
DROP TABLE IF EXISTS `session_handoffs`;
DROP TABLE IF EXISTS `runtime_settings`;
DROP TABLE IF EXISTS `runtime_setting_changes`;
DROP TABLE IF EXISTS `retention_runs`;
DROP TABLE IF EXISTS `requester_identities`;
DROP TABLE IF EXISTS `request_limits`;
DROP TABLE IF EXISTS `realtime_outbox`;
DROP TABLE IF EXISTS `queue_policies`;
DROP TABLE IF EXISTS `push_outbox`;
DROP TABLE IF EXISTS `push_devices`;
DROP TABLE IF EXISTS `platform_assertions`;
DROP TABLE IF EXISTS `outbound_email_messages`;
DROP TABLE IF EXISTS `object_deletions`;
DROP TABLE IF EXISTS `knowledge_articles`;
DROP TABLE IF EXISTS `inbound_email_messages`;
DROP TABLE IF EXISTS `email_conversations`;
DROP TABLE IF EXISTS `conversation_transfers`;
DROP TABLE IF EXISTS `conversation_reads`;
DROP TABLE IF EXISTS `conversation_contexts`;
DROP TABLE IF EXISTS `conversation_contacts`;
DROP TABLE IF EXISTS `conversation_attachments`;
DROP TABLE IF EXISTS `messages`;
DROP TABLE IF EXISTS `conversation_archives`;
DROP TABLE IF EXISTS `calls`;
DROP TABLE IF EXISTS `conversations`;
DROP TABLE IF EXISTS `agent_shifts`;
DROP TABLE IF EXISTS `agent_presence`;
DROP TABLE IF EXISTS `chat_sessions`;
DROP TABLE IF EXISTS `support_queues`;
DROP TABLE IF EXISTS `actors`;
DROP TABLE IF EXISTS `tenants`;
