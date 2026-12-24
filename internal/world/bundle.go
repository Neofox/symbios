package world

import (
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// Bundle is immutable and shareable between states using the same static bundle.
type Bundle struct {
	bundleID      string
	static        []*cellBits // walking-blocking props, per chunk, none cleared
	startIndex    []*standPage
	startExposure []*cellBits
	start         *blocks.Volume
	props         []contracts.StaticProp // ascending by scenery ID
	propKinds     []int                  // index of each prop's kind in manifest.Scenery
	propBoxes     []blockBox             // each prop's block box, inside the volume

	workshop workshopCatalog
	supplies map[contracts.Slug]contracts.ResourceSupply
	species  map[contracts.Slug]*speciesProfile
	founders map[contracts.PlantKey]*contracts.PlantFounder

	// propsByChunk lists, ascending, the props whose box touches each chunk,
	// whether they block walking or not.
	propsByChunk [][]int32
	scatterSeed  int64
	manifest     contracts.WorldManifest

	// The liquids of the rules, ascending by material, and the start
	// volume's liquid index, built once and shared copy-on-write by every
	// state, with the start's candidate frontier cells (plan 5, W14).
	liquidSpecs    []liquidSpec
	liquidStart    *liquidIndex
	liquidFrontier []int32

	fields *fieldRules
	assets map[contracts.Slug]assetFootprint
	// animals holds the manifest's animal species by slug.
	animals map[contracts.Slug]contracts.AnimalSpecies
	// restorations says of each asset of an old thing which stage it is.
	restorations map[contracts.Slug]restorationStage
}

func NewBundle(m contracts.WorldManifest, catalog contracts.AssetManifest, start contracts.BlockWorld, id string) (*Bundle, error) {
	if len(id) != 64 {
		return nil, fmt.Errorf("world: invalid bundle ID")
	}
	if _, err := hex.DecodeString(id); err != nil {
		return nil, fmt.Errorf("world: invalid bundle ID: %w", err)
	}
	b, err := openingBundle(m, catalog, start)
	if err != nil {
		return nil, err
	}
	b.bundleID = id
	return b, nil
}

// The offline builder validates its template before an export ID exists.
func openingBundle(m contracts.WorldManifest, catalog contracts.AssetManifest, start contracts.BlockWorld) (*Bundle, error) {
	if m.ProtocolVersion != contracts.CurrentProtocolVersion {
		return nil, fmt.Errorf("world: manifest protocol %q unsupported, expected %q", m.ProtocolVersion, contracts.CurrentProtocolVersion)
	}
	if start.WorldID != m.WorldID || start.EventCursor != 0 || start.Epoch != nil {
		return nil, fmt.Errorf("world: block export must identify the manifest world at tick zero without an epoch")
	}
	if len(start.Chunks) > maxExportedChunks {
		return nil, fmt.Errorf("world: starting export has %d chunks, maximum %d", len(start.Chunks), maxExportedChunks)
	}
	for _, ch := range start.Chunks {
		if ch.Revision != 0 {
			return nil, fmt.Errorf("world: starting chunk %d has revision %d", ch.I, ch.Revision)
		}
	}
	if err := validateGeology(m); err != nil {
		return nil, err
	}
	if err := validateClimate(m.Climate, m.Blocks.Volume); err != nil {
		return nil, err
	}
	if catalog.ManifestVersion != m.AssetManifestVersion || catalog.VoxelSizeMeters != m.Blocks.VoxelMeters {
		return nil, fmt.Errorf("world: catalog version or voxel size mismatch")
	}
	lo, hi, extent := m.Placement.Min, m.Placement.Max, m.Blocks.Volume.Size
	if lo.X < 0 || lo.Y < 0 || lo.Z < 0 || hi.X >= extent.X || hi.Y >= extent.Y || hi.Z >= extent.Z ||
		lo.X > hi.X || lo.Y > hi.Y || lo.Z > hi.Z {
		return nil, fmt.Errorf("world: placement box must be ordered and inside the block volume")
	}
	b := &Bundle{assets: make(map[contracts.Slug]assetFootprint, len(catalog.Assets))}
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
	// Carried units are bounded by the actual contents, independent of the
	// slot count and its bonuses.
	if inv := m.Inventory; inv.Slots < 1 || inv.Slots > maxInventorySlots || inv.MaxStack < 1 || inv.MaxStack > maxInventoryUnits {
		return nil, fmt.Errorf("world: inventory rules %+v: want 1–64 slots and maxStack in 1–10000", inv)
	}
	if err := b.compileSupplies(); err != nil {
		return nil, err
	}
	if err := b.compileAnimals(); err != nil {
		return nil, err
	}
	if err := b.compileFields(); err != nil {
		return nil, err
	}
	b.start, err = blocks.NewVolume(start, b.manifest.Blocks)
	if err != nil {
		return nil, err
	}
	b.liquidSpecs = liquidSpecs(b.manifest.Blocks)
	if b.liquidStart, b.liquidFrontier, err = floodLiquids(b.start, b.liquidSpecs); err != nil {
		return nil, err
	}
	// Dig takes the material's digMillis and build_block the placed one's
	// (I7). ValidateRules gives every diggable material a digMillis; a
	// placeable one needs it too.
	dig, digs := b.manifestDefinition(contracts.ActionKindDig)
	build, builds := b.manifestDefinition(contracts.ActionKindBuildBlock)
	for _, mat := range b.manifest.Blocks.Materials {
		if digs && mat.Diggable && *mat.DigMillis > dig.MaxDurationMillis {
			return nil, fmt.Errorf("world: digging %s takes %d ms, longer than dig's %d", mat.Slug, *mat.DigMillis, dig.MaxDurationMillis)
		}
		if builds && mat.Placeable && mat.DigMillis == nil {
			return nil, fmt.Errorf("world: placeable %s has no digMillis, which build_block takes", mat.Slug)
		}
		if builds && mat.Placeable && *mat.DigMillis > build.MaxDurationMillis {
			return nil, fmt.Errorf("world: building %s takes %d ms, longer than build_block's %d", mat.Slug, *mat.DigMillis, build.MaxDurationMillis)
		}
	}
	b.props = slices.Clone(start.Props)
	if err := b.compileSpecies(); err != nil {
		return nil, err
	}
	b.scatterSeed = start.ScatterSeed
	if err := b.initScenery(); err != nil {
		return nil, err
	}
	if err := b.compileWorkshop(); err != nil {
		return nil, err
	}
	if err := b.checkTame(); err != nil {
		return nil, err
	}
	if err := b.compileRestorations(); err != nil {
		return nil, err
	}
	if err := b.checkUpkeep(); err != nil {
		return nil, err
	}
	if err := b.compileFinds(); err != nil {
		return nil, err
	}
	if err := b.initIndex(); err != nil {
		return nil, err
	}
	b.startExposure = make([]*cellBits, b.start.ChunkCount())
	for i := range b.startExposure {
		b.startExposure[i] = b.exposurePage(b.start, i)
	}
	// Fingerprint caches its first result. Populate it before concurrent
	// checkpoint restores can read or clone the shared starting volume.
	b.start.Fingerprint()
	return b, nil
}

// ID identifies the installed bytes and navigation rules.
func (t *Bundle) ID() string { return t.bundleID }

func (t *Bundle) MatchesManifest(m contracts.WorldManifest) bool {
	return reflect.DeepEqual(t.manifest, m)
}

const NavigationRulesVersion = "symbios-navigation-v3"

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

// validateClimate rejects what the schema subset cannot: repeated harmonic
// cycles and the narrower per-variable mean ranges, plus the winter
// cross checks when winter is enabled. Snow cover is published per patch on
// the world's patch grid, so a winter volume must start on a patch corner:
// its origin, in blocks, a multiple of the patch side on x and z.
func validateClimate(cl contracts.ClimateRules, v contracts.BlockVolumeSpec) error {
	for _, c := range []struct {
		name   string
		curve  contracts.ClimateCurve
		lo, hi int64
	}{{"temperature", cl.Temperature, -400, 500}, {"humidity", cl.Humidity, 0, 1000}} {
		if c.curve.Mean < c.lo || c.curve.Mean > c.hi {
			return fmt.Errorf("world: climate %s mean %d outside %d–%d", c.name, c.curve.Mean, c.lo, c.hi)
		}
		for i, h := range c.curve.Harmonics {
			if h.Cycles < 1 || h.Cycles > 2 {
				return fmt.Errorf("world: climate %s harmonic cycles %d, want 1 or 2", c.name, h.Cycles)
			}
			for _, prev := range c.curve.Harmonics[:i] {
				if prev.Cycles == h.Cycles {
					return fmt.Errorf("world: climate %s repeats harmonic cycles %d", c.name, h.Cycles)
				}
			}
		}
	}
	if w := cl.Winter; w.Enabled {
		if w.CoverDeepMm < w.CoverDustingMm {
			return fmt.Errorf("world: winter coverDeepMm %d below coverDustingMm %d", w.CoverDeepMm, w.CoverDustingMm)
		}
		if w.IceThawAboveDeciC < w.IceFreezeAtOrBelowDeciC {
			return fmt.Errorf("world: winter iceThawAboveDeciC %d below iceFreezeAtOrBelowDeciC %d", w.IceThawAboveDeciC, w.IceFreezeAtOrBelowDeciC)
		}
		x, z := int(math.Floor(v.Origin.X/v.BlockMeters)), int(math.Floor(v.Origin.Z/v.BlockMeters))
		if x&(patchSide-1) != 0 || z&(patchSide-1) != 0 {
			return fmt.Errorf("world: winter volume origin %d,%d blocks is not on the %d-block patch grid", x, z, patchSide)
		}
	}
	return nil
}
