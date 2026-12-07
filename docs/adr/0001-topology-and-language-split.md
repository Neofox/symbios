# ADR 0001: Topology and language split

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §1.

## Context

Symbios needs a world that keeps running with no browser and no model. Cognition is slow, costly and fallible. The observer is a 3D browser application.

## Decision

- **Go runtime (`cmd/runtime`)** is the only authority. It owns world state, needs, action acceptance, durable events, the usage ledger and persistence. It is the composition root.
  - `internal/world` is pure: no network, database, AI, wall clock or OS. `internal/world/deps_test.go` enforces this.
- **TypeScript mind (`apps/mind`)** turns a `DecisionRequest` into a `DecisionResult` (a proposal or a failure). It never writes world state. It holds no database credentials and no world mutation API. Go calls it over HTTP with a shared bearer token.
- **Observer (`apps/web`)** is read-only. It renders authoritative snapshots, deltas and events and simulates nothing.
- Each process boundary carries generated, validated contracts (ADR 0002). Validation runs on both sides of every hop.

```
browser ──HTTP/WS──▶ Go runtime ──HTTP──▶ mind ──▶ OpenAI Responses
                         │
                         └──▶ PostgreSQL
```

## Consequences

- Two backend deployables, plus Postgres and an optional MQTT broker. No queue, no service mesh.
- Cognition can be slow, down or out of budget without stopping ticks. The scheduler (Wave 1D) calls the mind from its own goroutine, and `MindClient.Decide` is bounded by the request deadline.
- Intelligence logic lives only in TS; world rules live only in Go. Nothing is duplicated across languages, apart from the deterministic rule fallback, which is a cognition provider.

## Alternatives

- All-TypeScript (the earlier proposal): superseded by the architecture document.
- Running cognition in-process in Go: it would mean either a hand-rolled OpenAI client or an unofficial SDK, and it couples a crash of the cognition code to the world.

## Decided (operator, 2026-12-07): host

The runtime, mind and Postgres run 24/7 on a dedicated MacBook (not the development machine), reachable on the LAN only (ADR 0009). Consequences for Wave 2 (integration):

- **Sleep:** a sleeping Mac stops the tick loop. The world then resumes where it stopped and does not catch up (ADR 0004), so the host must not sleep:
  - keep it on power;
  - `sudo pmset -c sleep 0 disksleep 0`, or run the services under `caffeinate -s`;
  - lid-closed operation needs an external display, or `pmset disablesleep 1`.
- **Supervision:** launchd `LaunchAgents` (or `LaunchDaemons`) for runtime, mind and Postgres, with restart on crash. On restart the runtime resumes from its last checkpoint (1B), and the single-writer lock prevents duplicates.
- **Postgres:** run it natively (Homebrew `postgresql@18`) rather than in Docker Desktop, to avoid a VM that must also stay awake. Compose remains for development.
- **LAN bind:** set `SYMBIOS_ADDR` to the LAN interface, which requires `SYMBIOS_ADMIN_TOKEN` (`api.CheckBind`).
- **Determinism:** replay is guaranteed per binary and architecture (ADR 0004). If the host is Apple Silicon (darwin/arm64, like the development machine), recorded runs replay on the development machine. If it is an Intel Mac, they do not, bit for bit.
- **Backups:** `pg_dump` on a schedule to another disk. Sizing is in 1B's retention decision.

## Open

- Host CPU architecture (see Determinism above) and the macOS version to target.
