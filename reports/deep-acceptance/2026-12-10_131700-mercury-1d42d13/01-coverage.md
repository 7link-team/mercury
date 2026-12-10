# Coverage

| AC | Result | How |
|---|---|---|
| AC-01 start, health, stop | PASS | G4 health without DB; demo stack |
| AC-02 upgrade with data | PASS after DEF-002 | SQL audit on seeded v0.2.6 DB; `TestUpgradeKeepsDataMySQL` |
| AC-03 conversation lifecycle | PASS | design audit browser run (guest → agent → attachment → close), G2 |
| AC-04 platform assertions | PASS (code + MySQL tests) | `TestPlatformAssertionsMySQL`; live JWKS not available locally |
| AC-05 hand-off codes | PASS, DEF-014 open | concurrency probe 24 → 1 |
| AC-06 isolation and roles | PASS | black-box probes (security audit) |
| AC-07 abuse limits | FAIL → DEF-003 open | SEC-1 reproduction |
| AC-08 anonymous visitors switch | PASS, DEF-021 open | tests + code |
| AC-09 product card | PASS | browser + archive test |
| AC-10 realtime across replicas | PASS (two replicas); Redis Cluster BLOCKED | G6 |
| AC-11 retention | PASS after DEF-002; DEF-007 open | SQL audit |
| AC-12 console | PASS after DEF-004 | browser + console tests |
| AC-13 help and docs | PASS with S3 doc findings | design audit |
| AC-14 transport and browser security | PASS, DEF-016/025 open; TLS script BLOCKED | code + nginx CSP check |
| AC-15 SDK contracts | Web/Android PASS; iOS BLOCKED | G5, G7 |
| AC-16 OpenAPI | PASS after DEF-001 | no drift, 82 operations |
| AC-17 observability | PASS (unit) | G2 |
| AC-18 container deployment | BLOCKED | no Docker locally |
| AC-19 responsive and a11y | PASS with S3 findings | 390/900/1440, light and dark |
| AC-20 licensing | PASS | PolyForm Noncommercial; npm audit low only |
