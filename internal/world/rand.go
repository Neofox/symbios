package world

import (
	"encoding/json/v2"
	"fmt"
	"math/rand/v2"
)

// Rand is the world's only source of randomness: a PCG generator whose full
// state is serializable, so checkpoints restore the exact sequence.
type Rand struct {
	pcg *rand.PCG
	r   *rand.Rand
}

// NewRand seeds a generator. The second PCG word is derived from the seed so a
// single manifest seed fully determines the stream.
func NewRand(seed uint64) *Rand {
	pcg := rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)
	return &Rand{pcg: pcg, r: rand.New(pcg)}
}

// Float64 returns a value in [0, 1).
func (g *Rand) Float64() float64 { return g.r.Float64() }

// IntN returns a value in [0, n). It panics if n <= 0.
func (g *Rand) IntN(n int) int { return g.r.IntN(n) }

// Uint64 returns a uniformly distributed value.
func (g *Rand) Uint64() uint64 { return g.r.Uint64() }

// MarshalBinary captures the generator state for checkpoints.
func (g *Rand) MarshalBinary() ([]byte, error) { return g.pcg.MarshalBinary() }

// UnmarshalBinary restores a state captured by MarshalBinary.
func (g *Rand) UnmarshalBinary(b []byte) error {
	if g.pcg == nil {
		g.pcg = &rand.PCG{}
		g.r = rand.New(g.pcg)
	}
	if err := g.pcg.UnmarshalBinary(b); err != nil {
		return fmt.Errorf("world: restore rng: %w", err)
	}
	return nil
}

func (g *Rand) clone() *Rand { pcg := *g.pcg; return &Rand{pcg: &pcg, r: rand.New(&pcg)} }

// The checkpoint encodes independent regional streams as base64 PCG state,
// the same encoding it uses for the world's main RNG.
func (g *Rand) MarshalJSON() ([]byte, error) {
	b, err := g.MarshalBinary()
	if err != nil {
		return nil, err
	}
	return json.Marshal(b)
}
func (g *Rand) UnmarshalJSON(data []byte) error {
	var b []byte
	if err := json.Unmarshal(data, &b); err != nil {
		return err
	}
	return g.UnmarshalBinary(b)
}
