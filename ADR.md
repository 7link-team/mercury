# Architecture decisions

## ADR-1 Built-in multi-channel notification module (2026-12-14)

- **Decision:** move push into a new package `internal/notify` inside the server process, extend it to SMS and email, and expose it to business systems through signed platform assertions. Devices belong to actors, once per organization. Several apps each have their own APNs and FCM credentials in `IM_PUSH_CONFIG`. Every send, delivery, provider attempt and configuration change is recorded. Design: `docs/notifications.md`.
- **Reason:** the user asked for one place that holds APNs and Firebase credentials for the whole system and that other business APIs can call, with SMS, email, records and audit.
- **Alternatives considered:** a separate notification service (rejected: another deployable and network hop, while the single image with a MySQL outbox already gives distribution and failover); keeping devices bound to IM sessions (rejected: business pushes must reach users whose IM session expired); keeping both old and new device tables in use (rejected: two registries of the same tokens).
- **Tradeoffs:** the module shares the server's database and replicas; the old `push_devices` and `push_outbox` tables stay for one release for rolling upgrades.
- **Scope:** phases P1–P4 in `docs/notifications.md`.
- **Status:** accepted; P1–P4 implemented locally.

## ADR-2 Notification channels: inbox and WhatsApp built in, SMS routed by dialing prefix (2026-12-14)

- **Decision:** build the in-app inbox and WhatsApp (template messages through the Cloud API) into the notification module next to SMS and email. SMS providers sit behind one `Sender` interface and are chosen by the longest matching dialing prefix in `IM_PUSH_CONFIG`; Aliyun SMS and OneWaySMS ship first. Fallback runs per person in ordered steps.
- **Reason:** the user wants every country eventually, with many providers, and left the inbox and WhatsApp to the implementer. The inbox makes best-effort push dependable and reuses records, preferences and retention; WhatsApp templates have the same shape as SMS.
- **Alternatives considered:** leaving the inbox to each business (rejected: every business would rebuild the same list, read state and retention); WhatsApp conversations and replies (rejected: that is a support channel, not a notification); routing by ISO country (rejected: needs a numbering-plan table, while dialing prefixes express the same routes in configuration).
- **Tradeoffs:** WhatsApp needs Meta business verification and approved templates before it can be used; OneWaySMS report codes follow v3 and need confirming on the live account.
- **Status:** accepted; implemented locally.

## ADR-3 Provider configuration in the console, applied without restart (2026-12-14)

- **Decision:** the platform operator configures every provider in the console: push apps (APNs, FCM), SMS providers and routes, the email gateway, WhatsApp, inbound and outbound mail, S3 object storage and calls. Values are stored in MySQL, secrets sealed with `IM_SETTINGS_KEY` (AES-256-GCM, as runtime settings already are), every change audited, and applied on every replica without a restart. Existing variables and files (`IM_PUSH_CONFIG`, `IM_MAIL_CONFIG`, `IM_S3_*`, `IM_RTC_CONFIG`, …) keep working as each item's starting value; a console edit overrides them and Reset returns to them, the rule runtime settings already follow; `IM_CONSOLE_LOCK` keeps chosen kinds read-only. Platform JWKS and catalog URLs stay in the environment. Each stored file records which storage holds it, so switching S3 sends new uploads to the new storage while old files stay readable from the old one. Only bootstrap stays outside: database, Redis, `IM_SETTINGS_KEY`, listen addresses.
- **Reason:** the user wants SMS, email, push, S3 and the rest configured on the web instead of editing files and restarting each time (2026-12-14).
- **Alternatives considered:** per-organization provider accounts (deferred; the tables leave room for it); importing the variables once and dropping them (rejected: breaks existing deployments and their secret management); copying every file to the new storage on a switch (rejected: slow and risky for large stores).
- **Tradeoffs:** secrets live in the database, so `IM_SETTINGS_KEY` becomes required for any console-configured secret; replicas apply a change within a short poll interval rather than at once.
- **Status:** accepted; design in `docs/provider-config.md` ; D1–D8 confirmed 2026-12-14.
