package world

import (
	"fmt"
	"reflect"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Bundle is immutable and shareable between states using the same static bundle.
type Bundle struct {
	bundleID    string
	static      []*cellBits
	startIndex  []*standPage
	start       *blocks.Volume
	props       []contracts.StaticProp
	scatterSeed int64
	manifest    contracts.WorldManifest
	cells       []terrainCell
	sea         float64
	assets      map[contracts.Slug]assetFootprint
	ponds       map[string][]int64
}

func NewBundle(m contracts.WorldManifest, terrain contracts.TerrainData, catalog contracts.AssetManifest, start contracts.BlockWorld, id string) (*Bundle, error) {
	if start.WorldID != m.WorldID || start.EventCursor != 0 || start.Epoch != nil {
		return nil, fmt.Errorf("world: block export must identify the manifest world at tick zero without an epoch")
	}
	for _, ch := range start.Chunks {
		if ch.Revision != 0 {
			return nil, fmt.Errorf("world: starting chunk %d has revision %d", ch.I, ch.Revision)
		}
	}
	b, err := newTerrainIndex(m, terrain, catalog, id)
	if err != nil {
		return nil, err
	}
	b.start, err = blocks.NewVolume(start, b.manifest.Blocks)
	if err != nil {
		return nil, err
	}
	b.props = slices.Clone(start.Props)
	b.scatterSeed = start.ScatterSeed
	if err := b.initIndex(); err != nil {
		return nil, err
	}
	return b, nil
}

// ID identifies the installed bytes and navigation rules.
func (t *Bundle) ID() string { return t.bundleID }

func (t *Bundle) MatchesManifest(m contracts.WorldManifest) bool {
	return reflect.DeepEqual(t.manifest, m)
}
