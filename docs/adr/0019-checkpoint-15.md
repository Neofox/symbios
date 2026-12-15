# ADR 0019 — Compact binary checkpoints

Accepted 15 December 2026. Changes the private save format in
[ADR 0018](0018-pre-w6.md#versions-and-recovery). The
[durability and replay rules](0008-persistence-and-migrations.md#amended-2026-12-11-w1-the-durable-world-log)
stay in force.

## Context

On the installed island, format 14 wrote 8.8 MB at opening and over
11 MB after the first soil step. Every second at the default cadence,
Go repeated the same JSON names across thousands of patches and zones
while the tick lock was held. Keeping three checkpoints limited disk
space but left that write cost unchanged.

## Decision

Use one [format 15 envelope](../../internal/world/ckpt_envelope.go) in
the runtime and World Lab. Each checkpoint stands alone against its
original bundle. Write the four parts in this order.

1. Start with ASCII `SYMB`, version 15 and the byte length of the JSON header.
   The version and all lengths use minimal unsigned varints.
2. Include an uncompressed header with version, protocol, bundle ID, tick,
   event cursor and ordered schedule. Check the protocol and original
   bundle before inflating the body.
3. Write one raw DEFLATE stream at `flate.BestSpeed`. Each of the
   17 required sections has a one-byte tag, length and payload.
   Tags occur exactly once in the order defined by `envelopeTags`.
4. Append a little-endian CRC-32/IEEE over all preceding bytes.

The [field](../../internal/world/ckpt_fields.go) and
[plant](../../internal/world/ckpt_plants.go) sections use binary records.
Group numeric columns in pages of up to 512 rows. Store successive
differences as signed zigzag varints, restarting each column from zero
on every page. Rebuild patch keys and zone beds from the restored
block volume. Encode evaporation as runs within each patch. Preserve
activity with an all-active flag or one bit per patch in order, with
zero padding. Store the plant random stream, carries, seed and litter
cohorts along with the living population.

The other sections use JSON. Bound nested collections
[before contract validation](../../internal/world/ckpt_json.go).
The header limit is 64 KiB. The stored checkpoint and the expanded
section stream each have a 256 MiB ceiling. Check section lengths,
record counts, geometry, arithmetic and allocation budgets during
encoding and decoding. Reject bad checksums, inconsistent records,
unknown or misplaced sections and trailing bytes on either side
of compression. Save only after the last part of any plant batch.

## Consequences

- **Start a fresh store.** The [file store](../../internal/store/filelog/filelog.go)
  writes `<worldId>/checkpoints/<tick>.ckpt` and keeps `journal.jsonl`.
  Under the writer lock, check for old `.json` and `.json.tmp` files
  before journal recovery or cleanup, even in a mixed directory.
  PostgreSQL keeps the same bytes in `checkpoints.state` (`bytea`).
  The [runtime](../../internal/runtime/restore.go) rejects a latest row
  marked format 14 before decoding its payload. There is no migration.
- Keep protocol 8.0.0, block format 2, the [pre-W6 schedule](0018-pre-w6.md#versions-and-recovery)
  and the existing state hash. Compressed bytes can vary by build.
  A World Lab resume digest binds the exact checkpoint bytes and input
  identity. Compare state hashes and ordered event digests across builds.
- Keep the default interval of ten ticks and the newest three saves.
  In the [3,600-tick file trial](../superpowers/evidence/2026-12-15-checkpoint-15/stores.md),
  the mean duration of a tick that wrote a checkpoint fell from 47.33 to
  15.59 ms at that interval.

## Alternatives

Compressing the full JSON in each store would still require Go to
construct it for every save. A chain of changes since an earlier save
would make recovery depend on retaining additional files or rows.
