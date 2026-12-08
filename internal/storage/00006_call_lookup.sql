-- +goose NO TRANSACTION
-- +goose Up
ALTER TABLE calls
    ADD KEY call_caller_active (tenant_id, caller_id, state, deadline),
    ADD KEY call_callee_active (tenant_id, callee_id, state, deadline);
