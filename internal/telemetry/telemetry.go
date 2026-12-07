// Package telemetry turns device readings into bounded environment
// influences. Real sensors may only nudge simulation variables through a
// versioned EnvironmentMapping (normalize, smooth, clamp, blend toward a
// baseline, decay to baseline when stale). Readings never mutate world state
// directly and never reach creature cognition unmapped.
//
// Ownership: Wave 1F. Wave 0A fixes only the contracts (SensorReading,
// DeviceStatus, EnvironmentMapping, EnvironmentValue) and these interfaces;
// the runtime reports telemetry as synthetic_only until 1F lands.
package telemetry

import (
	"context"
	"time"

	"symbios/generated/go/contracts"
)

// Source yields validated readings. Implementations: MQTT ingest (1F),
// synthetic generator, and replay from recorded fixtures.
type Source interface {
	Readings(ctx context.Context) (<-chan contracts.SensorReading, error)
	Devices(ctx context.Context) ([]contracts.DeviceStatus, error)
}

// Mapper applies one EnvironmentMapping version. It must be a pure function
// of (mapping, prior value, readings, now) so replays are reproducible.
type Mapper interface {
	Apply(m contracts.EnvironmentMapping, prior *contracts.EnvironmentValue, readings []contracts.SensorReading, now time.Time) (contracts.EnvironmentValue, error)
}
