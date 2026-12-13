# Nutrient transport and landscape drainage

**Goal** — Trace W4.1 nutrient losses and water outlets. Fix reproducible implementation errors without targeting a preferred forest.

**Design** — Use the [W4.1 results](../../reviews/2026-12-13-nutrients.md) as the baseline. Retain the W3 hydrology and W4 dispersal specifications. Every loss must be physically possible and accounted once. Treat a drained valley, a wider landscape and the combination as separate diagnostic changes. Keep the original 8 × 8 comparison sites fixed in world coordinates. Do not replace the original cases.

**Review focus** — Independent checks of seed trajectories, water and nutrient budgets, source age and relative exposure. Guard against conflating successful verification with passing the release comparison.

## Task 1 · Matched measurements

- [x] Use temporary Go overlays for cmd/worldlab/layouts.go and vegetation_cases.go. Compare the two previously studied seeds 20261208 and 20261220 through 180 days. Add a small fixed outlet through the central stone ridge, enlarge the land by a full dispersal radius or more around the original catchments, then test both changes together. Hold founders, species, weather, random inputs and sampling fixed. Stop and report technical failures, never select successful seeds.
- [x] Check opening equivalence relative to the original terrain. Compare down-slope seed delivery, boundary exports, local stocks, exposure and mortality separately. Use all five archived W4.1 histories for the longer trend.

## Task 2 · Independent seed receipts

- [x] In cmd/worldlab/vegetation_verify_test.go, reproduce valid-looking nutrient debits that cannot be off-map losses or failed placements on the given terrain. Keep legal boundary, clipped, obstructed and unsuitable destinations.
- [x] Reuse the independent flight geometry in vegetation_verify_seeds.go and validate both loss causes in vegetation_verify_receipts.go. Leave the kernel and evidence formats alone. Test the verifier on real runs and existing fixtures. Check any further finding with an isolated failing test before changing behavior.

## Task 3 · Decision and review

- [x] Run focused tests, CI, Postgres and relevant benchmarks. Document commands and evidence in docs/reviews and the wiki. Review the complete branch. W5 stays conditional on the unchanged W4 requirements and credible long-term behavior.

## Task 1 follow-up · Reproduce the wider basins' failures

The two undrained wide arms exposed an implementation defect. With 345 or 320 cells in the upper layer, the committed volume could already fill two more. Both reported walkable approaches. A litre of pending film exposed the discrepancy without causing it.

- [x] Reproduce the exact threshold with one extra litre, test recovery and navigation, then fix wakeup in the liquid writer. Version the schedule for replay safety. Retain depth, budgets and lab gates.
- [x] Repeat the identical diagnostic inputs on the new schedule and check all previously known three-year basins. Keep earlier results labeled by law. Confirm the longer trend on a larger landscape with different drainage.

## Completion review

The [study and reproduction commands](../../reviews/2026-12-13-transport.md) include the complete matrix, historical comparison, known limitations and release decision. Only `vegetation_cases.go` needed a temporary build overlay. It already calls the unchanged layout builder. The extra ten-year arms cover the original and combined terrain. The primary sites, release thresholds and installed island are unchanged.

- The first two wider trials stopped on the capacity invariant. The wider terrain exposed a missed spread, and the second attempt isolated queued change during settlement. Both original failing inputs finished under liquid law 5.
- Independent review checked all 61 annual stock transitions and the eight three-year soil surveys. Follow-up tests reproduced an already affordable opening spread and premature seed releases from recruits. Both fixes passed focused tests and a second review. The final verifier output records both failures in the 20261208 basin.
- The five candidate clearings overlap on the same shelf. By day 44 every opening parent in the chosen reference stands had died from flooding. Four of five basins still missed succession and one also missed establishment. W5 remains on hold under the [W4.1 evidence boundary](../specs/2026-12-13-world-4-1-nutrients.md#evidence-boundary). No validation seeds were used.
