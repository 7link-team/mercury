# Mercury delivery and acceptance

[Chinese delivery history](MEMORY.zh-CN.md)

| ID | Status | Item and evidence |
|---|---|---|
| 1 | Verified locally | Go service with MySQL and Redis. Local integration tests cover support workflows, tenant isolation, double-replica delivery, Redis failover, backup and restore, and private-CA MySQL TLS. |
| 2 | In progress | Raise application coverage. The merged local statement profile recorded 80.8% for the support package after the incoming-call contract tests. |
| 3 | Verified in CI | Actions run 48069804560 for v0.2.4 (673e9f4) passed Compose deployment, MySQL migrations, Android emulator acceptance, packaged Windows, macOS (arm64 and x64), and Linux desktop smoke tests, and the iOS Simulator demo smoke test after the simulator step timeout was raised to 18 minutes. |
| 4 | Deferred | User decision 2026-12-09: accept on local MySQL 8.4.8 and local Redis 8.12; Alibaba Cloud RDS and Redis Cluster staging drills (failover, point-in-time recovery, target load) are deferred. Go integration tests passed locally against MySQL, Redis, and RustFS S3 for v0.2.5. Local stack starts with `.demo/start-all.sh` (not in git). |
| 5 | Pending verification | Verify real APNs, PushKit, FCM, two-way RTC audio, and email delivery and bounces. |
| 6 | Verified locally | Web and H5, TypeScript SDK, Android SDK and demo, and Windows demo have local builds and test records. iOS SDK and demo sources are in the repository. |
| 7 | Pending verification | English repository documentation uses locale suffixes for translations. GitHub About needs authenticated repository settings access. |
| 8 | Released | GitHub Release v0.2.4 published with 15 assets, including SHA256SUMS, desktop archives, Android, iOS Simulator, Web, and SDK packages. Both GHCR images (api, gateway) were published and verified by run 48069804560. |
| 9 | Released | Attachment preview, committed in 160639f. The Web client previews images, plays audio and video, and previews PDF by file extension. The server also accepts MP3, WAV and AAC voice notes. Released in v0.2.5 (run 48094753373). Mobile SDKs still lack attachments. |
| 10 | Released | B2B2C requester roles. Agents see requester kind, shop and display name. Linked merchant agents open platform support from their workbench through `merchant_tenants`. Queue-bound sessions offer only their queue. Migration 40 adds the profile columns. Released in v0.2.5 (bc53c25, run 48094753373 passed, GitHub Release with 15 assets). Pending: mobile SDK support for platform contact. |
| 11 | Pending verification | Visitor context and tenant label (2026-12-09, local commit, not pushed). Agents see IP, GeoIP location, device, login state, verified attributes, channel, app, page, referrer, language, time zone and item. Guest form no longer defaults to tenant `demo`; the workbench shows the tenant name. Evidence: Go tests with MySQL, Redis, S3 and GeoIP passed; SDK 60 tests; B2B2C browser test passed. Next: user acceptance, then push and release. Mobile SDKs do not report context yet. |

Production uses one replicated Go service with embedded Centrifuge, RDS MySQL, and self-managed Redis Cluster. Commerce functionality and personal IM bridges are outside this delivery. NATS was evaluated in isolation.
