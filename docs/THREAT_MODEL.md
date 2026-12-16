# Threat Model — API Security Gateway

## 1. Assets
- **Protected Upstream API & Resource Data:** Endpoints and object records served by the upstream service (`demo-api` in local testing), including objects where `demo-api` intentionally leaks data with `200 OK` despite missing object-level authorization.
- **Identity & Authentication Material:** Bearer JWTs/tokens, signing keys used to verify tokens, caller identity claims, and any gateway-injected or client-supplied identity/forwarding headers.
- **Gateway State & Learned Ownership/Rate Data in Redis:** Ephemeral keys, sliding windows, learned object-ownership mappings, failed-auth counters, and cardinality/flood guards stored in Redis (running with an empty password in the local/baseline setup).
- **Security Telemetry & Audit Logs:** Structured JSON events emitted by the gateway and ingested by Wazuh SIEM for detection, alerting, and forensic review.
- **Gateway Configuration & Runtime Secrets:** Hot-reloadable rules (`configs/`), per-rule failure modes (`fail_open` vs. `fail_closed`), shadow/enforce flags, JWT signing key material, and environment settings.

## 2. Trust Boundaries
- **Boundary 1 — Untrusted Client / Attacker to Gateway:** All incoming HTTP traffic, path/query object IDs, login payloads, JWTs, and client-controlled headers (`X-Forwarded-For`, `X-Real-IP`, `X-User-Id`, etc.) are untrusted. Only transport/proxy-verified peer info and cryptographically verified claims may be trusted.
- **Boundary 2 — Gateway to Upstream API (`demo-api`):** The gateway forwards vetted/annotated traffic to `demo-api`. If `demo-api` is reachable directly from external/test clients without traversing the gateway, this boundary is bypassed.
- **Boundary 3 — Gateway to Redis:** State-store boundary holding counters, sets, and learned ownership records. Because Redis uses an empty password in baseline setup and may be unreachable or slow, untrusted input must not cause unbounded key growth or unguarded outages.
- **Boundary 4 — Gateway to Wazuh / Log Sink:** Telemetry boundary for structured JSON logs. High-volume junk traffic or log sink slowdowns must not exhaust disk/memory or drop critical security events without visibility.
- **Boundary 5 — Configuration & Key/Rule Reload Boundary:** Hot-reloadable rules (including per-rule failure modes) and signing-key/auth settings must be validated before taking effect so bad configs do not silently weaken enforcement or break availability.

## 3. Attacker Profiles
- **Horizontal BOLA Enumerator:** Holds a valid user token and iterates/swaps object IDs across endpoints, relying on `demo-api` returning `200 OK` with another user's object rather than `403`/`404`.
- **Distributed Credential Stuffing Operator:** Sends authentication attempts across many distinct source IPs, user-agents, and target accounts at low per-account and per-IP rates to evade single-key counters.
- **Junk / Cardinality Flooder:** Fires randomized, non-existent object IDs or fabricated usernames to bloat Redis keys/memory and flood Wazuh logs with noise.
- **Boundary Bypasser & Header Spoofer:** Connects directly to `demo-api` to skip the gateway, or forges `X-Forwarded-For` / `X-User-Id` headers and invalid/malformed JWTs to spoof identity, origin IP, or bypass checks.

## 4. In-Scope Threats, Detection Signals & Named Tests

### 4.1 Broken Object Level Authorization (BOLA / OWASP API1) with `200` Responses
- **Threat:** An authenticated user accesses object IDs belonging to another user, and `demo-api` responds with `200 OK` instead of `403`/`404`.
- **How the Gateway Learns Ownership:** Because `demo-api` does not enforce ownership and returns `200 OK` on cross-user access, the gateway cannot rely on status codes alone. Instead, the gateway tracks observed object-to-principal associations in Redis with TTLs—recording which authenticated subject (`sub`/user ID) first created or legitimately accessed an object ID (or extracting ownership attributes when present in responses/creation flows) and comparing subsequent accesses to that same object ID by different subjects.
- **Detection Signal:** A subject accesses an object ID already associated in Redis with a different subject, or probes a high number of distinct object IDs on an object endpoint within a sliding window, triggering a BOLA detection event (and blocking/flagging when enforced).
- **Test — `TestBOLA_CrossUserAccessOn200Upstream`:**
  - *Setup:* User A accesses/creates object `101` through the gateway (`200 OK`), establishing ownership/association in Redis; User B then requests object `101` through the gateway and `demo-api` returns `200 OK`.
  - *Assertion:* Gateway emits a BOLA alert/detection log for User B on object `101`, and in enforce mode blocks or flags the cross-user access even though upstream returns `200`.

### 4.2 Distributed Credential Stuffing (Across Many IPs and Accounts)
- **Threat:** Attackers distribute login attempts across many source IPs and many usernames/accounts so per-IP and per-username counters stay below threshold.
- **Detection Signal:** Aggregated auth-failure velocity and distinct-source-to-distinct-account spread over a sliding window on auth endpoints—such as a spike in failed logins across many distinct IPs or many distinct usernames within a short window, anomalous user-agent/header clustering, or a sudden jump in `401`s followed by sporadic successes—triggers a credential-stuffing signal.
- **Test — `TestCredentialStuffing_DistributedIPsAndAccounts`:**
  - *Setup:* Replay simulated login attempts across dozens of distinct source IPs and distinct usernames with low per-IP and per-username request counts.
  - *Assertion:* Distributed stuffing detector fires a credential-stuffing event within the window and applies the configured rule action (log in shadow mode; block/challenge/throttle in enforce mode).

### 4.3 Junk Flooding (Random IDs & Bogus Usernames)
- **Threat:** An attacker sends high volumes of random/non-existent object IDs or random usernames to exhaust Redis memory/keys or flood Wazuh logs.
- **Detection Signal:** High rate of unique/unseen identifiers or repeated misses/failures within a window, bounded in Redis via fixed-size/TTL keys and top-K/hyperloglog/cap guards, plus rate-limited or sampled flood alerts so log volume stays bounded.
- **Test — `TestJunkFlood_BoundedRedisAndLogNoise`:**
  - *Setup:* Send a burst of thousands of random object IDs and random usernames against the gateway while monitoring Redis key count/memory growth and emitted log volume.
  - *Assertion:* Redis key/memory usage stays within configured bounds (via TTLs/caps) and emitted flood/log volume does not grow unboundedly while still recording a flood/rate-limit signal.

### 4.4 Direct Upstream Bypass & Header / JWT Spoofing
- **Threat:** Clients bypass the gateway by calling `demo-api` directly, or spoof `X-Forwarded-For` / identity headers or send invalid/forged JWTs to evade attribution or impersonate users.
- **Detection Signal:**
  - *Header spoofing:* Gateway ignores raw client `X-Forwarded-For` unless coming from a trusted reverse proxy hop, and derives caller identity from the verified JWT/auth layer rather than raw client `X-User-*` headers.
  - *JWT attacks:* Gateway rejects tokens with invalid signatures, expired/not-yet-valid timestamps, wrong issuer/audience, or disallowed/none algorithms (`401`) and logs the auth failure.
  - *Direct bypass:* Network/port isolation prevents external traffic from reaching `demo-api` directly, and traffic checks confirm `demo-api` rejects or isolates unproxied calls.
- **Test — `TestBypassAndSpoofing_RejectsForgedJWTAndSpoofedHeaders`:**
  - *Setup:* Send requests with a forged/expired/`alg:none` JWT, spoofed `X-Forwarded-For` and `X-User-Id` headers, and a direct request attempt against `demo-api`.
  - *Assertion:* Invalid/forged JWTs are rejected (`401`) with identity not taken from spoofed headers, spoofed