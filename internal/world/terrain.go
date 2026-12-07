package world

import (
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"

	"symbios/generated/go/contracts"
)

// NavigationRulesVersion identifies the interpretation of the three static input files.
const NavigationRulesVersion = "symbios-navigation-v1"

// Directions also define the stable tie-break order for equally short routes.
type direction uint8

const (
	noDirection direction = iota
	north
	east
	south
	west
)

var offsets = [...]contracts.GridCoord{north: {Z: -1}, east: {X: 1}, south: {Z: 1}, west: {X: -1}}

func directionOf(d contracts.TerrainDir) direction {
	switch d {
	case "n":
		return north
	case "e":
		return east
	case "s":
		return south
	case "w":
		return west
	default:
		return noDirection
	}
}

func adjacent(c contracts.GridCoord, d direction, steps int64) contracts.GridCoord {
	return contracts.GridCoord{X: c.X + offsets[d].X*steps, Z: c.Z + offsets[d].Z*steps}
}

func opposite(d direction) direction { return (d-1+2)%4 + 1 }
func alongX(d direction) bool        { return d == east || d == west }

type terrainCell struct {
	height, deckHeight int8 // height steps, within terrain v3's [-8, 96]
	ramp, deck         direction
	water, path        bool
	blocked            bool  // catalog footprints of static props only
	edges              uint8 // cardinal walking edges after static indexing
}

type assetFootprint struct {
	size   contracts.GridFootprint
	blocks bool
	top    float64 // pivot-space metres
}

// Terrain is immutable and shareable between states using the same static bundle.
type Terrain struct {
	bundleID string
	manifest contracts.WorldManifest
	cells    []terrainCell
	sea      float64
	assets   map[contracts.Slug]assetFootprint
	ponds    map[string][]int64
}

// NewTerrain builds the navigation indices from structurally validated inputs.
// bundleID identifies the exact input bytes; the runtime computes it from the original file bytes.
func NewTerrain(m contracts.WorldManifest, data contracts.TerrainData, catalog contracts.AssetManifest, bundleID string) (*Terrain, error) {
	if len(bundleID) != 64 {
		return nil, fmt.Errorf("world: expected a SHA-256 terrain bundle ID")
	}
	if _, err := hex.DecodeString(bundleID); err != nil {
		return nil, fmt.Errorf("world: invalid terrain bundle ID: %w", err)
	}
	s, g := m.Spatial, data.WorldGrid
	if data.Version != 3 || s.GridWidth != data.GridWidth || s.GridDepth != data.GridDepth ||
		g.GridWidth != s.GridWidth || g.GridDepth != s.GridDepth || g.Origin != data.Origin ||
		s.Origin != (contracts.Vec3{X: data.Origin.X, Y: data.Origin.Y, Z: data.Origin.Z}) ||
		s.CellSizeMeters != data.CellSizeMeters || s.HeightStepMeters != data.HeightStepMeters {
		return nil, fmt.Errorf("world: terrain format, grid or units disagree with the world manifest")
	}
	if s.GridWidth < 1 || s.GridWidth > 4096 || s.GridDepth < 1 || s.GridDepth > 4096 ||
		int64(len(data.Heights)) != s.GridWidth*s.GridDepth || len(data.Surface) != len(data.Heights) {
		return nil, fmt.Errorf("world: terrain arrays must match the grid dimensions")
	}
	voxelsPerCell := s.CellSizeMeters / s.VoxelSizeMeters
	if catalog.ManifestVersion != m.AssetManifestVersion || catalog.VoxelSizeMeters != s.VoxelSizeMeters ||
		s.CellSizeMeters <= 0 || s.HeightStepMeters <= 0 || s.VoxelSizeMeters <= 0 || voxelsPerCell != math.Trunc(voxelsPerCell) {
		return nil, fmt.Errorf("world: catalog version or spatial units do not match")
	}

	// Own the manifest, including nested recipes and action ranges, so changes
	// to a caller's decoded inputs cannot change the bundle's meaning.
	rawManifest, err := json.Marshal(m, json.FormatNilSliceAsNull(true))
	if err != nil {
		return nil, err
	}
	t := &Terrain{bundleID: bundleID, cells: make([]terrainCell, len(data.Heights)), sea: data.SeaLevelMeters,
		assets: make(map[contracts.Slug]assetFootprint), ponds: make(map[string][]int64)}
	if err := json.Unmarshal(rawManifest, &t.manifest); err != nil {
		return nil, err
	}
	if !t.inside(m.Placement.Min) || !t.inside(m.Placement.Max) ||
		m.Placement.Min.X > m.Placement.Max.X || m.Placement.Min.Z > m.Placement.Max.Z {
		return nil, fmt.Errorf("world: placement rectangle outside grid or inverted")
	}
	for _, asset := range catalog.Assets {
		if _, dup := t.assets[asset.AssetID]; dup {
			return nil, fmt.Errorf("world: duplicate catalog asset %s", asset.AssetID)
		}
		t.assets[asset.AssetID] = assetFootprint{asset.Footprint, asset.BlocksNavigation, asset.BoundsMeters.Max.Y}
	}
	for _, recipe := range m.Recipes {
		if id := recipe.StationAssetID; id != nil {
			if _, ok := t.assets[*id]; !ok {
				return nil, fmt.Errorf("world: unknown station asset %s", *id)
			}
		}
	}
	for i, h := range data.Heights {
		if h < -8 || h > 96 || data.Surface[i] < 0 || data.Surface[i] > 14 {
			return nil, fmt.Errorf("world: invalid v3 height or surface at cell %d", i)
		}
		t.cells[i] = terrainCell{height: int8(h), path: data.Surface[i] == 4} // v3 surface table: path = 4
	}
	if err := t.indexWater(data.Ponds); err != nil {
		return nil, err
	}
	if err := t.indexCrossings(data.Ramps, data.Bridges); err != nil {
		return nil, err
	}
	for _, p := range data.Props {
		footprint, err := t.pivotFootprint(contracts.Slug(p.AssetID), p.X, p.Z, contracts.QuarterTurns(p.Rotation))
		if err != nil {
			return nil, fmt.Errorf("world: prop %s: %w", p.AssetID, err)
		}
		for c := range footprint.cells {
			t.cells[t.index(c)].blocked = true
		}
	}
	t.indexEdges()
	return t, nil
}

func (t *Terrain) indexWater(ponds []contracts.TerrainPond) error {
	for _, p := range ponds {
		if _, dup := t.ponds[p.ID]; dup {
			return fmt.Errorf("world: duplicate pond ID %s", p.ID)
		}
		t.ponds[p.ID] = append([]int64(nil), p.Cells...)
		for _, i := range p.Cells {
			if i < 0 || i >= int64(len(t.cells)) || t.cells[i].water {
				return fmt.Errorf("world: pond %s cell %d outside grid or already occupied by water", p.ID, i)
			}
			if t.meters(t.cells[i].height) >= p.LevelMeters {
				return fmt.Errorf("world: pond %s cell %d bed above or level with water", p.ID, i)
			}
			t.cells[i].water = true
		}
	}
	// Build every water mask first: neighboring bodies can share a bank or waterfall.
	for _, p := range ponds {
		for _, i := range p.Cells {
			for dir := north; dir <= west; dir++ {
				c := adjacent(t.coord(int(i)), dir, 1)
				if !t.inside(c) {
					continue // the grid edge is open
				}
				cell := t.cells[t.index(c)]
				h := t.meters(cell.height)
				if !cell.water && h < p.LevelMeters && !(h < t.sea && p.LevelMeters >= t.sea) {
					return fmt.Errorf("world: pond %s leaks into cell %v", p.ID, c)
				}
			}
		}
	}
	return nil
}

func (t *Terrain) indexCrossings(ramps []contracts.TerrainRamp, bridges []contracts.TerrainBridge) error {
	for _, r := range ramps {
		d := directionOf(r.Dir)
		lo := contracts.GridCoord{X: r.X, Z: r.Z}
		hi := adjacent(lo, d, 1)
		if d == noDirection || !t.inside(lo) || !t.inside(hi) {
			return fmt.Errorf("world: invalid ramp at %v facing %s", lo, r.Dir)
		}
		cell := &t.cells[t.index(lo)]
		if cell.ramp != noDirection || t.cells[t.index(hi)].height != cell.height+1 {
			return fmt.Errorf("world: duplicate ramp or wrong rise at %v", lo)
		}
		cell.ramp = d
	}
	for _, b := range bridges {
		d := directionOf(b.Dir)
		start := contracts.GridCoord{X: b.X, Z: b.Z}
		if d == noDirection || b.Length < 1 || b.Length > int64(len(t.cells)) || b.Deck < -8 || b.Deck > 96 {
			return fmt.Errorf("world: invalid bridge at %v", start)
		}
		for j := int64(-1); j <= b.Length; j++ {
			c := adjacent(start, d, j)
			if !t.inside(c) {
				return fmt.Errorf("world: bridge at %v extends beyond grid", start)
			}
			cell := &t.cells[t.index(c)]
			if j == -1 || j == b.Length {
				if !t.dry(*cell) || int64(cell.height) != b.Deck {
					return fmt.Errorf("world: bridge bank at %v must be dry at deck height", c)
				}
				continue
			}
			if cell.deck != noDirection || int64(cell.height) >= b.Deck {
				return fmt.Errorf("world: overlapping deck or ground at bridge cell %v", c)
			}
			cell.deck, cell.deckHeight = d, int8(b.Deck)
		}
	}
	return nil
}

func (t *Terrain) indexEdges() {
	for i, cell := range t.cells {
		if !t.walkable(cell) {
			continue
		}
		from := t.coord(i)
		for d := north; d <= west; d++ {
			to := adjacent(from, d, 1)
			if !t.inside(to) {
				continue
			}
			other := t.cells[t.index(to)]
			if !t.walkable(other) || (cell.deck != noDirection && alongX(cell.deck) != alongX(d)) ||
				(other.deck != noDirection && alongX(other.deck) != alongX(d)) {
				continue
			}
			rise := int(other.walkLevel()) - int(cell.walkLevel())
			if rise == 0 || rise == 1 && cell.ramp == d || rise == -1 && other.ramp == opposite(d) {
				t.cells[i].edges |= 1 << d
			}
		}
	}
}

func (c terrainCell) walkLevel() int8 {
	if c.deck != noDirection {
		return c.deckHeight
	}
	return c.height
}

func (t *Terrain) dry(c terrainCell) bool { return !c.water && t.meters(c.height) >= t.sea }
func (t *Terrain) walkable(c terrainCell) bool {
	return !c.blocked && (c.deck != noDirection || t.dry(c))
}
func (t *Terrain) meters(steps int8) float64 {
	return t.manifest.Spatial.Origin.Y + float64(steps)*t.manifest.Spatial.HeightStepMeters
}
func (t *Terrain) index(c contracts.GridCoord) int {
	return int(c.Z*t.manifest.Spatial.GridWidth + c.X)
}
func (t *Terrain) coord(i int) contracts.GridCoord {
	w := int(t.manifest.Spatial.GridWidth)
	return contracts.GridCoord{X: int64(i % w), Z: int64(i / w)}
}
func (t *Terrain) inside(c contracts.GridCoord) bool {
	return c.X >= 0 && c.Z >= 0 && c.X < t.manifest.Spatial.GridWidth && c.Z < t.manifest.Spatial.GridDepth
}

// BundleID returns the content identity used by terrain-backed checkpoints.
func (t *Terrain) BundleID() string { return t.bundleID }

func (t *Terrain) matchesManifest(m contracts.WorldManifest) bool {
	return reflect.DeepEqual(t.manifest, m)
}

// CellAt converts world metres to a half-open grid cell.
func (t *Terrain) CellAt(x, z float64) (contracts.GridCoord, bool) {
	s := t.manifest.Spatial
	gx, gz := (x-s.Origin.X)/s.CellSizeMeters, (z-s.Origin.Z)/s.CellSizeMeters
	if !(gx >= 0 && gx < float64(s.GridWidth) && gz >= 0 && gz < float64(s.GridDepth)) {
		return contracts.GridCoord{}, false
	}
	return contracts.GridCoord{X: int64(math.Floor(gx)), Z: int64(math.Floor(gz))}, true
}

// GroundHeight samples bare terrain in metres, including its four stair treads.
func (t *Terrain) GroundHeight(x, z float64) (float64, bool) {
	c, ok := t.CellAt(x, z)
	if !ok {
		return 0, false
	}
	cell := t.cells[t.index(c)]
	h := t.meters(cell.height)
	if cell.ramp == noDirection {
		return h, true
	}
	s := t.manifest.Spatial
	f := (z-s.Origin.Z)/s.CellSizeMeters - float64(c.Z)
	if alongX(cell.ramp) {
		f = (x-s.Origin.X)/s.CellSizeMeters - float64(c.X)
	}
	tile := math.Floor(f * 4)
	if cell.ramp == north || cell.ramp == west {
		tile = 3 - tile
	}
	return h + (tile+1)*s.HeightStepMeters/4, true
}
