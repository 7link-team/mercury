# S1 — High

## DEF-002 Upgrade starts irreversible deletion without any configuration change

- Source: SQL audit SQL-1, reproduced on a v0.2.6 database seeded with 90k conversations and 720k messages.
- Location: `internal/support/archive.go:52` (`DefaultArchivePolicy` retention 24 months, client IP 90 days), `internal/settings/catalog.go:100-103`.
- Behaviour: v0.2.6 kept data forever. After upgrading to 1d42d13 with no configuration change, the first boot deleted 101 conversations closed more than 24 months ago within 1.4 s and cleared every visitor IP older than 90 days. Deletion cannot be undone; the only warning was a line in `docs/deployment.md`.
- Severity: S1. The audit rated it S2 with a release decision and S0 if operators miss the note. Silent, irreversible data loss on upgrade is above S2 in this rubric.
- Status: **Fixed in the working tree, retested PASS.**
  - Migration `00050_replies.sql`: a database that already holds conversations stores 0 for `archive.retention_months` and `archive.client_ip_days` as console values, with a change-history entry "Upgrade: earlier releases kept data forever…". New installations store nothing and use the new defaults.
  - Test `TestUpgradeKeepsDataMySQL` (`internal/storage/upgrade_test.go`) covers a fresh install, an upgrade with data, Down, and a second Up.
  - `docs/deployment.md` and `docs/deployment.zh-CN.md` upgrade notes rewritten.
- Residual: an operator who set `IM_ARCHIVE_RETENTION_MONTHS` in the environment on v0.2.6 now has the console value 0 taking precedence; retention stays off (safe direction) until they set it in the console. Documented in the change-history reason.
