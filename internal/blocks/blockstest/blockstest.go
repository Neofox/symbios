// Package blockstest builds deterministic block worlds for Go tests.
package blockstest

import (
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

const (
	Air     uint16 = 0
	Bedrock uint16 = 1
	Water   uint16 = 2
	Grass   uint16 = 3
	Dirt    uint16 = 9
	Stone   uint16 = 13
	Plank   uint16 = 19
)

func root() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		next := filepath.Dir(dir)
		if next == dir {
			panic("no repository root")
		}
		dir = next
	}
}
func manifest() c.WorldManifest {
	b, err := os.ReadFile(filepath.Join(root(), "worlds/island/manifest.json"))
	if err != nil {
		panic(err)
	}
	m, err := c.Decode[c.WorldManifest](b)
	if err != nil {
		panic(err)
	}
	return m
}
func Island(t testing.TB) (c.WorldManifest, c.BlockWorld) {
	t.Helper()
	f, err := os.Open(filepath.Join(root(), "assets/runtime/world/island.blocks.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	data, err := io.ReadAll(g)
	if err != nil {
		t.Fatal(err)
	}
	w, err := c.Decode[c.BlockWorld](data)
	if err != nil {
		t.Fatal(err)
	}
	return manifest(), w
}

// Rules is the island's block rules over an x × y × z volume at the origin,
// except water's liquid, which is SyntheticWaterLiquid: synthetic liquid
// worlds keep the rules their scenarios were built on, whatever spill head
// the island installs.
func Rules(x, y, z int) c.BlockRules {
	r := manifest().Blocks
	r.Volume.Origin = c.Vec3{}
	r.Volume.Size = c.BlockExtent{X: int64(x), Y: int64(y), Z: int64(z)}
	r.Materials = append([]c.BlockMaterial(nil), r.Materials...)
	for i, m := range r.Materials {
		if m.Slug == "water" && m.Liquid != nil {
			r.Materials[i].Liquid = SyntheticWaterLiquid()
		}
	}
	return r
}

// W6Climate gives m the fieldlab climate, W6's with winter off, and clears
// its species' winter traits (dormancy, deciduous, bare-crown shade), which
// need winter. The installed island has winter since W2.2; synthetic worlds
// built on its manifest whose scenarios assume W6's mild opening (rain,
// germination, warm soil) take this climate.
func W6Climate(t testing.TB, m *c.WorldManifest) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root(), "worlds/fieldlab/manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	lab, err := c.Decode[c.WorldManifest](b)
	if err != nil {
		t.Fatal(err)
	}
	m.Climate = lab.Climate
	m.Vegetation.Species = slices.Clone(m.Vegetation.Species)
	for i := range m.Vegetation.Species {
		sp := &m.Vegetation.Species[i]
		sp.Dormancy, sp.Deciduous, sp.BareShadePermille = c.Dormancy{}, false, 0
	}
}

// SyntheticWaterLiquid is plan 5's L1 water (spill head 375 mm over a
// 125 mm minimum depth), the rules of every synthetic liquid world. The
// installed island runs spill head 125 since W2.2; its own tests read
// WaterLiquid.
func SyntheticWaterLiquid() *c.LiquidRules {
	return &c.LiquidRules{MinDepthMm: 125, SpillHeadMm: 375, LipLitersPerTick: 125, StepTicks: 5, Wets: true}
}
func World(r c.BlockRules, fill func(int, int, int) uint16, wet func(int, int, int) bool, water []c.WaterBody) c.BlockWorld {
	w := c.BlockWorld{Format: 3, Plants: []c.PublicPlant{}, WorldID: "wld_island", Volume: r.Volume, Water: water, Chunks: []c.BlockChunk{}, Props: []c.StaticProp{}}
	if w.Water == nil {
		w.Water = []c.WaterBody{}
	}
	for _, m := range r.Materials {
		w.Materials = append(w.Materials, m.Slug)
	}
	var fps []string
	for cy := 0; cy < int(r.Volume.Size.Y); cy += 16 {
		for cz := 0; cz < int(r.Volume.Size.Z); cz += 16 {
			for cx := 0; cx < int(r.Volume.Size.X); cx += 16 {
				var data [blocks.ChunkCells]uint16
				var bits [blocks.WetBytes]byte
				for i := range data {
					x, y, z := cx+i%16, cy+i/256, cz+(i/16)%16
					if fill != nil {
						data[i] = fill(x, y, z)
					}
					if wet != nil && wet(x, y, z) {
						bits[i/8] |= 1 << uint(i%8)
					}
				}
				fp := blocks.ChunkFingerprint(data[:], bits[:])
				idx := len(fps)
				fps = append(fps, fp)
				if fp != blocks.AirFingerprint() {
					ch := c.BlockChunk{I: int64(idx), Data: blocks.EncodeRuns(data[:]), Fingerprint: fp}
					if s := blocks.EncodeWet(bits[:]); s != "" {
						ch.Wet = &s
					}
					w.Chunks = append(w.Chunks, ch)
				}
			}
		}
	}
	w.Fingerprint = blocks.WorldFingerprint(fps, w.Water, w.Props, w.Plants, nil)
	return w
}

// Reseal recalculates the digest after authoring a test world's props or plants.
func Reseal(w *c.BlockWorld) {
	s := w.Volume.Size
	fps := make([]string, s.X*s.Y*s.Z/blocks.ChunkCells)
	for _, ch := range w.Chunks {
		fps[ch.I] = ch.Fingerprint
	}
	w.Fingerprint = blocks.WorldFingerprint(fps, w.Water, w.Props, w.Plants, nil)
}

// WaterLiquid is a fresh copy of water's liquid rules (plan 5, L1), as the
// island manifest carries them.
func WaterLiquid() *c.LiquidRules {
	for _, m := range manifest().Blocks.Materials {
		if m.Slug == "water" && m.Liquid != nil {
			l := *m.Liquid
			return &l
		}
	}
	panic("the island manifest has no water liquid")
}

// ContactWet is the wet function of contact wetness (plan 5, W8) for a world
// filled by fill: a cell is wet when its material is wettable and a
// face-neighbour inside the volume holds a liquid that wets. Pass it as
// World's wet function so a test world meets ValidateWorld's last step.
func ContactWet(r c.BlockRules, fill func(x, y, z int) uint16) func(x, y, z int) bool {
	size := r.Volume.Size
	wets := func(x, y, z int) bool {
		if x < 0 || y < 0 || z < 0 || int64(x) >= size.X || int64(y) >= size.Y || int64(z) >= size.Z {
			return false
		}
		l := r.Materials[fill(x, y, z)].Liquid
		return l != nil && l.Wets
	}
	return func(x, y, z int) bool {
		if !r.Materials[fill(x, y, z)].Wettable {
			return false
		}
		return wets(x-1, y, z) || wets(x+1, y, z) || wets(x, y-1, z) || wets(x, y+1, z) || wets(x, y, z-1) || wets(x, y, z+1)
	}
}
