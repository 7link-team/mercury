# Mercury delivery and acceptance

[Chinese delivery history](MEMORY.zh-CN.md)

| ID | Status | Item and evidence |
|---|---|---|
| 1 | Verified locally | Go service with MySQL and Redis. Local integration tests cover support workflows, tenant isolation, double-replica delivery, Redis failover, backup and restore, and private-CA MySQL TLS. |
| 2 | In progress | Raise application coverage. The merged local statement profile recorded 80.8% for the support package after the incoming-call contract tests. |
| 3 | Pending verification | Confirm Linux Compose and Xcode CI results, plus packaged macOS and Linux desktop execution. |
| 4 | Pending verification | Exercise Alibaba Cloud RDS and self-managed Redis Cluster in staging, including failover, point-in-time recovery, and the target load. |
| 5 | Pending verification | Verify real APNs, PushKit, FCM, two-way RTC audio, and email delivery and bounces. |
| 6 | Verified locally | Web and H5, TypeScript SDK, Android SDK and demo, and Windows demo have local builds and test records. iOS SDK and demo sources are in the repository. |
| 7 | Pending verification | English repository documentation uses locale suffixes for translations. GitHub About needs authenticated repository settings access. |
| 8 | Pending verification | GitHub tag v0.1.0 points to f35ae0d. Verify the Actions run, GitHub Release assets, and both GHCR manifests with authenticated access. Main also runs the MySQL backup and restore rehearsal and publishes its report as a workflow artifact. |

Production uses one replicated Go service with embedded Centrifuge, RDS MySQL, and self-managed Redis Cluster. Commerce functionality and personal IM bridges are outside this delivery. NATS was evaluated in isolation.
