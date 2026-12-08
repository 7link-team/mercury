# Engineering and release standards

[简体中文](engineering.zh-CN.md)

Mercury is an independent support service. Its scope includes tenant identity, queues, conversations, messages, tickets, email, mobile push, voice, reporting, and multi-replica operation. The commerce application owns orders, payments, refunds, and transaction disputes. Platform IAM, OIDC issuance, AI, and personal messaging bridges are outside this service.

## Architecture

- `cmd/7link-im` and `internal/httpserver` assemble the application, expose checks and OpenAPI, and coordinate shutdown.
- `internal/support` owns business rules, including authentication, routing, ticket lifecycles, and delivery tasks.
- `internal/storage` contains MySQL migrations and storage adapters. Run migrations as a separate release step.
- `internal/realtime` embeds Centrifuge and uses the Redis broker across Go replicas. Transactional delivery records support retry and recovery.
- `internal/rtc` defines the server-side media provider contract. APNs, FCM, email, and private S3-compatible object storage integrate through their respective boundaries.
- `web`, `android`, `ios`, and `desktop` contain the client SDKs and demos. Desktop uses Electron and shares the TypeScript SDK.

The foundation follows the applicable conventions from 7link-platform and uses Huma, Goose, the MySQL driver, and Centrifuge. Check `go.mod` for pinned versions. Production uses RDS MySQL and Redis Cluster with a shared schema and a distinct Redis key prefix per environment. [Platform engineering documentation](https://github.com/7link-team/7link-platform/blob/7e5fd48a57a21e4204361e4dbb90b8049c6fd1f1/docs/development.md)

## Testing and coverage

| Module | Target | Required behavior |
|---|---:|---|
| Identity, authorization, conversations, and agent lifecycles | 95% | Role and resource boundaries, concurrent claims, revocation, expiry |
| Messages, idempotency, transactions, and recovery | 90% | Retry, duplication, ordering, stale leases, crash recovery |
| Tickets, SLAs, routing rules, schedules, and reporting | 90% | Time zones, concurrent editing, reopening, timing, permissions |
| Realtime, call states, and notification delivery | 90% | Reconnect, competing acceptances, stale events, provider failures |
| Handwritten HTTP, SDK, and provider adapter code | 85%, or 90% for critical parsing and retries | Error mapping, cross-tenant checks, compatibility, cancellation, permissions |
| Entry points, generated code, and thin driver bindings | Smoke, contract, or integration checks | Startup, shutdown, adapter mapping, generated output |

Go coverage measures statements. Client coverage uses the corresponding tool metrics. CI enforces a 90% gate on the Go HTTP foundation. Use real MySQL and Redis for migration, transactional delivery, cross-replica, and recovery tests. Assert visible responses and relevant data changes for error cases. Test third-party failures with controlled substitutes, and verify delivery with actual provider accounts before production acceptance.

For each release, record the exact revision, build outputs, test environment, load profile, and outstanding checks. Verify Web/H5, Android, iOS, and desktop examples. Record device and signing dependencies where applicable.
