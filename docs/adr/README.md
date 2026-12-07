# Architecture decision records

| ADR | Decision | Status |
| - | - | - |
| [0001](0001-topology-and-language-split.md) | Three processes: Go runtime is the sole authority, TS mind proposes, browser observes | Accepted (Wave 0A) |
| [0002](0002-contracts-and-codegen.md) | JSON Schema subset + in-repo generator for Go/TS bindings and typed fixtures | Accepted (Wave 0A) |
| [0003](0003-coordinates-units-time-ids.md) | Meters, right-handed +Y up, yaw/quarter turns, integer time and money, prefixed IDs; voxel grid draft | Accepted; spatial values **draft** pending Wave 0 review |
| [0004](0004-action-lifecycle-and-determinism.md) | Command lifecycle, idempotency, fixed step, seeded PCG, same-binary determinism | Accepted (Wave 0A) |
| [0005](0005-durable-events-vs-transient-deltas.md) | `epoch` / `revision` / `seq`: transient deltas vs durable events, commit ordering, resync | Accepted (Wave 0A); stream transport lands in 1D |
| [0006](0006-cognition-boundary-openai-adapter.md) | MindProvider boundary, OpenAI Responses adapter, strict outputs, attempt accounting | Accepted (Wave 0A) |
| [0007](0007-credit-aware-usage-ledger.md) | Durable reservation ledger for the $100/month allowance | Accepted (Wave 0A) |
| [0008](0008-persistence-and-migrations.md) | Postgres via pgx, embedded SQL migrations, single-writer advisory lock | Accepted; SQL tooling open |
| [0009](0009-security-baseline.md) | Loopback default, bearer tokens, contract validation at every boundary, no secrets in repo | Accepted (Wave 0A) |
| [0010](0010-toolchain-and-versions.md) | mise-pinned Go/Node/pnpm, TS 7, json/v2, package versions | Accepted (Wave 0A) |

New ADRs: copy the structure of an existing one (Context, Decision, Consequences, Alternatives, Open). Number sequentially. Never rewrite an accepted decision; supersede it with a new ADR. Resolving one of an ADR's open items is the exception: append a dated `Decided` section to that ADR.
