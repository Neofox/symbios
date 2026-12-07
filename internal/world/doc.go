// Package world is the deterministic, headless simulation core.
//
// Rules (enforced by internal/world/deps_test.go):
//   - No networking, database, AI, renderer, wall-clock or global randomness.
//     The only non-stdlib import allowed is the generated contracts package,
//     used as plain data for components, events and actions.
//   - Fixed step: Step advances exactly one tick of ClockRules.StepMillis.
//   - Seeded PCG (Rand) is the only randomness; its state is part of State and
//     of every checkpoint.
//   - Stable iteration: entities are visited in ascending ID order; never range
//     over a map where order can affect results.
//   - Determinism holds for one binary on one architecture. Go may fuse
//     floating-point multiply-add on arm64 but not on amd64, so cross-arch
//     replay needs explicit float64() rounding or fixed-point (docs/adr/0004).
//
// Ownership: Wave 1A (world engine). Wave 0A provides the clock, PRNG, entity
// store, state hashing, the action lifecycle state machine and the command
// book (idempotency), plus the determinism harness.
package world
