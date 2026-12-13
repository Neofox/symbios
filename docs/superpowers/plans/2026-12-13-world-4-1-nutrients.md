# W4.1 nutrient model implementation plan

> Use Superpowers executing-plans and test-driven development on the dedicated branch. Record evidence before moving to W5.

**Goal** — Make reserve use finite, conserved and consistent across root stress, biomass and stage progress.

**Architecture** — Compile one bound per species. Keep one transient nutrition reading per root pass and one persistent fractional turnover counter per owner. No new services or wire types.

**Tech stack** — Go kernel, World Lab, pnpm and VitePress.

**Spec** — [Reserve and turnover design](../specs/2026-12-13-world-4-1-nutrients.md).

## Review focus

Empty beds between requests, buffered partial grants, saturated competitors, old or invalid saves, and fractional turnover through restart. Preserve product costs and the existing competition observation.

### Task 1 · Root supply and live turnover

- [x] In internal/world, reproduce depletion, surplus, competition and partial grants with isolated beds. Pin litter returns and exhaustion under maintenance. Observe failure on W4.
- [x] Implement the bound in species.go, root demand in allocation.go, shared supply in roots.go and growth.go and maintenance turnover in growth.go. Keep products separate. Exercise conservation, zero rates and elapsed-time splits.
- [x] Add the private carry in plants.go and validate it in plantstate.go. Pin soil 3, vegetation 2 and format 12 in step.go and the world, runtime and cmd/runtime tests. Reject old or malformed state without writes. Verify a restart partway through turnover.
- [x] Run focused regressions and the world, runtime and lab suites. Commit the versioned law.

### Task 2 · Evaluate and document

- [x] Rebuild World Lab. Run unchanged controls, known three-year basin gates and longer matched trials on the new schedule. Compare viable seeds, abundance, biomass, nutrient balance, terminal stress and restarts. Use previous logs only as baseline.
- [x] Run CI, database, race and relevant benchmark checks. Record the scope and any skips.
- [x] Publish evidence in docs, update schedule and recovery guidance and verify wiki links. Obtain an independent branch review and fix issues. Decide W5 on the evidence.

## Decision

[Results, reproducible commands and verification](../../reviews/2026-12-13-nutrients.md) · The model correction stands. All 130 original control arms passed. Four of five known basins missed the local succession gate. High-ground nutrient stocks declined at every year end. W5 remains on hold.

## Review and closeout

Independent review through `4af6718` found no critical or important issues. The two minor findings were stale descriptions of the soil and vegetation laws in the wiki table and a test comment about buffered requests. Corrected both. The rebuilt wiki schedule matches the six recorded laws and cadences. The comparison covers 210 keyboard-selected basin snapshots at 21 year boundaries. The one-season island pilot leaves long-term island behavior open.
