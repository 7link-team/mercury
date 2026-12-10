# Regression scope for the fixes

| Change | Retest |
|---|---|
| Migration 00050 (replies column, upgrade keeps retention off) | Fresh install, upgrade with data, Down, second Up (`TestUpgradeKeepsDataMySQL`); full suite on a migrated DB; CI `CheckSchema` |
| Queue policy inheritance (default row now covers fields a queue leaves empty) | `TestQueueExperienceMySQL`; console queue page; welcome, offer and abandon timers per queue |
| Automatic replies per language, settings `queue.welcome.*` / `queue.offline.*` | `TestQueueExperienceMySQL`; console runtime settings page; env parsing |
| Visitor page language and `context.locale` | Browser: en, zh, ms; reload keeps the picked language; workbench labels |
| Overview waiting count | `TestConsoleMySQL` quiet tenant; overview page alarms |
| `openapi_test.go` link | `TestOpenAPIConventions`, `TestPublishedOpenAPI` (openapi.json regenerated) |

Not touched: authentication, realtime, attachments, archive, platform assertions.
