# ADR 0001: Topology and language split

**Status:** Accepted (Wave 0A). **Source:** docs/architecture.md §1.

## Context

Symbios needs a world that keeps running with no browser and no model. Cognition is slow, costly and fallible. The observer is a 3D browser application.

## Decision

- **Go runtime (`cmd/runtime`)** is the only authority. It owns world state, needs, action acceptance, durable events and their persistence. It is the composition root.
  - `internal/world` is pure: no network, database, AI, wall clock or OS. `internal/world/deps_test.go` enforces this.
- **The mind (`cmd/mind`, `internal/mind`)** is a Go program of its own. It connects to the runtime with its creature's key, sees, hears and asks to act. It never writes world state and cannot read the world's database. The world runs the same without it.
- **Observer (`apps/web`)** is read-only. It renders authoritative snapshots, deltas and events and simulates nothing.
- Each process boundary carries generated, validated contracts (ADR 0002). Validation runs on both sides of every hop.

```
browser ──HTTP/WS──▶ Go runtime ◀──WS── mind ──▶ OpenAI
                         │                │
                     PostgreSQL       PostgreSQL (its own)
```

## Consequences

- Two backend deployables, plus Postgres and an optional MQTT broker. No queue, no service mesh.
- The mind can be slow, down or out of money without stopping a tick. The world never asks it for anything. A body without a mind dozes.
- The world has no thinking part, and the mind no way around the world's rules. A test keeps the mind's imports to the contracts.

## Alternatives

- All-TypeScript (the earlier proposal): superseded by the architecture document.
- Running the mind inside the runtime: a crash of the mind would stop the world.
- A TypeScript mind that Go calls was the first decision, because Go had no official OpenAI library. It has one now, and the mind calls the world instead ([ADR 0028](0028-a-mind-outside-the-world.md), 23 December 2026).

## Decided (operator, 2026-12-07): host

The runtime, mind and Postgres run 24/7 on a dedicated **MacBook Pro M2** (Apple Silicon, darwin/arm64; not the development machine), reachable on the LAN only (ADR 0009). Consequences for Wave 2 (integration):

- **Sleep:** a sleeping Mac stops the tick loop. The world then resumes where it stopped and does not catch up (ADR 0004), so the host must not sleep. **Sleep is already disabled on the host** (operator, 2026-12-07). Wave 2 should keep it on power and add a health check that alerts if ticks stall.
- **Supervision:** launchd `LaunchAgents` (or `LaunchDaemons`) for runtime, mind and Postgres, with restart on crash. On restart the runtime resumes from its last checkpoint (1B), and the single-writer lock prevents duplicates.
- **Postgres:** run it natively (Homebrew `postgresql@18`) rather than in Docker Desktop, to avoid a VM that must also stay awake. Compose remains for development.
- **LAN bind:** set `SYMBIOS_ADDR` to the LAN interface, which requires `SYMBIOS_ADMIN_TOKEN` (`api.CheckBind`).
- **Determinism:** replay is guaranteed per binary and architecture (ADR 0004). The host and the development machine are both darwin/arm64, so recorded runs from the host replay on the development machine when built with the same toolchain.
- **Backups:** `pg_dump` on a schedule to another disk. Sizing is in 1B's retention decision.

## Open

- The macOS version to target (the host's version becomes the minimum).
