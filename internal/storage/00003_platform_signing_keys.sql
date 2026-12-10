-- +goose Up
-- IM's own signing key for calls to the platform's product catalog
-- (docs/product-catalog.md). Only adds a table: older binaries ignore it.

CREATE TABLE `platform_signing_keys` (
  `kid` varchar(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,
  `public_key` varbinary(32) NOT NULL,
  `private_key` json NOT NULL,
  `active` tinyint DEFAULT NULL,
  `created_at` datetime(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
  `created_by` bigint NOT NULL DEFAULT '0',
  PRIMARY KEY (`kid`),
  UNIQUE KEY `platform_signing_key_active` (`active`),
  CONSTRAINT `platform_signing_key_active_flag` CHECK ((`active` is null) or (`active` = 1))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci;

-- +goose Down
DROP TABLE IF EXISTS `platform_signing_keys`;
