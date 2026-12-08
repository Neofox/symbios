package world

import (
	"encoding/hex"
	"encoding/json/v2"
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

	assets map[contracts.Slug]assetFootprint
}

func NewBundle(m contracts.WorldManifest, catalog contracts.AssetManifest, start contracts.BlockWorld, id string) (*Bundle, error) {
	if start.WorldID != m.WorldID || start.EventCursor != 0 || start.Epoch != nil {
		return nil, fmt.Errorf("world: block export must identify the manifest world at tick zero without an epoch")
	}
	for _, ch := range start.Chunks {
		if ch.Revision != 0 {
			return nil, fmt.Errorf("world: starting chunk %d has revision %d", ch.I, ch.Revision)
		}
	}
	if len(id) != 64 {
		return nil, fmt.Errorf("world: invalid bundle ID")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return nil, fmt.Errorf("world: invalid bundle ID: %w", err)
	}
	if catalog.ManifestVersion != m.AssetManifestVersion || catalog.VoxelSizeMeters != m.Blocks.VoxelMeters {
		return nil, fmt.Errorf("world: catalog version or voxel size mismatch")
	}
	lo, hi, extent := m.Placement.Min, m.Placement.Max, m.Blocks.Volume.Size
	if lo.X < 0 || lo.Y < 0 || lo.Z < 0 || hi.X >= extent.X || hi.Y >= extent.Y || hi.Z >= extent.Z ||
		lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z {
		return nil, fmt.Errorf("world: placement box must be ordered and inside the block volume")
	}
	b := &Bundle{bundleID: id, assets: make(map[contracts.Slug]assetFootprint, len(catalog.Assets))}
	raw, err := json.Marshal(m, json.FormatNilSliceAsNull(true))
	if err != nil {
		return nil, err
	}
	if err = json.Unmarshal(raw, &b.manifest); err != nil {
		return nil, err
	}
	for _, a := range catalog.Assets {
		if _, dup := b.assets[a.AssetID]; dup {
			return nil, fmt.Errorf("world: duplicate asset %s", a.AssetID)
		}
		b.assets[a.AssetID] = assetFootprint{a.Footprint, a.BlocksNavigation, a.BoundsMeters.Max.Y}
	}
	for _, recipe := range m.Recipes {
		if id := recipe.StationAssetID; id != nil {
			if _, ok := b.assets[*id]; !ok {
				return nil, fmt.Errorf("world: unknown station asset %s", *id)
			}
		}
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

const NavigationRulesVersion = "symbios-navigation-v2"

type assetFootprint struct {
	size   contracts.GridFootprint
	blocks bool
	top    float64
}

func rotated(size contracts.GridFootprint, turns contracts.QuarterTurns) contracts.GridFootprint {
	if turns%2 != 0 {
		size.Width, size.Depth = size.Depth, size.Width
	}
	return size
}
