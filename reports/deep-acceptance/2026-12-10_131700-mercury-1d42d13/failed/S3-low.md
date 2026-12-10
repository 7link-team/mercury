# S3 — Low

All fixed after the review except where noted: DEF-010 to DEF-019 in 66d916a (DEF-018 Retry-After also in 8284ef6); DEF-021 to DEF-025 in 9aaa787; DEF-026 to DEF-028 and DEF-031 to DEF-033 in e54e1cf; DEF-020, DEF-029, DEF-030, DEF-037 and DEF-038 in 0b87fb4; DEF-034 to DEF-036 by the terminology change that follows them (interface says organization and customer; merchant appears only as one example or as the requester kind). DEF-022 is closed by the pre-release squash: production was never released, so all migrations became one baseline schema (00001_schema.sql) and 00049 no longer exists. Details in the audit files named in the Source column.

| ID | Finding | Source |
|---|---|---|
| DEF-010 | Disabled-organization check stops 16 levels up; a deeper tree under a disabled root still issues guest sessions at the leaf | code CODE-3 |
| DEF-011 | Platform key URL down for over ~1 h answers 401 "invalid assertion" instead of 503 "keys unavailable" | code CODE-4 |
| DEF-012 | Expired sessions and hand-off codes are never purged; both tables grow without limit | code CODE-5 |
| DEF-013 | Assertion ID marked used before session work; a transient failure turns the platform's retry into 401 | code CODE-6 |
| DEF-014 | A session redeemed from a hand-off code survives logout of the session that created it | security SEC-2 |
| DEF-015 | Visitor context titles accept text-direction characters; context URLs accept user info and fragments (cards and subjects already reject them) | security SEC-3 |
| DEF-016 | `IM_MYSQL_TLS=verify` accepts a DSN with `tls=skip-verify` to a remote host | security SEC-4, `internal/storage/migrate.go:170-176` |
| DEF-017 | Tenant admins can probe which tenant slugs exist (404 unknown vs 403 other) | security SEC-5 |
| DEF-018 | 429 undocumented on bearer operations; per-account 429 has no `Retry-After` | openapi API-1 |
| DEF-019 | Setup `code` optional in the schema and SDK comment, but always required by the server | openapi API-2 |
| DEF-020 | Help architecture diagram still says `supportUrl#requester=token` (3 locales) | openapi API-3 |
| DEF-021 | Upgrading a platform deployment closes anonymous chat for every organization with no upgrade note | openapi API-4 |
| DEF-022 | Migrations set no short lock wait; 00049 does not require the INSTANT path for `messages` | SQL-3 |
| DEF-023 | Non-ASCII search on `GET /v1/console/children` (and the older overview search) returns 500 (error 3988) | SQL-4 |
| DEF-024 | Retention candidate query scans the whole tickets table every 10 minutes | SQL-5 |
| DEF-025 | Remote MySQL without TLS fails to start after upgrade; documented in deployment but not in the upgrade notes | SQL L8 (verified in `requireTLS`) |
| DEF-026 | Start-screen copy: full-width colon in every locale, internal terms ("Tenant", "Account interface language"), three sign-in paths on one screen, bad token reported as "session expired" | design UX-3 |
| DEF-027 | Reload loses the guest's conversation and signs agents out | design UX-4 |
| DEF-028 | Phone: new conversation below the fold; workbench list after ~10 admin controls | design UX-5 |
| DEF-029 | Chart CSS leaks a green dash into the "Online users by role" legend | design UX-6 |
| DEF-030 | Console nits: "1 tenants", raw agent IDs as names, mixed duration formats, misaligned figures | design UX-7 |
| DEF-031 | Workbench has no skip link | design UX-8 |
| DEF-032 | Touch targets under 44 px (theme buttons, range buttons, two workbench summaries) | design UX-9 |
| DEF-033 | Enter adds a new line in the message box; no send shortcut or hint | design UX-10 |
| DEF-034 | Marketplace wording as the default model ("merchants", "Shop organizations", "Merchants" bucket) | design TERM-1 |
| DEF-035 | "tenant" in the interface vs "organization" in help and README; help shows `openGuest(organization)` but the SDK takes `tenant` | design TERM-2 |
| DEF-036 | One requester called guest, customer, visitor, requester and "other participant" | design TERM-3 |
| DEF-037 | "How it works" shows the older tenant-secret flow as the main path | design DOC-1 |
| DEF-038 | English deployment diagram in the Chinese and Malay help | design DOC-2 |
