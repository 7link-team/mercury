# Deep acceptance — summary

- Candidate: `1d42d13` on main (later `d3fa99d` is docs only). Baseline: `v0.2.6`. Mode: full.
- Date: 2026-12-10. Reviewers: gates run locally, plus four independent audits (code, SQL/data, API/security, design/end-to-end) whose reports are in `audits/`.
- Every finding listed in `failed/` was checked against the code or reproduced; unconfirmed leads stay in the audit files and `02-gaps.md`.

## Decision

**Fail for `1d42d13` as committed; Pending for main after the fixes.** The S1, all six S2s and all 29 S3s are fixed in later commits (3475956 to 0b87fb4 and the terminology change) and retested: Go suite with MySQL and Redis, vet, format, web types and build, SDK tests 80/80. DEF-022 closed when the migrations were squashed into one baseline before the first release. Release still needs the CI-only checks green (race detector, compose deployment, MySQL TLS script, Redis Cluster, iOS build) and the styling acceptance.

## Findings

| Severity | Confirmed | Fixed in working tree | Open |
|---|---|---|---|
| S0 | 0 | — | 0 |
| S1 | 1 | DEF-002 | 0 |
| S2 | 6 | DEF-001, DEF-003 to DEF-007 | 0 |
| S3 | 29 | 29 | 0 |

## Readiness

| Area | State |
|---|---|
| Build, vet, format | PASS |
| Go suite with MySQL and Redis | PASS after DEF-001 (candidate: FAIL) |
| HTTP coverage gate (90%) | PASS, 96.3% |
| Web SDK tests, types, build | PASS, 80 tests, 97% lines |
| Two-replica cluster test | PASS |
| Android unit tests | PASS |
| Integration as a CI-like limited user | PASS, 75.5% |
| Upgrade from v0.2.6 with data | PASS (SQL audit: 1.05 s, INSTANT, schema equal to fresh install, Down exact); data kept after DEF-002 fix |
| Security probes | No isolation or authorization break |
| Race detector, compose, MySQL TLS script, Redis Cluster, iOS | BLOCKED locally (no cgo, Docker, macOS) — need CI |
| CI run for the candidate | Unknown locally (no `gh`) |

## Also changed in the working tree (user request during the review)

Item 31, automatic replies per organization and language: welcome and no-agent text in Chinese, English and Malay; queue → organization default → system default (runtime settings) → built-in text; conversation language from `context.locale` (user choice, client default, `Accept-Language`, English). Migration 00050, console editor, SDK types, docs and help in 3 locales. Tests: `TestQueueExperienceMySQL` (languages, inheritance, invalid characters), `TestUpgradeKeepsDataMySQL`, browser checks. This is new scope and needs its own acceptance.
