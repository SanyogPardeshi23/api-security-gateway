# Architecture Decisions

Short decision records for choices that shape the gateway. Each one says what we decided, why, and what it costs us.

## ADR-001: Redis outage behavior is set per rule, not globally

**Status:** Accepted (2026-12-16)

**Context.** `.env.example` had a single `FAILURE_MODE=fail-open` switch. But the two detectors fail in different ways:

- **Credential stuffing** guards `POST /login`. If we fail closed, a Redis outage blocks every login, so whoever can knock Redis over can lock out every user. If we fail open, stuffing goes undetected for as long as the outage lasts.
- **BOLA** guards every authenticated object request. If we fail closed, a Redis outage becomes a full API outage. If we fail open, people can enumerate objects undetected for as long as the outage lasts.

**Decision.**

1. Each rule in `configs/rules.yaml` has an `on_state_store_error: open | closed` field. The `FAILURE_MODE` environment variable is removed.
2. Default for credential-stuffing rules: `open`, with an in-process fallback limiter. A small per-instance, per-IP and per-username token bucket kicks in while Redis is down. It can't see distributed attacks, but it stops the crude ones.
3. Default for BOLA rules: `open`. A route marked sensitive (for example writes, or `/admin/*`) can override this to `closed`.
4. Every request decided in degraded mode logs a `state_store_unavailable` security event, so Wazuh alerts on the outage itself.

**Why.** The gateway is a detection layer in front of the backend, not the source of truth for authorization. Taking the whole API down because a detection cache is gone is the bigger risk for most routes. Making it per rule keeps the trade-off explicit wherever it matters.

**Consequences / residual risk.** An attacker who can make Redis unreachable weakens detection. Mitigations: Redis is never exposed outside the internal network, it requires authentication, the fallback limiter is active, and the outage itself raises an alert. This risk goes into `THREAT_MODEL.md`.

## ADR-002: Asymmetric JWT signing; the gateway can verify but not mint

**Status:** Accepted (2026-12-16)

**Context.** `.env.example` had one `JWT_SECRET` that both the demo API and the gateway would use. With HS256, anyone who can *verify* a token can also *sign* one. A gateway compromise, or a leak of its environment, would let an attacker forge a token for any user. That would bypass the BOLA detection we're building, because the forged token carries the victim's own identity.

**Decision.**

1. The demo API is the only token issuer. It signs with an asymmetric key (EdDSA/Ed25519, or RS256 if library support is a problem).
2. The gateway gets only the public key (`JWT_PUBLIC_KEY_PATH`) and accepts only that one algorithm. It rejects `alg: none` and any other algorithm, and it checks `exp`, `iss` and `aud`.
3. Keys for local development are generated at setup and gitignored. Only `.env.example` placeholders are committed.

**Why.** Least privilege: the gateway only needs to read identity, never to create it. It also shuts out algorithm-confusion attacks, because the verifier pins exactly one algorithm.

**Consequences.** Slightly more setup (generating a key pair) and slightly slower verification than HMAC, which doesn't matter at our scale. Key rotation will need a `kid` header later.

## ADR-003: Squash-merge pull requests into `main`

**Status:** Accepted (2026-12-16)

**Decision.** Every PR is squash-merged. The PR title must be a valid Conventional Commit, because it becomes the single commit on `main`. Branches are deleted after merge.

**Why.** History on `main` stays linear: one reviewed change per commit, easy to `git revert` and `git bisect`. Work-in-progress commits on a feature branch (typos, fix-ups, a wrong commit type) never reach `main`, so they don't need history rewrites.

**Consequences.** Per-commit detail inside a PR is lost on `main`, though it stays in the PR on GitHub. If a PR mixes unrelated changes, it should be split into separate PRs, not merged with a merge commit.
