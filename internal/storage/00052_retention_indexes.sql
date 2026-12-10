-- +goose Up
-- Clearing visitor IP addresses reads only rows that still hold one. Cleared
-- rows leave the (1, created_at) range, so a round with nothing to clear reads
-- no rows instead of every older context. The virtual column is computed, not
-- stored, and is invisible to SELECT *. conversation_context_created stays for
-- replicas of the previous release until the next one drops it.
ALTER TABLE conversation_contexts
    ADD COLUMN client_ip_held TINYINT AS (client_ip IS NOT NULL) VIRTUAL INVISIBLE,
    ALGORITHM=INSTANT;
ALTER TABLE conversation_contexts ADD KEY conversation_context_ip (client_ip_held, created_at), ALGORITHM=INPLACE, LOCK=NONE;

-- +goose Down
ALTER TABLE conversation_contexts DROP INDEX conversation_context_ip;
ALTER TABLE conversation_contexts DROP COLUMN client_ip_held;
