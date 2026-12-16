# Gateway Core Engine (`internal/`)

- **Contents:** Reverse proxy handler, JWT/session claim extraction, BOLA & credential-stuffing detectors, hot-reloadable rule engine, Redis state store, and structured security logger.
- **Trust Level:** **Trusted (Critical Enforcement Boundary).** Protected by Go's compiler-enforced `internal/` visibility rule; processes untrusted external HTTP inputs and enforces security decisions.
