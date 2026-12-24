package runtime

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/world"
)

// WorldData is the installed definition and cold-start seed for one world.
// Terrain also supplies the static navigation input when restoring a checkpoint.
type WorldData struct {
	Manifest contracts.WorldManifest
	Entities []contracts.Entity
	Bundle   *world.Bundle

	// Derived when binding the original bytes. A later lab download must
	// not mix another bundle or a changed catalog into this run.
	sourceID    string
	catalogHash [sha256.Size]byte
	fingerprint string
}

// LoadWorld reads the island seed and its installed asset bundle. Both the
// renderer and simulation use the asset directory's catalog and block export.
func LoadWorld(worldDir, assetDir string) (WorldData, error) {
	m, manifestBytes, err := readManifest(worldDir)
	if err != nil {
		return WorldData{}, err
	}
	entities, err := readEntities(filepath.Join(worldDir, "entities.json"))
	if err != nil {
		return WorldData{}, err
	}
	path := filepath.Join(assetDir, "world", strings.TrimPrefix(string(m.WorldID), "wld_")+".blocks.json.gz")
	raw, err := readBlockExport(path)
	if err != nil {
		return WorldData{}, fmt.Errorf("runtime: %s: %w", path, err)
	}
	start, err := contracts.Decode[contracts.BlockWorld](raw)
	if err != nil {
		return WorldData{}, fmt.Errorf("runtime: %s: %w", path, err)
	}
	if err := checkIslandSea(m.WorldID, start); err != nil {
		return WorldData{}, fmt.Errorf("runtime: %s: %w", path, err)
	}
	return bindWorld(m, entities, start, manifestBytes, raw, assetDir)
}

// LoadLabWorld is the installed world as World Lab runs it: nothing washes
// ashore there (ADR 0034), no tool wears out and no food goes off.
func LoadLabWorld(worldDir, assetDir string) (WorldData, error) {
	data, err := LoadWorld(worldDir, assetDir)
	if err != nil || data.Manifest.Finds == nil {
		return data, err
	}
	raw, err := readBlockExport(filepath.Join(assetDir, "world", strings.TrimPrefix(string(data.Manifest.WorldID), "wld_")+".blocks.json.gz"))
	if err != nil {
		return WorldData{}, err
	}
	start, err := contracts.Decode[contracts.BlockWorld](raw)
	if err != nil {
		return WorldData{}, err
	}
	withoutUpkeep(&data.Manifest)
	return NewLabWorld(data.Manifest, data.Entities, start, assetDir)
}

// withoutUpkeep leaves out what would change a recorded trip by itself: what
// washes ashore, tools that wear out, food that goes off and eggs (ADR 0036).
func withoutUpkeep(m *contracts.WorldManifest) {
	m.Finds = nil
	m.Workshop.Items = slices.Clone(m.Workshop.Items)
	for i := range m.Workshop.Items {
		m.Workshop.Items[i].Lasts, m.Workshop.Items[i].KeepsDays = nil, nil
	}
	m.Workshop.Spoiled = nil
	m.Animals = slices.Clone(m.Animals)
	for i := range m.Animals {
		m.Animals[i].Lays = nil
	}
}

func readManifest(dir string) (contracts.WorldManifest, []byte, error) {
	m, raw, err := readContract[contracts.WorldManifest](filepath.Join(dir, "manifest.json"))
	if err == nil && m.ProtocolVersion != contracts.CurrentProtocolVersion {
		err = fmt.Errorf("runtime: manifest protocol %s, runtime speaks %s", m.ProtocolVersion, contracts.CurrentProtocolVersion)
	}
	return m, raw, err
}

// LoadLabSeed reads the same validated seed files as LoadLabWorld, before
// the experiment chooses the dimensions and builds its terrain.
func LoadLabSeed(dir string) (contracts.WorldManifest, []contracts.Entity, error) {
	m, _, err := readManifest(dir)
	if err != nil {
		return m, nil, err
	}
	withoutUpkeep(&m)
	entities, err := readEntities(filepath.Join(dir, "entities.json"))
	return m, entities, err
}

// NewLabWorld binds a generated terrain export and seed to the shared catalog.
// The generated contract encodings are the original bytes of this layout.
func NewLabWorld(m contracts.WorldManifest, entities []contracts.Entity, start contracts.BlockWorld, assets string) (WorldData, error) {
	if m.ProtocolVersion != contracts.CurrentProtocolVersion {
		return WorldData{}, fmt.Errorf("runtime: incompatible lab protocol %s", m.ProtocolVersion)
	}
	manifest, err := contracts.Encode(m)
	if err != nil {
		return WorldData{}, err
	}
	raw, err := contracts.Encode(start)
	if err != nil {
		return WorldData{}, err
	}
	for _, e := range entities {
		if _, err := contracts.Encode(e); err != nil {
			return WorldData{}, err
		}
	}
	return bindWorld(m, entities, start, manifest, raw, assets)
}

func bindWorld(m contracts.WorldManifest, entities []contracts.Entity, start contracts.BlockWorld, manifestBytes, raw []byte, assetDir string) (WorldData, error) {
	catalog, catalogBytes, err := readContract[contracts.AssetManifest](filepath.Join(assetDir, "manifest.json"))
	if err != nil {
		return WorldData{}, err
	}
	id := bundleID(world.NavigationRulesVersion, manifestBytes, raw, catalogBytes)
	bundle, err := world.NewBundle(m, catalog, start, id)
	if err != nil {
		return WorldData{}, fmt.Errorf("runtime: bundle %s: %w", assetDir, err)
	}
	s, err := world.NewState(bundle, entities)
	if err != nil {
		return WorldData{}, err
	}
	opening, err := s.BlockWorld([]int{})
	if err != nil {
		return WorldData{}, err
	}
	if opening.Fingerprint != start.Fingerprint || !reflect.DeepEqual(opening.Plants, start.Plants) {
		return WorldData{}, fmt.Errorf("runtime: opening plant projection differs from block export")
	}
	return WorldData{Manifest: m, Entities: entities, Bundle: bundle, sourceID: id,
		catalogHash: sha256.Sum256(catalogBytes), fingerprint: start.Fingerprint}, nil
}

// islandSeaLevelMm is the installed island's sea surface. The generic block
// validators accept any level (shared vectors use others), so only the island
// loader pins it.
const islandSeaLevelMm = 375

func checkIslandSea(id contracts.WorldID, w contracts.BlockWorld) error {
	if id != "wld_island" {
		return nil
	}
	for _, b := range w.Water {
		if b.ID == "wb_sea" {
			if b.LevelMm != islandSeaLevelMm {
				return fmt.Errorf("island sea wb_sea is at %d mm, want %d mm", b.LevelMm, islandSeaLevelMm)
			}
			return nil
		}
	}
	return fmt.Errorf("island has no wb_sea body, want one at %d mm", islandSeaLevelMm)
}

func readContract[T contracts.Contract](path string) (T, []byte, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		var zero T
		return zero, nil, err
	}
	v, err := contracts.Decode[T](raw)
	if err != nil {
		return v, nil, fmt.Errorf("runtime: %s: %w", path, err)
	}
	return v, raw, nil
}

func readEntities(path string) ([]contracts.Entity, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc struct {
		Entities []jsontext.Value `json:"entities"`
	}
	if err := json.Unmarshal(raw, &doc, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("runtime: %s: %w", path, err)
	}
	if doc.Entities == nil {
		return nil, fmt.Errorf("runtime: %s: expected an entities array", path)
	}
	ents := make([]contracts.Entity, 0, len(doc.Entities))
	for i, e := range doc.Entities {
		ent, err := contracts.Decode[contracts.Entity](e)
		if err != nil {
			return nil, fmt.Errorf("runtime: %s: entities[%d]: %w", path, i, err)
		}
		ents = append(ents, ent)
	}
	return ents, nil
}

// bundleID binds the navigation rules and exact installed bytes in ADR 0011
// order. Each part has an unsigned 64-bit big-endian byte-length prefix.
func bundleID(rules string, manifest, startWorld, catalog []byte) string {
	h := sha256.New()
	for _, part := range [][]byte{[]byte(rules), manifest, startWorld, catalog} {
		var prefix [8]byte
		binary.BigEndian.PutUint64(prefix[:], uint64(len(part)))
		h.Write(prefix[:])
		h.Write(part)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func readBlockExport(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	g, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer g.Close()
	const limit = 32 << 20
	raw, err := io.ReadAll(io.LimitReader(g, limit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > limit {
		return nil, fmt.Errorf("uncompressed export exceeds %d bytes", limit)
	}
	return raw, nil
}

// LoadLabStart projects the untouched initial state, never a live download.
// The first preferred site with a field sample becomes the default probe.
// The viewer supplies the case identity before validating and serving it.
func LoadLabStart(data WorldData, assets string, preferred ...contracts.BlockPos) (contracts.LabStart, error) {
	var start contracts.LabStart
	catalog, raw, err := readContract[contracts.AssetManifest](filepath.Join(assets, "manifest.json"))
	if err != nil {
		return start, err
	}
	if data.Bundle == nil || data.Bundle.ID() != data.sourceID || !data.Bundle.MatchesManifest(data.Manifest) || sha256.Sum256(raw) != data.catalogHash {
		return start, fmt.Errorf("runtime: lab bundle, manifest or catalog changed")
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		return start, err
	}
	w, err := s.BlockWorld(nil)
	if err != nil {
		return start, err
	}
	if w.WorldID != data.Manifest.WorldID || w.Fingerprint != data.fingerprint {
		return start, fmt.Errorf("runtime: lab export changed")
	}
	if err := blocks.VerifyFingerprints(w); err != nil {
		return start, err
	}
	start = contracts.LabStart{Type: "lab_start", ProtocolVersion: contracts.CurrentProtocolVersion, BundleID: contracts.LabDigest(data.sourceID),
		Experiment: contracts.LabExperiment{CaseID: strings.TrimPrefix(string(w.WorldID), "wld_"), Arm: "single"}, DefaultSupport: labDefaultSupport(s, w, preferred),
		Manifest: data.Manifest, AssetManifest: catalog, Blocks: w}
	if _, err := contracts.Encode(start); err != nil {
		return contracts.LabStart{}, err
	}
	return start, nil
}

// Prefer a known trial site, then the highest center support. For hollow
// centers search only exported (nonempty) chunks, in stable export order.
// An entirely unsampled volume reports unknown at its in-volume center.
func labDefaultSupport(s *world.State, w contracts.BlockWorld, preferred []contracts.BlockPos) contracts.BlockPos {
	size := w.Volume.Size
	center := contracts.BlockPos{X: size.X / 2, Z: size.Z / 2}
	known := func(p contracts.BlockPos) bool {
		_, ok := s.FieldAt(world.Cell{X: int(p.X), Y: int(p.Y), Z: int(p.Z)})
		return ok
	}
	for _, p := range preferred {
		if known(p) {
			return p
		}
	}
	for y := size.Y - 1; y >= 0; y-- {
		p := contracts.BlockPos{X: center.X, Y: y, Z: center.Z}
		if known(p) {
			return p
		}
	}
	edge := w.Volume.ChunkSize
	nx, nz := size.X/edge, size.Z/edge
	for _, chunk := range w.Chunks {
		x0, y0, z0 := chunk.I%nx*edge, chunk.I/(nx*nz)*edge, chunk.I/nx%nz*edge
		for z := range edge {
			for x := range edge {
				for y := edge - 1; y >= 0; y-- {
					p := contracts.BlockPos{X: x0 + x, Y: y0 + y, Z: z0 + z}
					if known(p) {
						return p
					}
				}
			}
		}
	}
	return center
}
