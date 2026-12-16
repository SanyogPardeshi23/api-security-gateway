# Detection Rule Configurations (`configs/`)

- **Contents:** Hot-reloadable YAML/JSON rule definitions controlling thresholds, shadow vs. enforce modes, and fail-open/fail-closed behavior.
- **Trust Level:** **Trusted Operator Input (Validated).** Treated as privileged configuration, but schema-validated before reloading in memory so malformed edits cannot crash live traffic.
