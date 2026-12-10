-- +goose Up
-- Indexes that keep long lists bounded when an organization has tens of
-- thousands of agents, shops, quick replies or articles. Only indexes and a
-- generated column change: older binaries keep working.

-- Child organizations page by slug within a parent; this index replaces the
-- one on parent_id alone, which it starts with.
ALTER TABLE `tenants`
  ADD KEY `tenant_parent_slug` (`parent_id`, `slug`),
  DROP KEY `tenant_parent`;

-- The live dashboard counts an organization's enabled agents and their
-- capacity from this index alone. It replaces the one on (tenant_id, role),
-- which it starts with.
ALTER TABLE `actors`
  ADD KEY `actor_enabled_agents` (`tenant_id`, `role`, `enabled`, `capacity`),
  DROP KEY `actor_role`;

-- Quick replies rank by scope (variant, product, queue, organization),
-- personal before shared, use count, title. Each scope and owner is one range
-- of an index already in that order, so a page reads at most a page from each.
ALTER TABLE `quick_replies`
  ADD COLUMN `scope_level` tinyint GENERATED ALWAYS AS (CASE WHEN `variant_id` IS NOT NULL THEN 0 WHEN `item_id` IS NOT NULL THEN 1
    WHEN `queue_id` IS NOT NULL THEN 2 ELSE 3 END) STORED,
  ADD KEY `quick_reply_rank` (`tenant_id`, `owner_id`, `scope_level`, `use_count` DESC, `title`),
  ADD KEY `quick_reply_queue_rank` (`tenant_id`, `queue_id`, `owner_id`, `use_count` DESC, `title`),
  ADD KEY `quick_reply_item_rank` (`tenant_id`, `item_id`, `variant_id`, `owner_id`, `use_count` DESC, `title`),
  DROP KEY `quick_reply_owner`,
  DROP KEY `quick_reply_queue`,
  DROP KEY `quick_reply_item`;

-- Knowledge search uses full-text indexes with the ngram parser for titles
-- and bodies, live and draft. They are built without the stopword list: with
-- it, ngram drops every token containing a stopword such as "a" or "i", so
-- words like "main" or "email" could never be found.
SET SESSION innodb_ft_enable_stopword = OFF;
ALTER TABLE `knowledge_articles` DROP KEY `knowledge_search`;
ALTER TABLE `knowledge_articles` ADD FULLTEXT KEY `knowledge_search` (`live_title`, `live_body`) WITH PARSER ngram;
ALTER TABLE `knowledge_articles` ADD FULLTEXT KEY `knowledge_draft_search` (`draft_title`, `draft_body`) WITH PARSER ngram;
SET SESSION innodb_ft_enable_stopword = DEFAULT;

-- +goose Down
SET SESSION innodb_ft_enable_stopword = ON;
ALTER TABLE `knowledge_articles` DROP KEY `knowledge_draft_search`;
ALTER TABLE `knowledge_articles` DROP KEY `knowledge_search`;
ALTER TABLE `knowledge_articles` ADD FULLTEXT KEY `knowledge_search` (`live_title`, `live_body`) WITH PARSER ngram;
SET SESSION innodb_ft_enable_stopword = DEFAULT;

ALTER TABLE `quick_replies`
  ADD KEY `quick_reply_owner` (`tenant_id`, `owner_id`, `use_count`),
  ADD KEY `quick_reply_queue` (`tenant_id`, `queue_id`),
  ADD KEY `quick_reply_item` (`tenant_id`, `item_id`, `variant_id`),
  DROP KEY `quick_reply_rank`,
  DROP KEY `quick_reply_queue_rank`,
  DROP KEY `quick_reply_item_rank`,
  DROP COLUMN `scope_level`;

ALTER TABLE `actors`
  ADD KEY `actor_role` (`tenant_id`, `role`),
  DROP KEY `actor_enabled_agents`;

ALTER TABLE `tenants`
  ADD KEY `tenant_parent` (`parent_id`),
  DROP KEY `tenant_parent_slug`;
