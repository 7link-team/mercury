# Realtime controls

[简体中文](realtime-controls.zh-CN.md)

These controls build on the MIT-licensed centrifuge library that Mercury embeds. They cover the Centrifugo PRO features that apply to Mercury's server-side subscriptions. They are an independent implementation and use no PRO code.

## Scope

- **Immediate disconnect.** These operations write a disconnect entry to the MySQL realtime outbox in the same transaction that removes the credentials:
  - logout closes the connections that use the logged-out token, on every replica;
  - disabling a staff member and revoking a requester close every connection of that user.
  - Clients get code 3503 ("force disconnect") and do not reconnect with the same token.
- **Online status.** Each connection joins Redis presence on its own user channel.
  - The visitor panel shows whether the requester is online now and when they were last seen.
  - `actors.last_seen_at` is set when a user connects and when they disconnect.
- **Limits.**
  - At most `IM_REALTIME_MAX_USER_CONNECTIONS` connections per user across replicas (default 20, code 3504).
  - Each connection may send `IM_REALTIME_COMMAND_RATE` protocol commands per second (default 10) with a burst of `IM_REALTIME_COMMAND_BURST` (default 40, code 3013).
  - Each client address may open `IM_REALTIME_HANDSHAKES_PER_MINUTE` WebSocket handshakes per replica (default 60). Beyond that it gets HTTP 429 with `Retry-After: 60`. Client addresses honor `IM_TRUSTED_PROXY_CIDRS`.
  - Client RPC calls are refused.
- **Cross-replica connection query.** `GET /v1/realtime/users` (tenant admins) asks every replica through a centrifuge survey and returns:
  - the tenant's connection count;
  - each replica's connections and users;
  - up to 500 users, most connections first, with role, login or requester profile.
- **Metrics.**
  - `im_websocket_limited_total` and `im_websocket_disconnects_total{code}` are always exported.
  - `im_websocket_tenant_connections{tenant}` is exported when `IM_METRICS_TENANT_LABELS=on`. It covers the 100 largest tenants on the replica; the rest are summed as `other`.
- **Excluded.** Channel history and recovery, delta compression, client-side subscriptions, a PRO-style admin UI, push notifications (Mercury already sends APNs and FCM), and connection tracing.

## Review dimensions

| Dimension | Decision |
|---|---|
| Evidence | centrifuge v0.40.1 source: `Node.Disconnect` publishes a control command to every node, `Node.Notify` and `Node.Survey` include the local node, `OnCommandRead` can refuse a command, and the Redis presence manager has a TTL. Revocation points: `logout`, `disableStaff`, and `revokeRequesterSessions`. |
| Scope | See Scope. |
| Rollout | On whenever Redis is configured. Defaults are generous enough for existing clients. Without Redis there is no realtime, so no presence, and `/v1/realtime/users` returns 503. |
| Workflow | Revocation → outbox entry in the same transaction → the dispatcher on any replica closes connections cluster-wide. If the transaction rolls back, nothing is disconnected. If the dispatch fails, the entry stays and is retried. |
| Exceptions | When Redis presence is unavailable, connection limits are not enforced and online status is omitted, so users are not locked out. Replicas that do not answer a survey within 3 seconds are omitted. A survey without a prefix is refused. |
| Audit | Disconnects and limit rejections are counted in metrics. Revocations already leave the session rows deleted. Server logs keep failures. |
| Deletion and retention | `last_seen_at` is overwritten in place. Presence entries expire after 60 seconds without refresh. |
| Access control | Presence is read only through the conversation context (agents who can see the conversation). `/v1/realtime/users` needs a tenant admin and is limited to the caller's tenant by user ID prefix. |
| Calculations | Token bucket: refill at the command rate, up to the burst. Handshakes: a fixed one-minute window per address, with at most 100,000 addresses per window. |
| Modes | Read only for agents and admins. Operators set the limits through the environment. |
| Field dependencies | Presence needs Redis. `last_seen_at` needs a realtime connection. Without one it stays null. |
| State actions | Disconnects cannot be undone; the client signs in again. Online status refreshes when the agent opens the conversation again. |
| Validation | Connections per user 1–1000. Burst 1–10000. Handshakes per minute 1–100000. Command rate 0.1–1000. Tenant label setting: `on` or `off`. |
| Data model | `actors.last_seen_at DATETIME(6) NULL` and `actors.last_seen_by BIGINT NOT NULL DEFAULT 0` (always 0: written by the system). |
| Time audit | `last_seen_at` has `last_seen_by`. |
| Indexes | None. Reads join by primary key. |
| DDL | Migration 43 (`00043_actor_last_seen.sql`) adds the two columns. The down migration drops them. |
| Localization | Status labels: zh-CN 在线状态/在线/离线/最后在线; en-US Status/Online/Offline/last seen; ms-MY Status/Dalam talian/Luar talian/kali terakhir dilihat. Admin online users copy is in all three languages. Relative times use `Intl.RelativeTimeFormat`. |
| Configuration | Environment variables listed in Scope, managed by operators. |
| States | Online unknown (no Redis): the field is omitted. Never connected: no last seen. Offline with last seen: shown as relative time, with the exact time on hover. |
| Core workflow impact | Logout, staff disable, and requester revoke now also write an outbox row. |
| Existing data impact | Migration 43 adds nullable or defaulted columns. Existing users have no last seen until they connect. |
| Provider dependencies | Redis (already required for realtime). |
| Compatibility | Compatible. Clients already reconnect on codes below 3500 and stop on 3503 and 3504. |
| Conflicts | A user with more than 20 open tabs or devices is refused beyond the limit; raise `IM_REALTIME_MAX_USER_CONNECTIONS` if needed. |
| Testability | `internal/realtime` runs two replicas against Redis. It covers: presence across replicas, the per-user limit, the survey, token and user disconnects through the outbox, command flooding, handshake limits, the token bucket, the limiter, and defaults. The HTTP integration test covers outbox entries for logout, disable and revoke, presence and last seen in the context, and online users for admins. The browser test covers the online dot and the admin list. |
| Acceptance traceability | Visitor panel status row and the admin "Online users" section. No Figma designs; both follow the existing panels. |
| Responsive delivery | The status is one row of the visitor panel. The online list is a plain wrapped list inside the staff panel. |
| Precision | A replica that stops without cleanup leaves its users online for up to 60 seconds. Last seen is the latest connect or disconnect, not every action. |
