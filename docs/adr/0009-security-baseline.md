# ADR 0009: Security baseline

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §4, §6 and §8.

## Decision

- **Network exposure:**
  - The runtime binds `127.0.0.1:8080` by default.
  - `api.CheckBind` refuses any non-loopback address, including `:8080` and `0.0.0.0`, unless `SYMBIOS_ADMIN_TOKEN` is set.
  - The mind listens nowhere. It calls the runtime.
  - Compose publishes Postgres on loopback only.
- **Authentication:**
  - Admin endpoints require `Authorization: Bearer <SYMBIOS_ADMIN_TOKEN>`, at least 24 characters. When the variable is unset, admin endpoints return 403.
  - No endpoint takes that token since the ledger moved to the mind (23 December 2026). It is still what an operator sets on purpose before the runtime binds beyond loopback.
  - A creature's mind opens the door to its body with `SYMBIOS_CREATURE_KEY`, at least 24 characters, for that creature alone.
  - Tokens are compared as SHA-256 digests in constant time, so their length does not leak.
  - The mind's database login cannot open the world's database, and the world's cannot open the mind's (`infra/postgres/init.sh`).
  - The observer's read endpoints (`/snapshot`, `/events`, `/healthz`, `/readyz`) are **unauthenticated**. `CheckBind` lets the runtime bind a non-loopback interface once an admin token is set, and the read endpoints are then open on that interface. This is acceptable on a trusted LAN only.
  - A public observer needs redacted projections, rate limits and separate auth. That is deferred and needs an ADR (see Open).
- **Input handling:**
  - Bodies are limited to 64 KiB on the runtime.
  - Server timeouts are set (read-header 5 s, read 15 s, write 30 s, idle 60 s).
  - Every body is contract-validated on receipt and before sending.
  - Responses carry `Cache-Control: no-store`, `nosniff` and `Referrer-Policy: no-referrer`.
  - Panics become a 500 ApiError.
  - No CORS: the observer is served through a same-origin dev proxy (Wave 0B/1E).
- **Secrets:**
  - Secrets come from the environment only; `.env` is gitignored and `.env.example` documents the keys.
  - The OpenAI key lives only in the mind process.
  - Secrets never appear in logs. Provider error bodies are not echoed; only the status is kept.
- **Model output is untrusted.** It is validated against its contract, may name only what the question named, stays a guess until the creature has tried it, and never becomes an action by itself. The world checks every action. World and sensor text is passed to the model as data and never as instructions.
- **Capabilities (ADR placeholder for Wave 3):** `capabilities.CheckPolicy` forbids `physical_actuation`, requires `human_each_use` for `external_network` and `publish`, and requires at least install-time approval for `workshop_compute`. A test enforces this. [ADR 0031](0031-the-creatures-own-computer.md) records the one standing permission that Jérôme gave beside it, for two narrow ways.
- **Explicitly absent in Genesis:** arbitrary code execution on the host, hardware actuation, unrestricted GitHub credentials, public sensitive telemetry. What the creature types runs on a virtual machine that is connected to nothing ([ADR 0031](0031-the-creatures-own-computer.md)).

## Decided (operator, 2026-12-07)

- **The observer is LAN-only for Genesis.** Unauthenticated read endpoints on a LAN bind are acceptable. Admin endpoints stay token-gated.
- Exposure beyond the LAN is a possible future feature. It requires a new ADR covering TLS termination, an auth provider, rate limits and a redaction policy for telemetry and journal, and it must not be enabled by configuration alone.

## Open
- Rotating admin and mind tokens without downtime. A restart is acceptable for Genesis.
