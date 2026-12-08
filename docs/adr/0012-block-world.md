# ADR 0012: Block world

**Accepted 2026-12-08.** Jérôme decided to rebuild the world as 0.5 m blocks, the whole design at once, built by one executor. This ADR supersedes [ADR 0011](0011-shared-island-terrain.md) entirely. It also supersedes the 1 m cell and the terrain heightfield parts of [ADR 0003](0003-coordinates-units-time-ids.md). The design is in the [block world spec](../superpowers/specs/2026-12-08-block-world-design.md); the build order is in the [roadmap](../superpowers/plans/2026-12-08-block-world-roadmap.md).

## Context

The island was a heightfield with prefab objects on a 1 m grid. Creatures must be able to dig and build anywhere, so the ground becomes blocks. Go owns the volume. Viewers download it and apply numbered changes. The encodings below must produce the same bytes in Go and TypeScript, so they are fixed here and covered by shared test vectors.

## Decision

### Volume and order

- Blocks are 0.5 m cubes. The volume is 512 × 80 × 512 blocks from origin (−128, −8, −128) m. `by` 0 is bedrock. World y = −8 + 0.5·by.
- Chunks are 16³ blocks, giving 32 × 5 × 32 = 5,120 chunks.
- The cell index in a chunk is `x + 16·(z + 16·y)`. The chunk index is `cx + 32·(cz + 32·cy)`. Both put x fastest, then z, then y.
- All-air chunks may be omitted from a download.

### Material table

- `WorldManifest.blocks.materials` lists the materials. A material's index is its position in the list. Index 0 is `air`.
- The table is append-only. A slug is never moved, reused or removed.

### Run encoding

A chunk's 4,096 material indices travel as standard base64, with padding, of consecutive little-endian `uint16` pairs `(material, count)`.

- Count is at least 1. The counts sum to 4,096.
- Adjacent pairs never share a material. This is the canonical form. Non-canonical input is rejected, not normalised.
- The longest possible string is 21,848 characters (4,096 pairs, 16,384 bytes).

### Wet encoding

Wet cells use the same run encoding over the values 0 and 1. It is omitted when the chunk is dry.

### Chunk fingerprint

SHA-256 over two parts in order. The fingerprint is the first 8 bytes as 16 lowercase hex characters.

1. The 4,096 material indices as little-endian `uint16` (8,192 bytes).
2. 512 wet bytes. Cell i is bit `i & 7` (least significant first) of byte `i >> 3`. All 512 bytes are zero when the chunk is dry.

### World fingerprint

SHA-256 over the following, in order. The fingerprint is the first 8 bytes as 16 lowercase hex characters.

1. For chunk indices 0 to 5,119, the 8 raw bytes of each chunk's fingerprint. An omitted chunk counts as the all-air, dry fingerprint.
2. Then each water body in ascending `id` byte order:
   - the UTF-8 `id`, then `0x00`;
   - a kind byte: sea 0, spring 1, pool 2;
   - `levelMm` as int32 little-endian;
   - `volumeLiters` as int64 little-endian, −1 when absent;
   - `inflowLitersPerTick` as int32 little-endian, −1 when absent;
   - the fall count as uint16 little-endian;
   - then each fall: `at.x`, `at.y`, `at.z` (int16 little-endian each), followed by the target id in UTF-8 and `0x00`.

### Water units

`levelMm` and `volumeLiters` are integers, so hashing and the simulation are exact. One block holds 125 L. The sea is an infinite body at 375 mm. This is a stated exception to ADR 0003's metres.

### Grid

The navigation and placement grid becomes the 0.5 m block grid in plan 2. Until then, ADR 0003's 1 m cells stay in force.

### Change policy

Contracts are changed in place in `contracts/v1`, removals included, while the project is pre-release. Each change bumps `contracts/v1/VERSION`: minor when additive, major when it removes or tightens. There is no `v2/` directory and no migration of stored data. `contracts/README.md` carries the rule.

## Consequences

- Plans 1 to N of the roadmap are built by one executor. The ownership table in `AGENTS.md` does not apply to them.
- The heightfield, terrain v3 contract, Go terrain navigation, heightfield mesher and 1 m grid are deleted by the plan the roadmap names, not kept behind a flag.
- Go and TypeScript implement the encodings from this text and pass the same vectors.
- A dense `Uint16Array` volume is 42 MB. Stores keep a uniform chunk as one value.
- Old stored events and checkpoints are not readable after a contract bump.

## Alternatives

- Keep the heightfield and add placed blocks. Rejected: no caves, overhangs or tunnels.
- Float water levels in metres. Rejected: hashes and the simulation would depend on rounding.
- A `v2/` contract directory with migration. Rejected: the project is early and has no data worth keeping.

## Open

None.
