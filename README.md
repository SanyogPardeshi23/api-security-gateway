# API Security Gateway

A behavior-aware reverse-proxy API security gateway built in Go that detects application-layer abuse missed by static rate limiters—specifically **Broken Object Level Authorization (BOLA / OWASP API1)** and **Credential Stuffing**. Sitting in front of an upstream API, it tracks per-identity resource access patterns and login velocity in Redis, supports safe rule rollouts via shadow mode and hot-reloaded configuration files, enforces explicit fail-open/fail-closed behavior during state-store outages, and emits structured JSON telemetry for Wazuh SIEM alerting.

## Architecture

```text
                        +------------------------+
                        |    Hot-Reload Rules    |
                        |  (configs/rules.yaml)  |
                        +-----------+------------+
                                    |
                                    v
+----------+  HTTP   +--------------+--------------+  HTTP   +------------------+
|  Client  +-------->+    API Security Gateway     +-------->+  Vulnerable Demo |
| (Benign/ |         |  (Go Reverse Proxy Engine)  |         |       API        |
| Attacker)|<--------+  - BOLA Detection           |<--------+   (Upstream)     |
+----------+         |  - Credential Stuffing      |         +------------------+
                     |  - Shadow / Enforce Mode    |
                     +------+---------------+------+
                            |               |
               State/Counters               | Structured JSON Logs
                            v               v
                     +------------+   +------------+
                     |   Redis    |   |   Wazuh    |
                     | (Ephemeral |   |   (SIEM    |
                     |   State)   |   |  Alerting) |
                     +------------+   +------------+
```
