# Gateway Entrypoint (`cmd/gateway`)

- **Contents:** Main executable entrypoint (`main.go`), CLI flag parsing, dependency wiring, and graceful shutdown handling.
- **Trust Level:** **Trusted (High).** Runs at the network edge with access to environment secrets, Redis credentials, and rule configurations.
