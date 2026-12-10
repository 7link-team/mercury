# Gaps and decisions needed

## Not verified locally
- Race detector (`-race` needs cgo), `deploy/test-mysql-tls.sh`, `deploy/test-compose.sh`, Redis Cluster promotion, iOS `swift test`, the CI run itself. These run in CI or need Docker/macOS.
- Platform sign-in against a real JWKS endpoint and attachment download headers with real object storage (covered by code reading and MySQL tests only).
- Wait-time estimate in the visitor banner with an agent at full capacity.

## Decisions for the product owner
1. **DEF-003 sign-in lockout.** Options: count only failed attempts per account and let a correct password through below a higher ceiling; or key the per-account counter by account and address, keeping a separate higher account-wide limit. Both are common; the second keeps slow distributed guessing in check.
2. **DEF-021 anonymous visitors closed on upgrade.** Keep closed (safer) and add an upgrade note, or keep v0.2.6 behaviour for existing organizations.
3. **Wording (DEF-034–036).** Choose one term each for organization/tenant and for the person asking for help.

## Unconfirmed leads (from the audits)
Queue job stalls on one failing conversation; retention stalls on archived rows without object storage; long transaction when disabling a large organization tree; guest per-address limits behind carrier NAT; re-parenting race; revocation without organization does nothing; key fetch follows redirects including HTTPS→HTTP; operator backfill never matches on v0.2.6 upgrades; waiting inbox and operator dashboard full scans; requester profiles not covered by retention; `TestPublicRateMySQL` order-dependent.
