# W7 · World Lab

**Reviewed · 21 December 2026**

Base `18f2347`. The [world-first plan](../plans/2026-12-10-world-first.md#2-phases-w0-w7) sets the scope. See the [implementation ledger](../plans/2026-12-20-world-7-lab.md) and [verification record](../../reviews/2026-12-20-world-lab.md). The [release review](../../reviews/2026-12-20-world-lab.md#release-review) covers W7. W4 ecology remains open.

## Start with one question

**What did the channel change?** Open irrigation at tick 20. The gardener is digging. Advance one tick and the bank is gone. At tick 25 the section floods. Select the downstream plant and compare its water supply and condition with the intact bank, at the same simulated time. Return to tick 0 in the CLI, remove the dig and check whether the resulting world matches the control.

Two runs of the [existing trial](../../../cmd/worldlab/experiments.go) at `18f2347` used seed 20261211. At tick 72,000 the `plant` support (19, 3, 7) showed the following.

| Downstream reading | Bank intact | Channel dug |
| --- | ---: | ---: |
| Soil water | 0 mL | 47,608 mL |
| Cumulative root uptake | 0 mL | 384 mL |
| Plant condition | 46.0% | 68.7% |
| Final state hash prefix | `9e67d2b60874` | `640298d876c6` |

The two runs matched on CSVs, checkpoint files, event digests and state hashes. Only throughput, elapsed time and sampled heap varied. The values above are a baseline for this build. [The actual criterion](../../../cmd/worldlab/hydrology.go) checks a relative improvement with matched inputs. Keep it.

## Approaches

1. **Extend each verifier separately.** Fast for a few more checks. We would still have different ways to replay a failed workshop trip, compare irrigation arms and select a vegetation recording.
2. **Give existing runners one recording and comparison interface.** Recommended. Keep each experiment's builder and scientific checks. Standardize what it takes to reproduce, fork and inspect a run. Establish parity on irrigation before widening coverage.
3. **Start with a visual experiment editor.** Faster to try scenarios interactively, but it introduces a second way to specify runs before we can prove which inputs it used. Defer authoring in the browser.

Start by reproducing a run. Then change its future, inspect the difference and run the full catalogue. Use the same [Go kernel](../../../internal/runtime/lab.go) in all four steps. Keep lab controls on loopback. No operator store, live-world edits, mind calls, new simulation laws, island changes or W4 recalibration. [Universe Engine §13](<../../brainstorming/Symbios Universe Engine Ecology and World Lab.md#13-world-lab>) describes the longer-term experience.

## Record and replay

Proposed CLI from the repository root. These subcommands are examples for the future build. Run the final viewer command after the server work lands.

```sh
out=$(mktemp -d)
go build -o "$out/lab" ./cmd/worldlab
export PATH="$out:$PATH"
lab record -family hydrology -case irrigation -arm treatment -out "$out/dug"
lab record -family hydrology -case irrigation -arm control -out "$out/intact"
lab replay -run "$out/dug" -out "$out/replay"
lab fork -run "$out/dug" -at 0 -drop-command cmd_trial0000 -out "$out/branch"
lab compare -left "$out/intact" -right "$out/branch" -exact -out "$out/check"
lab view -run "$out/dug" -compare "$out/intact"
```

A recording follows **one run of the kernel**. Identify it by family, case, arm and seed. A paired trial, vegetation matrix or multi-trip scenario is a collection of those trajectories with a separate verdict. `island` alone is ambiguous. Support weather, hydrology, vegetation including seasons and island, geology trips, workshop and the new material experiment. Static surveys such as `traps` have no timeline.

- Build the opening with the existing family code. Pin the installed bundle, ordered opening entities, protocol, checkpoint version, law schedule, seed, clock, fixed event time, trace, transfer setting, ordered commands, precipitation intervals, sites, comparison regions, end tick and sampling rule. Store enough information to rebuild the exact opening on the same revision. Copy the validated command log locally. An empty log is explicit. Never follow a path embedded in a log.
- Write a new directory exclusively. Use a generated `LabRun` index, `commands.jsonl`, generated sample rows, checkpoint files and digests. Keep native verifier directories separate. Bind all inputs to an identity, then bind output bytes and checkpoint references to the completed index. Publish completion last. Interrupted writes stay incomplete. Refuse mismatched versions, missing evidence, substituted openings and corrupt bytes. Integrity checks assume trusted local authors.
- Replay from seed and the frozen log without reading the original script. Compare checkpoints by tick, cursor, state hash, ordered event digest and selected lineage. Check deterministic sample rows, budgets and final values. Resume from a verified intermediate checkpoint as a second path. For runs without an interior checkpoint, add a midpoint when at least two ticks are available. Otherwise test resume from tick zero. Use the existing `digestEvent` encoding for canonical events. A resumed visit emits no events at the checkpoint. Count the boundary once. Report the first differing interval and component. A state hash omits the event cursor.
- Keep machine measurements separate. Write CSV for analysis and validated JSON for automation. Stream long histories. Retain bounded state and sparse checkpoints, including the opening, end, case boundaries and a daily anchor for long runs. Record wall time, peak memory and bytes per run. Start one experiment at a time by default, preserve native replay parallelism and list the workload before running multi-year trials.

## Change one future

A fork at T includes all systems, stamped events and admissions through T. Keep every command with `submitTick <= T`. Replace only later commands with an explicit ordered suffix or remove one named future command. Preserve each family's admission convention. Pin the original end tick. An explicitly empty replacement suffix drops future commands. Reject commands beyond the fixed end or rain beyond the run. Keep already admitted work in flight. A fork with no edits is a repeat.

Rain integrates over half-open intervals. Preserve every contribution before T, including the part of a five-tick water step still awaiting integration. Split an interval crossing T when a replacement starts at T. Beyond T, omitted overrides use natural weather. An omitted edit keeps the original schedule. Keep the existing per-list cap of 4,096. Reject overlapping intervals within one region and out-of-order commands.

[Runtime checkpoint identity](../../../internal/runtime/lab.go) covers the **entire** future input list. For an edited child, rebuild from the opening under the child's own inputs. Compare its state, cursor, event history and trace at T with a verified parent replay to T. Continue only on agreement. Never re-label a parent checkpoint. Store the parent identity, cut tick and proof alongside the child's complete inputs. The child must replay after the parent directory is moved. Parameter or seed changes start independent runs at tick zero.

An exact comparison requires the same physical opening, clock, laws and effective inputs. Ignore run names, ancestry and machine metrics. Compare the common physical checkpoints and events, including both endpoints. A treatment comparison instead declares which inputs differ, aligns observations by absolute simulated tick and support, and shows gaps. A changed run is exploratory and cannot inherit a canonical phase verdict. Run universal checks (input validity, conservation, determinism and replay) on every child. Mark sequence-specific and matrix-specific judgments `unjudged` for edited forks. The explicit irrigation negative control below is the only extra diagnostic in W7. Keep the workshop and geology audits on their canonical paths.

**Failure demonstration.** Remove the treatment's only dig before tick 1. Its physical history must match the control. Use an explicit `replay -run "$out/branch" -check channel_cut -out "$out/failure"` option restricted to irrigation treatment. Evaluate the treatment's `channel_cut` requirement on that history and record the failed rule at the evaluation tick. Replay the child cold and via a checkpoint. Both must reproduce that failure, the missing completion and the same final state. A corrupt file, rejected input or crash cannot satisfy this demonstration.

## Inspect water and living things

Proposed layout in the [private viewer](../../wiki/lab.md). Use one 3D scene with an A/B switch, a shared camera and tick, and two traces on one scale. A run arriving late stays visibly pending. Show a delta only when both readings refer to the same subject, unit and tick.

```text
Irrigation       [A Intact] [B Dug]        Tick 72,000    Paused
Layer   Soil moisture      0 ───────── 1,000 ‰      □ no soil
Plant   (19, 3, 7)                  A          B       B − A
        Soil water                 0 mL    47,608 mL   +47,608 mL
        Condition                 46.0 %     68.7 %    +22.7 pp
        [two traces with a shared time cursor]
        First flow at tick 25                     [Seek to flow]
```

- Select light (‰), air and soil temperature (°C), precipitation (mm/h), root moisture (‰), surface water (depth in mm or film in mL), groundwater (mL), available nutrients (units) and vegetation (stem occupancy). Use consistent legends. Show frozen soil and snow in the probe. Mark missing, outside, unobserved and known zero distinctly. Pending water is part of the film.
- Keep the fast local [probe](../../../cmd/worldlab/projection.go). Its cap of 256 supports and 64 nearby owners cannot supply a whole map. Request bounded pages of up to 256 columns for the visible area, with a top-surface mode and an exact support-height slice. Go supplies each measurement, regional weather including rain overrides, and owner presence. Repaint immediately while paused. Cancel old pages on any change of run, epoch, tick, event cursor, layer, extent or request generation. Discard mismatched responses. Bound memory by the viewport.
- Record per-region weather, global water stocks and flows (including precipitation, evaporation and transpiration), site readings and population totals at the opening, every 3,000 ticks, named comparison ticks and the end, deduplicated. Add tick 20 to both irrigation histories for the moment just before completion. Derive interval births and deaths from cumulative counters. Retain existing biomass, richness, abundance and species-share charts. Preserve zero counts and gaps. Display a named site's history only when recorded. An arbitrary selection still has a current reading. Serve ordered pages of at most 256 samples with run identity and cursor checks. Never build history from display speed.
- The CLI chooses both roots. Serve only those runs, on `127.0.0.1` under `/v1/lab/`, with the existing origin and connection limits. Preserve single-flight stepping, 3,000 ticks per request and the event limit. Verify each scene against its own snapshot before showing a comparison. No new public route, observation field or browser write path.

## Test a material

The current [materials case](../../../cmd/worldlab/hydrology.go) already compares loam, peat and gravel. Add a lab-only **slow-draining loam** profile. Does changing drainage alone delay the release of stored water after rain?

Use matched 16 × 16 catchments from `measureMaterials`, the same opening fill, seed and weather. Change only loam drainage from 8 to 2 mm/h in the second opening. Pair each profile with 20 and 40 mm/h rain for ticks [0, 72000), followed by zero rain through tick 144000. Record infiltrated water, root storage, drainage, groundwater, evaporation and residuals at pulse end and after drying. Require equal supplied water within each pair, some infiltration, measured release, exact conservation in the existing units, repeat and checkpoint parity. Report the sign and size of the differences even if the hypothesis fails. Keep the installed material catalogue unchanged.

## Run the checks

Proposed `lab suite -profile quick|full -out DIR`. A dry run lists families, cases, seeds, durations, repeats and output locations. Quick runs irrigation, its failed child and the material pairs. Mark quick results partial. Full adds every row below. Run the existing independent verifiers inside the lab, on fresh directories, with unchanged thresholds. Where a native command only prints results, expose its checked Go result to the suite. Avoid parsing human logs.

Each independent arm or trip produces a linked `LabRun` during its native run. Store it in a sibling directory so strict native verifiers see only their expected files. The suite performs the repeats and restores named below, plus the dual replay of the quick failure case. Reuse native interval replays when they supply the required evidence. Additional cold and checkpoint replays are available on demand via `replay`. The report identifies exactly which comparisons ran. An unrequested comparison stays untested.

| Phase | Required evidence on the current build |
| --- | --- |
| [W2](../plans/2026-12-11-world-2-weather.md) | Two identical 51,840,000-tick weather runs at period 3,000. Check both years' regional temperature and daylight cycles, cloud attenuation, precipitation reaching finite water, conservation and continuation during a storm. |
| [W2.1](../../adr/0022-four-seasons.md) and [W2.2](../../adr/0023-island-redesign.md) | Record `vegetation` for `seasons` and `island` using each case's full calendar. Use `verify-seasons` and `verify-island` respectively on 20261207, 20261208, 20261211, 20261219, 20261220 with a repeat of 20261207. Preserve the prior held-out 20261231 result as historical evidence. Keep island summer drying visible as a reported limit. |
| [W3 and W3.1](../plans/2026-12-11-world-3-soil-and-hydrology.md) | Run pulse, flood, wetland, heat, materials, cover, irrigation, sites, building, seams and two years each on island and basins. Check all arms, conservation, repeat, restore and sampling neutrality. |
| [W4 and W4.1](../plans/2026-12-12-world-4-calibration.md) | Full lineage, competition, grove, geometry and products matrices plus 180-day `forest-island` and `forest-basins` using `verify-vegetation` at period 3,000. Repeat seed 20261208 and report 20261220 as a known regression seed on both landscapes. Keep establishment and succession failures separately. No new freeze or holdout claim. |
| [W5](../plans/2026-12-14-world-5-geology.md) | Run prospect, gather, scarcity and the crops walk on 20261207. Check repeat and restore, finite depletion, mosaic crafting and harvested inventory through the existing audits. |
| [W6](../plans/2026-12-15-world-6-crafting.md) | Record the [command log](../evidence/2026-12-15-w6/commands.jsonl) on 20261207. Require full `verify-workshop` on all 14 chains. A survey or window cannot pass this row. |

### What counts

Keep execution, reproducibility and the scientific result separate. A completed experiment can fail its criterion. An incomplete recording, missing arm, unreadable sample or divergent replay is an error. Keep collecting independent rows after a scientific failure. List each rule, observed value, limit, tick or interval, input identity and replay command in the report. Use exit 0 for all requested checks satisfied, 1 for a scientific failure and 2 for invalid or incomplete evidence, with errors taking precedence. A reproduced **expected** negative control passes its reproduction check only. Its underlying result stays failed. Quick exits 0 when that is the only failed rule and the failure matches exactly. An unexpected pass or different failed rule fails the reproduction check. A direct replay with `-check channel_cut` returns 1 for the reproduced failure and writes a complete report. An ordinary replay checks physical equivalence.

W7 needs complete full-suite coverage, the reproducible failure, material measurements, deterministic forks and a verified private comparison. A full suite with a real W4 failure exits nonzero. The review can then distinguish a working lab from an open ecological release. [W4](../../adr/0016-w4-review-corrections.md) stays open until its own decision. The historical `scripts/verify-vegetation.sh` remains tied to `1aa7485`. The mind waits.

## Compatibility and cost

Use [generated contracts](../../../contracts/README.md#change-process) on disk and across processes. Group additive changes in one proposed protocol bump from 9.2.0 to 9.3.0 under [ADR 0012](../../adr/0012-block-world.md#change-policy). Retain block format 3, checkpoint 19 and the current law schedule. A protocol bump requires fresh recordings and a fresh store. The implementation uses fresh 9.3.0 data and retains the block, checkpoint and law versions.

Cold replay of a late fork can cost nearly a full run. Measure it before optimizing. The [island runs](../evidence/2026-12-18-island/gate.md) took about an hour each to record, plus verification. Keep long trials outside ordinary CI. Store large results outside Git and commit small summaries with commands, hashes, timings, limits and failures. The builder chooses internal file partitioning and rendering details within the measurement and isolation rules.
