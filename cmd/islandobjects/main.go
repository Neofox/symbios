// Command islandobjects builds the installed island's opening placed objects
// (plan 6) with the kernel's own placement shape, so tools/island-sync.ts
// writes into worlds/island/entities.json exactly the entities a place
// action would make.
//
//	go run ./cmd/islandobjects -manifest worlds/island/manifest.json -catalog assets/runtime/manifest.json < objects.jsonl
//
// Each stdin line is {"entityId", "itemType", "cell", "rotation"}. Stdout is
// one Entity per line, in input order. The shape reads only the manifest and
// the catalog, so the objects are built over an all-air volume.
package main

import (
	"bufio"
	"encoding/json/v2"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/world"
)

// The bundle ID only identifies installed bytes; these objects never run.
const scratchBundle = "0000000000000000000000000000000000000000000000000000000000000000"

type object struct {
	EntityID c.EntityID     `json:"entityId"`
	ItemType c.Slug         `json:"itemType"`
	Cell     c.BlockPos     `json:"cell"`
	Rotation c.QuarterTurns `json:"rotation"`
}

func main() {
	manifest := flag.String("manifest", "worlds/island/manifest.json", "world manifest")
	catalog := flag.String("catalog", "assets/runtime/manifest.json", "asset catalog")
	flag.Parse()
	if err := run(*manifest, *catalog, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "islandobjects:", err)
		os.Exit(1)
	}
}

func run(manifestPath, catalogPath string, in io.Reader, out io.Writer) error {
	var m c.WorldManifest
	var cat c.AssetManifest
	for _, f := range []struct {
		path string
		v    c.Contract
	}{{manifestPath, &m}, {catalogPath, &cat}} {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			return err
		}
		if err := c.DecodeInto(raw, f.v); err != nil {
			return fmt.Errorf("%s: %w", f.path, err)
		}
	}
	b, err := world.NewBundle(m, cat, airWorld(m), scratchBundle)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(out)
	sc := bufio.NewScanner(in)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var o object
		if err := json.Unmarshal([]byte(line), &o, json.RejectUnknownMembers(true)); err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		e, err := b.PlacedObject(o.EntityID, c.PlaceParams{Kind: "place", ItemType: o.ItemType, Cell: o.Cell, Rotation: o.Rotation})
		if err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		data, err := c.Encode(e)
		if err != nil {
			return fmt.Errorf("line %d: %w", n, err)
		}
		w.Write(data)
		w.WriteByte('\n')
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return w.Flush()
}

// airWorld is the manifest's volume with no blocks, water, props or plants.
func airWorld(m c.WorldManifest) c.BlockWorld {
	v := m.Blocks.Volume
	w := c.BlockWorld{Format: 3, WorldID: m.WorldID, Volume: v, Chunks: []c.BlockChunk{}, Water: []c.WaterBody{},
		Props: []c.StaticProp{}, Plants: []c.PublicPlant{}}
	for _, mat := range m.Blocks.Materials {
		w.Materials = append(w.Materials, mat.Slug)
	}
	w.Fingerprint = blocks.WorldFingerprint(make([]string, v.Size.X*v.Size.Y*v.Size.Z/blocks.ChunkCells), nil, nil, nil, nil)
	return w
}
