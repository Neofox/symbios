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
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// WorldData is the installed definition and cold-start seed for one world.
// Terrain also supplies the static navigation input when restoring a checkpoint.
type WorldData struct {
	Manifest contracts.WorldManifest
	Entities []contracts.Entity
	Bundle   *world.Bundle
}

// LoadWorld reads the island seed and its installed asset bundle. Both the
// renderer and simulation use the asset directory's catalog and block export.
func LoadWorld(worldDir, assetDir string) (WorldData, error) {
	m, manifestBytes, err := readContract[contracts.WorldManifest](filepath.Join(worldDir, "manifest.json"))
	if err != nil {
		return WorldData{}, err
	}
	if m.ProtocolVersion != contracts.CurrentProtocolVersion {
		return WorldData{}, fmt.Errorf("runtime: manifest protocol %s, runtime speaks %s", m.ProtocolVersion, contracts.CurrentProtocolVersion)
	}
	entities, err := readEntities(filepath.Join(worldDir, "entities.json"))
	if err != nil {
		return WorldData{}, err
	}
	catalog, catalogBytes, err := readContract[contracts.AssetManifest](filepath.Join(assetDir, "manifest.json"))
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
	id := bundleID(world.NavigationRulesVersion, manifestBytes, raw, catalogBytes)
	bundle, err := world.NewBundle(m, catalog, start, id)
	if err != nil {
		return WorldData{}, fmt.Errorf("runtime: bundle %s: %w", assetDir, err)
	}
	return WorldData{Manifest: m, Entities: entities, Bundle: bundle}, nil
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
