# Architecture decisions

## ADR-1 Built-in multi-channel notification module (2026-12-14)

- **Decision:** move push into a new package `internal/notify` inside the server process, extend it to SMS and email, and expose it to business systems through signed platform assertions. Devices belong to actors, once per organization. Several apps each have their own APNs and FCM credentials in `IM_PUSH_CONFIG`. Every send, delivery, provider attempt and configuration change is recorded. Design: `docs/notifications.md`.
- **Reason:** the user asked for one place that holds APNs and Firebase credentials for the whole system and that other business APIs can call, with SMS, email, records and audit.
- **Alternatives considered:** a separate notification service (rejected: another deployable and network hop, while the single image with a MySQL outbox already gives distribution and failover); keeping devices bound to IM sessions (rejected: business pushes must reach users whose IM session expired); keeping both old and new device tables in use (rejected: two registries of the same tokens).
- **Tradeoffs:** the module shares the server's database and replicas; the old `push_devices` and `push_outbox` tables stay for one release for rolling upgrades.
- **Scope:** phases P1–P4 in `docs/notifications.md`; P2 waits on open decisions O1–O6.
- **Status:** accepted; P1 in progress.
