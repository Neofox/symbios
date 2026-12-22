# ADR 0024 — Reproducible World Lab recordings

Accepted 21 December 2026. [Design](../superpowers/specs/2026-12-20-world-7-lab-design.md) · [Execution](../superpowers/plans/2026-12-20-world-7-lab.md) · [Evidence](../reviews/2026-12-20-world-lab.md)

## Context

A successful experiment and a reproducible one answer different questions. The
gardener who never digs the channel should fail the channel test every time.
An incorrect checkpoint could give a similar result. The lab must distinguish
the two while allowing a researcher to change a future input and inspect the
consequences at the same block and tick.

## Decision

Run each trajectory through Go's `runtime.RunLabWithInputs` in isolation. Family
builders own their openings and native verifiers own their criteria. Record
the generated [lab contracts](../../contracts/README.md#world-lab-recordings)
and the native evidence in separate directories. A complete `run.json` is
published last. Validate the opening, ordered log, files, state, event cursor,
event order, sampled balances and any lineage before accepting a replay.

A fork keeps admissions through T. Rain is integrated over half-open intervals.
Verify the parent through the checkpoint covering T, capture the prefix at T
and rebuild the child from its own opening and complete input list. Compare
prefixes and check the child's cold and restored execution before publication.
A checkpoint binds the entire input list, including future commands.

The private loopback viewer reads one or two CLI-selected recordings. Requests
identify a run by digest. Go computes the field for the chosen surface. A
change to the view invalidates pending reads. The comparison aligns observations
by tick, subject, support and unit. An absent reading has no numeric delta.
The production runtime exposes no experiment route.

The suite separates complete evidence, reproducibility and scientific judgment.
Exit 2 takes precedence for bad evidence, exit 1 reports an unmet criterion and
exit 0 requires the requested checks to pass. The predefined negative control
must reproduce its specific failure. Its underlying judgment stays failed.
Quick and duration-limited profiles are partial.

## Consequences

Protocol 9.3.0 adds recording, comparison, suite, history and layer messages
under [ADR 0012](0012-block-world.md). All three manifests and the W5 design
fingerprint change. Use a fresh store and fresh recordings. Block format 3,
checkpoint 19 and every scheduled law remain as in [ADR 0023](0023-island-redesign.md).
The recorder writes consecutive gzip members of up to 256 history rows, with
only the last allowed to be short. The viewer indexes member boundaries and
checks compressed bytes again on each seek. Hydrology evidence tables are
also compressed. A fresh recording is required for the current disk layout.
The suite compacts native vegetation tables only after their verifiers finish,
with a read-back check against each recorded digest. Concurrent runs require
temporary space for all active groups. Hashes
catch inconsistent files from trusted local experiments. They do not establish authorship.

## Alternatives

Reusing a parent's checkpoint across an input change loses the binding to
the original future. Reimplementing the simulation in the browser creates a
second authority. Replaying the native experiment independently for every
chart loses the guarantee that the chart shows the run that was judged.

## Open at proposal · 20 December 2026

The W7 verdict requires a complete current-build matrix and independent
review. W4 succession and any decision to start the creature mind
remain separate.

## Decided 21 December 2026

The [release review](../reviews/2026-12-20-world-lab.md#release-review)
accepted the W7 lab after all 179 trajectories completed and the reviewers
checked the fixes. Both basin seeds failed succession. W4 remains open
and the creature mind waits.

Later on 21 December Jérôme closed W4 with its gate narrowed to the
installed island. The full profile drops the three basin runs and now
has 176 trajectories. The basins forest stays a standalone experiment.

*Added 22 December 2026:* block world plan 6 adds its home trip to the full
profile, which now has 177 trajectories
([ADR 0025](0025-buildings-ladders-pick-up.md)).
