# S0 — Critical

None confirmed.

Checked and holding: tenant isolation on every read and write path (black-box probes across guests, agents and tenants), role checks on admin endpoints, realtime channel authorization, one-time hand-off codes (24 concurrent redeems → 1 success), platform assertion replay (16 concurrent → 1 success), migrations 47–49 on a populated v0.2.6 database, Down to the v0.2.6 schema. `govulncheck`: no reachable vulnerabilities.
