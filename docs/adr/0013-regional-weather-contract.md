# ADR 0013 — Regional weather on the environment contract

**Status** Accepted for W2, protocol 4.1.0. Extends the schema subset in ADR 0002 and the unit conventions in ADR 0003.

## Context

World snapshots, deltas and observations already carry an Environment. Its numeric readings share an envelope with a variable, value, unit, source, freshness and update tick. Earlier protocols accept a range of metric and unit combinations for the original five variables. The additive change preserves those messages.

## Decision

The optional manifest `climate` selects the regional weather law. `yearLengthDays` counts complete simulated days of `clock.dayLengthMillis`. Latitude and axial tilt use degrees in authored climate parameters. Positive latitude is north. The installed island has a 60-day year, 25° tilt, latitude 40° north and a 43,200,000 ms day. Each fixed step remains 100 ms. The existing framed bundle hash includes every manifest byte, including climate and clock parameters.

The `quadrants` layout covers all local block columns and every vertical layer. Let `mx = floor(size.x / 2)` and `mz = floor(size.z / 2)`. The west/east ranges are `[0, mx)` and `[mx, size.x)`. The north/south ranges are `[0, mz)` and `[mz, size.z)`. Thus a midpoint column belongs to the east or south half. Their intersections have stable IDs `northwest`, `northeast`, `southwest`, `southeast`. The installed spawn at x = 0.5 m, z = 2.5 m lies in the southeast quadrant. A world snapshot or delta always describes that fixed quadrant, including when the creature moves or the lab has no creatures. A creature's observation describes its current quadrant.

Environment gains two optional members. `region` identifies the sampled quadrant. `seasonalCondition` combines the region's rolling temperature and moisture conditions into `cool_dry`, `cool_wet`, `warm_dry` or `warm_wet`. The weather law owns the thresholds and window. Numeric readings continue to carry individual provenance and update ticks. Effective daylight, air temperature and humidity use the existing relative, Celsius and percent units.

| New environment variable | Required unit | Inclusive wire range |
| --- | --- | --- |
| `precipitation_rate` | `millimeters_per_hour` | 0–1,000 |
| `cloud_cover` | `relative` | 0–1 |
| `wind_speed` | `meters_per_second` | 0–150 |

Canonical object schemas may attach validation-only `allOf` clauses. Each clause has one `if.properties` condition selecting a constant of an existing required enum and one `then.properties` clause limiting existing required numeric fields to bounded numbers or enum fields to single members. The generator lints this subset. Go JSON Schema and Ajv enforce the same source rules at every nesting depth. Strict model-output contracts keep their existing subset.

## Consequences

Existing manifests and Environments can omit every 4.1.0 addition. Readers deploy together under the exact-version rule. The shared sensor-unit vocabulary includes the two new physical units. Raw sensor metric choices continue to describe the existing devices.

## Alternatives

Separate weather-specific message envelopes would duplicate existing source and freshness handling. A discriminated union across every old variable would also change the generated Go representation for existing callers.
