# Passed

- Build, vet, format; Go suite with MySQL and Redis (after DEF-001); HTTP coverage 96.3%; Web SDK 80/80 at 97% lines; two-replica cluster; Android 10; limited-user integration 75.5%.
- Upgrade v0.2.6 → candidate on 90k conversations / 720k messages: 1.05 s, `messages` ALTER INSTANT, schema equal to a fresh install, Down restores v0.2.6 exactly; inbox, history, send, card send/replay/conflict work after upgrade.
- Uniqueness under concurrency: hand-off codes, single operator, assertion replay, message request keys.
- Tenant isolation and role checks on every probed endpoint; realtime channel authorization; logout closes WebSockets; spoofed `X-Forwarded-For` ignored; CSP hash matches the three pages; no `innerHTML` with user data.
- OpenAPI: no drift, 82 operations, unique operationIds, nothing removed since v0.2.6 (one documented break: `#requester=` links).
- Browser: guest → agent → attachment → close; leave-message in Malay at 390 px; product card both sides; console admin/operator/no-access; zero message chart; help one article per entry with working old anchors; no horizontal scroll at 390/900/1440 in both themes; visible focus.
- `govulncheck`: nothing reachable. `npm audit`: desktop clean, web 2 low (mermaid/katex).
