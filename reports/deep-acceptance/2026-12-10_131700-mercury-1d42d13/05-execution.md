# Execution log

| Step | Command / method | Result | Evidence |
|---|---|---|---|
| G1 | `go vet ./...`, `go build ./...`, `gofmt -l` | PASS | evidence/G1-vet-build.txt |
| G2 | `go test -count=1 ./...` with MySQL 8.4 and Redis | FAIL on candidate (DEF-001), PASS after fix | evidence/G2-go-test.txt |
| G3 | `go test` without DB + HTTP coverage gate | PASS 96.3% | evidence/G3-go-test-nodb.txt |
| G4 | binary start without DB, `/livez` `/readyz` | PASS | evidence/G4-health.log |
| G5 | `npm run test:sdk`, `tsc`, `vite build` | PASS 80/80 | evidence/G5-web.txt |
| G6 | `node test/cluster.mjs` (two replicas) | PASS | evidence/G6-cluster.txt |
| G7 | Android unit tests | PASS 10 | evidence/G7-android.txt |
| G8 | integration as limited user, `-p 1` | PASS 75.5% | evidence/G8-integration-limited-user.txt |
| Code audit | reading + probes on a clean export | 6 findings | audits/code.md |
| SQL audit | seeded v0.2.6 DB, upgrade, lock and scan probes | 5 findings, 8 leads | audits/sql.md |
| API/security audit | operation inventory, black-box probes, govulncheck, npm audit | 9 findings | audits/openapi.md, audits/security.md, evidence/api-security/ |
| Design/E2E audit | browser runs at 390/900/1440, light and dark, 3 locales | 3 S2, many S3 | audits/design-e2e.md, evidence/ui/ (55 screenshots) |
| Retest after fixes | full Go suite with MySQL and Redis (`-p 1`), `TestUpgradeKeepsDataMySQL`, `TestQueueExperienceMySQL`, console overview check (red before, green after), SDK 80/80, build, browser checks of console replies editor and visitor language | PASS | .demo/replies-editor.png, .demo/visitor-english.png |
