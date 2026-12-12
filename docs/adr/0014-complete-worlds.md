# ADR 0014 — Require regional weather and ground fields in every world

**Accepted 2026-12-12 for W3.1.** Supersedes the optional climate decision in [ADR 0013](0013-regional-weather-contract.md) and the pre-release compatibility provisions of the W3 plan.

## Context

Optional configuration allowed tests, experiments and installed worlds to run different weather and rain laws. That made a successful replay on a simplified fixture poor evidence for recovery on the deployed world.

## Decision

Protocol 5.0.0 requires both `WorldManifest.climate` and `WorldManifest.soil`, including in private `LabStart` messages. The same requirement applies to bundles built in Go. An empty list of profiles and zero groundwater capacity are valid. An exposed solid can have no root zone. The local soil reading on a probe stays optional.

The regional weather law supplies the world environment and the creature's own region supplies its observation. Rain enters the [W3 water budget](../superpowers/specs/2026-12-11-world-3-hydrology-design.md#one-water-budget) through the fields. Explicit external liquid inputs keep their separate accounting.

## Consequences

This tightens an existing contract, so [ADR 0012](0012-block-world.md#change-policy) requires an in-place major bump and lockstep deployment. Keep prior saves with their original runtime and bundle. Start 5.0.0 with empty storage. Recovery requires the exact protocol, bundle and schedule, plus intact weather and field records. Refuse an incompatible save before writing. There is no migration.

## Alternatives

Maintaining older simulation paths for test fixtures would leave those fixtures unable to detect failures in the installed laws. Small, fully configured worlds can exercise frequent checkpoints cheaply.
