# ADR 0005: Durable events vs transient deltas

**Status:** Accepted (Wave 0A). The Go WebSocket transport landed on 2026-12-09 (block world Plan 3, Task 7b.1). **Source:** docs/architecture.md §3 and §6.

**Code and tests:**

- `packages/contracts/src/stream.ts` (the reference consumer, `StreamTracker`);
- `contracts/v1/{stream-message,client-message,entity-delta,world-event,world-snapshot,event-page}.schema.json`;
- the stream fixtures in `contracts/v1/fixtures/streams/`;
- `internal/runtime` (epoch and revision bookkeeping, event log, stream publication in `stream.go`);
- `internal/api` (`/snapshot`, `/events`, the WebSocket `/stream` in `stream.go`).

## Context

Observers need two different things:

- smooth live motion, which is high-rate, lossy-tolerant and cheap to resync;
- an exact history: semantic events that are never lost or duplicated and survive restarts.

Conflating the two either makes poses durable, which is expensive, or makes history lossy, which is wrong.

## Decision: three cursors

| Cursor | Scope | Meaning |
| - | - | - |
| `epoch` (`ep_…`) | One runtime process lifetime | Random at boot. Every transient cursor is meaningful only within one epoch. |
| `revision` | Within an epoch | Version of the observer-visible projection. A `WorldSnapshot` is at revision R. An `EntityDelta` moves `baseRevision` → `revision`. The runtime bumps it on every tick and on every out-of-tick visible change, such as pause or resume. It is not durable. |
| `seq` / `eventCursor` | Per world, forever | Gapless durable sequence assigned at commit. `eventCursor` on snapshots and heartbeats is the last seq reflected in that state. |

`tick` is simulation time. It is also the revision of an `Observation` given to cognition (`ActionCommand.observedTick`).

## Rules

1. **Snapshots** carry `epoch`, `revision`, `tick` and `eventCursor`. They come from HTTP `GET /v1/worlds/{id}/snapshot`, and as the stream's first state after `hello`.
2. **Deltas** apply only when `delta.epoch == epoch` and `delta.baseRevision == revision`.
   - A delta whose `revision` is not newer than the current one is a duplicate; ignore it.
   - Any other mismatch is a gap: resync with a fresh snapshot.
   - Apply a delta's parts in order: upserts (full entities), then `poses` (each `PoseUpdate` fully replaces transform, speed and activity; absent `activity` means idle), then removals.
   - The sender may coalesce several revisions into one delta. It must flush a delta before any heartbeat that reports a newer revision.
3. **Events** are broadcast only after the transaction that assigned their `seq` commits. Consumers apply `seq == cursor + 1` and ignore `seq <= cursor`. A jump is backfilled through `GET /v1/worlds/{id}/events?after=cursor` (paged `EventPage`, gapless, max 500). A 409 from that endpoint means the cursor belongs to a different log and the consumer must resync.
4. **Ordering:**
   - A semantic state change, such as an inventory change, is sent as its durable event first and its delta second.
   - Poses and action progress may be streamed before the commit that eventually records the action's outcome. They are never authoritative.
   - A restart resumes at the last durable tick, the latest checkpoint plus the log's replayed tail (W1, ADR 0008 amendment), not from the last streamed pose. Its `world_started {mode: restored}` is a durable event in a new epoch.
5. **Resume:**
   - The client connects with `?epoch=&revision=` (`StreamTracker.resumeParams()`). The server answers `hello { epoch, resume: deltas | snapshot }`.
   - If the epoch differs from the one the client held, all transient state is void: `epoch_changed`, then resync.
   - The only client→server message is `ResyncRequest { type: "resync", reason }`.
6. **Heartbeats** carry `{ epoch, tick, revision, eventCursor }`. They let an idle client detect a revision gap (resync) or missed events (backfill).
7. **Versioning:** `hello.protocolVersion` must equal the client's version. Otherwise the stream is fatal with `incompatible_version`, and the UI shows it without auto-reconnecting.

The stream fixtures pin these behaviours:

- `island-walk` ends at revision 105 and event cursor 43;
- `revision-gap` resyncs at line 4;
- `epoch-change` resyncs at line 4, where the new epoch's `hello` offers deltas.

The Go test `tests/contracts/invariants_test.go` checks that producer-side fixtures are continuous.

## Consequences

- Observers can drop and rejoin at any time. A gap costs one snapshot.
- History is exact. Timeline, journal and "since last visit" views build on `seq` and never on revision.
- Since W1 (2026-12-11) the event, command and checkpoint transaction is durable (Postgres or the file store, ADR 0008 amendment), and a restart continues the same seqs. `SYMBIOS_STORE=memory` keeps the log in memory for development only; such a runtime restarts from seq 1 and hands out reused seqs, so the 409 rule still protects clients.

## Alternatives

- One cursor for both streams: this is the conflation the architecture forbids.
- Durable poses: needless write amplification. Checkpoints every ~1 s cover restart.

## Decided 2026-12-09 (stream server)

These were the open items. The Go server in `internal/api/stream.go` implements them.

- **Library:** `github.com/coder/websocket`. Its same-origin check stays on: a browser `Origin` must name the request's `Host`. A development proxy must present a same-origin upgrade; the server is not widened.
- **Delta rate:** one delta per revision, with no coalescing. Every tick (10 Hz at `stepMillis` 100) and every out-of-tick visible change, such as pause, resume or an admitted command, publishes its committed events and then its delta. The runtime publishes under the tick's lock. The connection goroutines encode and write.
- **Heartbeat:** every 2,000 ms. It reports the position of the last snapshot or delta that connection wrote, so it never reports a revision the client was not sent.
- **Slow consumers:** each connection has a queue of 256 messages. The runtime never waits for a connection. A full queue drops it, and the server closes it with 1008 (policy violation). When the close frame cannot be delivered, the client sees an abnormal closure (1006).
- **Resume:** reconnects are always answered with `hello { resume: "snapshot" }` and a snapshot (rule 5 allows it). The server keeps no delta replay window. It accepts `?epoch=&revision=` but does not need them.
- **Client messages:** `resync` queues a fresh snapshot behind the messages already queued. Any other message gets a non-fatal `invalid_contract` error and is otherwise ignored.

## Decided 2026-12-07 (Wave 0 review)

- An observer must check the protocol version in each snapshot as well as in the handshake. An incompatible snapshot is fatal on both the stream and HTTP paths.
- A new epoch normally preserves durable history. If its first accepted snapshot advertises a lower event cursor than the previous log had already advertised, adopt the snapshot as a fresh baseline and discard old events and pending requests. Sequence numbers may already have been reused by the time an HTTP backfill returns. Within one epoch a delayed snapshot leaves the durable cursor intact.
- A 409 from event backfill clears the incompatible history and requests a snapshot with reason `history_conflict`. A transient backfill failure keeps the delivered cursor and uses `manual` if a snapshot is needed for recovery.
