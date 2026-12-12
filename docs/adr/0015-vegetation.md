# ADR 0015 — Plant owners, batches and private evidence

Accepted for W4 on 2026-12-12. Extends [ADR 0012](0012-block-world.md) and [ADR 0014](0014-complete-worlds.md).

## Boundary

Upgrade in place to protocol **6.0.0**, checkpoint **11**, block format **2**.
Roll out all readers, exports and writers together. Start a new store.
Keep each older save with its original runtime and bundle. Reject any
other protocol, format, schedule or bundle before writing. No migration.
The contract commit prepares this boundary. Production activation waits
for the new fingerprint, population, checkpoint and laws together.

## Density, ownership and units

Keep the 0.5 m terrain grid and individual fine-voxel assets. One stem
owns one supporting face at a specific XYZ block, including elevation.
An existing entity or adopted prop retains its identity and authored pivot.
A recruit stands at the centre of its support face. Dimensions are blocks
before rotation about +Y in quarter turns. The trunk reserves solid space.
Crowns can overlap and shade. An adopted prop contributes no second
collision, draw or harvest.

Compare entity keys first in ascending byte order, then scenery keys by
numeric suffix. Keep six digits through 999999. Beyond this, use 7–15
decimal digits without leading zeros. Allocate monotonically after the
export, without wrap or reuse. A cleared export stays in the overlay.
A retired recruit needs no tombstone. Checkpoint the high-water mark.

A barren manifest has explicit empty species, founders and seed lots.
Use simulated ms for age, duration and stress, rates per manifest day,
permille for progress, moisture, light and condition, tenths of a degree
Celsius, mm of water depth, mL with µL carry for roots and whole units of
nutrients and biomass. Persist all carries. Reserve crop costs once.
Limit a face to 64 viable seeds in 16 cohorts, a patch to 1,024 seeds,
and one release to eight seeds within 16 blocks. Account for all losses.
Technical saturation fails acceptance.

## Time

At the installed 100 ms step all phases are zero. Run due systems in order.

| System | Law | Period in ticks |
| --- | --- | --- |
| weather | 1 | 3,000 |
| rain | 2 | 5 |
| soil | 2 | 3,000 |
| liquids | 4 | 5 |
| vegetation | 1 | 3,000 |
| actions | 3 | 1 |

Derive periods from the manifest weather and liquid rules. Vegetation
shares the soil interval, five simulated minutes here. Freeze the opening
canopy and soil sample for demand and proportional grants. Recheck
physical occupancy after liquids, before actions. Newly settled water
affects exposure at the next interval. Persist the dedicated vegetation
random stream, stocks, cohorts, decay and all pending work.

## Publication

Full and partial downloads include the complete ordered props and plants.
Keep the 8,192 prop and 4,096 entity limits. At most 32,768 public plants
are active. A vegetation step emits at most one ordered diff in contiguous
parts of 1–64 distinct owners each. Merge sorted disjoint upserts and
removals by owner, pairing each scenery change with its owner. At most
65,536 old and new keys require at most 1,024 parts. Part numbers start
at zero. Check schema and part relationships, then enforce batch identity
(epoch, tick, first sequence), constant part count, order, continuity and
staging limits across pages. Advance the block revision only at the last
part. Include clear and gather changes with their action, even in the same
tick. Publish only at a matching summary. On failure reload verified state.

## Format 2 fingerprint

Keep the ADR 0012 chunk and water computation as the terrain digest.
Hash the following byte sequence with SHA-256 and use the first eight
bytes as lowercase hex. A count is little-endian u32. An array begins
with its element count. A string begins with its UTF-8 byte count.
Numbers are signed little-endian i64. Enums are strings. Reject unordered
or duplicate keys and product slugs before hashing.

1. ASCII `symbios.w4`, one zero byte, then the raw eight terrain digest bytes.
2. Prop array in owner order. Each entry has ID, cleared (one byte, 0
   when absent or false, 1 when true), gathers left (−1 when absent).
3. Plant array in owner order. Each entry has ownerId, species, support
   X then Y then Z, assetId, stage, condition, width, depth, height,
   rotation, then a counted array of at most eight itemType and fill
   pairs in ascending itemType byte order.

Private stores, seed and root history belong to the state hash.
The private lab selects a cohort by support, species, tick and zero-based
ordinal. Trace state stays outside the world hash. Bind exported checkpoints
to the input and run digests, schedule, tick, cursor, file digest and state
hash. Validate every result page against its run, cursor and tick order.
Keep samples, transfers and occupancy rows outside snapshots.
