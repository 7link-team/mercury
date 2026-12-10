-- +goose Up
-- Quick replies (docs/quick-replies.md) and the product variant a requester
-- asks about. Both changes only add: older binaries ignore the new columns.

ALTER TABLE `conversation_contexts`
  ADD COLUMN `item_variant_id` varchar(128) DEFAULT NULL,
  ADD COLUMN `item_variant` varchar(120) DEFAULT NULL;

CREATE TABLE `quick_replies` (
  `tenant_id` bigint NOT NULL,
  `id` bigint NOT NULL,
  `owner_id` bigint NOT NULL DEFAULT '0',
  `title` varchar(80) NOT NULL,
  `shortcut` varchar(32) DEFAULT NULL,
  `texts` json NOT NULL,
  `queue_id` bigint DEFAULT NULL,
  `item_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `variant_id` varchar(128) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin DEFAULT NULL,
  `external_key` varchar(128) CHARACTER SET ascii COLLATE ascii_bin DEFAULT NULL,
  `revision` bigint NOT NULL DEFAULT '1',
  `use_count` int unsigned NOT NULL DEFAULT '0',
  `last_used_at` datetime(6) DEFAULT NULL,
  `last_used_by` bigint NOT NULL DEFAULT '0',
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  `updated_at` datetime(6) DEFAULT NULL,
  `updated_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`tenant_id`,`id`),
  UNIQUE KEY `quick_reply_shortcut` (`tenant_id`,`owner_id`,`shortcut`),
  UNIQUE KEY `quick_reply_external_key` (`tenant_id`,`external_key`),
  KEY `quick_reply_owner` (`tenant_id`,`owner_id`,`use_count`),
  KEY `quick_reply_queue` (`tenant_id`,`queue_id`),
  KEY `quick_reply_item` (`tenant_id`,`item_id`,`variant_id`),
  CONSTRAINT `quick_reply_tenant` FOREIGN KEY (`tenant_id`) REFERENCES `tenants` (`id`),
  CONSTRAINT `quick_reply_queue` FOREIGN KEY (`tenant_id`, `queue_id`) REFERENCES `support_queues` (`tenant_id`, `id`),
  CONSTRAINT `quick_reply_one_scope` CHECK ((`queue_id` is null) or (`item_id` is null)),
  CONSTRAINT `quick_reply_variant_needs_item` CHECK ((`variant_id` is null) or (`item_id` is not null)),
  CONSTRAINT `quick_reply_synced_shared` CHECK ((`external_key` is null) or (`owner_id` = 0))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS `quick_replies`;
ALTER TABLE `conversation_contexts`
  DROP COLUMN `item_variant`,
  DROP COLUMN `item_variant_id`;
