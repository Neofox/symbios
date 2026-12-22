// Overlay-only check (plan 6, Task 8): stamping the cottage, the ruins and the
// rocks into the island changes nothing outside the stamped boxes. It compares
// the committed export with the export of 4d231fe, the island before plan 6.
//
//   - Every surviving prop keeps its ID, asset, x and z.
//   - The plants are identical, and so are the water bodies.
//   - Every cell outside the union of stamped boxes is identical: material and
//     wet bit.
//   - Exactly the converted props and no others are gone, and no prop is new.
//
// A stamped box spans its footprint's columns from bedrock to the stamp's top.
// The boxes are derived here from the old export, independently of the
// pipeline: each converted prop's footprint, centred on its pivot as the
// kernel's assetBox centres it, with its old height above the pivot's layer;
// and the cabin's footprint grown by the cottage's one-block roof overhang, 15
// blocks tall. The footprints and heights are those the template modules pin.
// Run it from the repository root:
//
//	o=$(mktemp)
//	printf '{"Replace":{"%s/internal/blocks/zz_confine_test.go":"%s/docs/superpowers/evidence/2026-12-21-plan6/_confine/confine_test.go"}}' "$PWD" "$PWD" > "$o"
//	go test -count=1 -overlay="$o" -run '^TestConfine$' -v ./internal/blocks

package blocks_test

import (
	"bytes"
	"compress/gzip"
	"encoding/json/v2"
	"fmt"
	"io"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// The island before plan 6.
const confineBase = "4d231fe"

// The converted props: footprint width × depth at quarter turn 0, and height in
// blocks above the pivot's layer (assets/source/terrain/templates).
var converted = map[c.Slug][3]int{
	"prop.ruin_wall":       {6, 2, 4},
	"prop.watchtower_ruin": {10, 10, 14},
	"prop.ruined_arch":     {12, 4, 10},
	"prop.stone_altar":     {4, 2, 2},
	"prop.boulder":         {2, 2, 2},
	"prop.sea_stack":       {6, 6, 16},
}

// The cottage stands on the cabin's footprint, 15 blocks tall, with a roof
// overhang one block past it on every side.
const cottageHeight, cottageOverhang = 15, 1

func repoRoot(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func gitShow(t *testing.T, root, path string) []byte {
	t.Helper()
	cmd := exec.Command("git", "show", confineBase+":"+path)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git show %s:%s: %v", confineBase, path, err)
	}
	return out
}

func decodeWorld(t *testing.T, gz []byte) c.BlockWorld {
	t.Helper()
	r, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	w, err := c.Decode[c.BlockWorld](raw)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

// box is a stamped box: columns x0–x1, z0–z1, from bedrock to top.
type box struct {
	name                string
	x0, z0, x1, z1, top int
}

// cells decodes every chunk: material slugs and wet bits by chunk index.
func cells(t *testing.T, w c.BlockWorld) (map[int64][]c.BlockMaterialSlug, map[int64][]byte) {
	t.Helper()
	mats := map[int64][]c.BlockMaterialSlug{}
	wets := map[int64][]byte{}
	for _, ch := range w.Chunks {
		values, err := blocks.DecodeRuns(ch.Data, len(w.Materials))
		if err != nil {
			t.Fatal(err)
		}
		slugs := make([]c.BlockMaterialSlug, len(values))
		for i, v := range values {
			slugs[i] = w.Materials[v]
		}
		mats[ch.I] = slugs
		if ch.Wet != nil {
			if wets[ch.I], err = blocks.DecodeWet(*ch.Wet); err != nil {
				t.Fatal(err)
			}
		}
	}
	return mats, wets
}

func TestConfine(t *testing.T) {
	root := repoRoot(t)
	old := decodeWorld(t, gitShow(t, root, "assets/runtime/world/island.blocks.json.gz"))
	now, err := os.ReadFile(filepath.Join(root, "assets/runtime/world/island.blocks.json.gz"))
	if err != nil {
		t.Fatal(err)
	}
	cur := decodeWorld(t, now)
	var doc struct {
		Entities []c.Entity `json:"entities"`
	}
	if err := json.Unmarshal(gitShow(t, root, "worlds/island/entities.json"), &doc); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(old.Volume, cur.Volume) {
		t.Fatalf("volume %+v, was %+v", cur.Volume, old.Volume)
	}
	v := old.Volume
	X, Y, Z := int(v.Size.X), int(v.Size.Y), int(v.Size.Z)
	bm := v.BlockMeters

	// ---- The stamped boxes ----
	var boxes []box
	gone := map[c.SceneryID]bool{}
	for _, p := range old.Props {
		size, ok := converted[p.AssetID]
		if !ok {
			continue
		}
		gone[p.ID] = true
		w, d := size[0], size[1]
		if p.Rotation%2 == 1 {
			w, d = d, w
		}
		x := int(math.Floor((p.X-v.Origin.X)/bm - float64(w)/2 + 0.5))
		z := int(math.Floor((p.Z-v.Origin.Z)/bm - float64(d)/2 + 0.5))
		layer := (p.Y - v.Origin.Y) / bm
		if layer != math.Trunc(layer) {
			t.Fatalf("%s stands off the block grid", p.ID)
		}
		boxes = append(boxes, box{fmt.Sprintf("%s %s", p.ID, p.AssetID), x, z, x + w - 1, z + d - 1, int(layer) + size[2] - 1})
	}
	cabins := 0
	for _, e := range doc.Entities {
		if e.AssetID != "structure.cabin.small" {
			continue
		}
		cabins++
		con := e.Construction
		w, d := int(con.Footprint.Width), int(con.Footprint.Depth)
		if con.Rotation%2 == 1 {
			w, d = d, w
		}
		x, z := int(con.Anchor.X), int(con.Anchor.Z)
		o := cottageOverhang
		boxes = append(boxes, box{"cottage on " + string(e.ID), x - o, z - o, x + w - 1 + o, z + d - 1 + o, int(con.Anchor.Y) + cottageHeight - 1})
	}
	if cabins != 1 || len(gone) != 40 {
		t.Fatalf("%d cabins and %d converted props at %s, want 1 and 40", cabins, len(gone), confineBase)
	}
	// By column: the highest stamped layer, or -1.
	top := make([]int, X*Z)
	for i := range top {
		top[i] = -1
	}
	for _, b := range boxes {
		for z := b.z0; z <= b.z1; z++ {
			for x := b.x0; x <= b.x1; x++ {
				if x < 0 || z < 0 || x >= X || z >= Z {
					t.Fatalf("%s leaves the volume", b.name)
				}
				top[x+X*z] = max(top[x+X*z], b.top)
			}
		}
	}

	// ---- Props ----
	byID := map[c.SceneryID]c.StaticProp{}
	for _, p := range cur.Props {
		byID[p.ID] = p
	}
	var errs []string
	for _, p := range old.Props {
		q, kept := byID[p.ID]
		switch {
		case gone[p.ID] && kept:
			errs = append(errs, fmt.Sprintf("converted prop %s %s is still in the export", p.ID, p.AssetID))
		case !gone[p.ID] && !kept:
			errs = append(errs, fmt.Sprintf("prop %s %s is gone", p.ID, p.AssetID))
		case kept && (q.AssetID != p.AssetID || q.X != p.X || q.Z != p.Z):
			errs = append(errs, fmt.Sprintf("prop %s is %s at %v,%v, was %s at %v,%v", p.ID, q.AssetID, q.X, q.Z, p.AssetID, p.X, p.Z))
		}
		delete(byID, p.ID)
	}
	for id, p := range byID {
		errs = append(errs, fmt.Sprintf("new prop %s %s", id, p.AssetID))
	}
	if len(cur.Props) != len(old.Props)-len(gone) {
		errs = append(errs, fmt.Sprintf("%d props, want %d", len(cur.Props), len(old.Props)-len(gone)))
	}

	// ---- Plants and water ----
	if !reflect.DeepEqual(cur.Plants, old.Plants) {
		errs = append(errs, fmt.Sprintf("the plants differ (%d now, %d before)", len(cur.Plants), len(old.Plants)))
	}
	if !reflect.DeepEqual(cur.Water, old.Water) {
		errs = append(errs, "the water bodies differ")
	}

	// ---- Cells outside the boxes ----
	oldMats, oldWet := cells(t, old)
	curMats, curWet := cells(t, cur)
	CX, CZ := X/16, Z/16
	n := CX * CZ * (Y / 16)
	changed, inside := 0, 0
	var first []string
	pairs := map[string]int{}
	at := func(m map[int64][]c.BlockMaterialSlug, i int64, cell int) c.BlockMaterialSlug {
		if s, ok := m[i]; ok {
			return s[cell]
		}
		return "air"
	}
	wet := func(m map[int64][]byte, i int64, cell int) bool {
		b, ok := m[i]
		return ok && b[cell>>3]&(1<<(cell&7)) != 0
	}
	for i := range int64(n) {
		cx, cz, cy := int(i)%CX, int(i)/CX%CZ, int(i)/(CX*CZ)
		for cell := range 4096 {
			a, b := at(oldMats, i, cell), at(curMats, i, cell)
			wa, wb := wet(oldWet, i, cell), wet(curWet, i, cell)
			if a == b && wa == wb {
				continue
			}
			x, z, y := cx*16+cell%16, cz*16+cell/16%16, cy*16+cell/256
			if y <= top[x+X*z] {
				inside++
				continue
			}
			changed++
			pairs[fmt.Sprintf("%s → %s", a, b)]++
			if len(first) < 20 {
				first = append(first, fmt.Sprintf("(%d, %d, %d) %s wet %t, was %s wet %t", x, y, z, b, wb, a, wa))
			}
		}
	}
	if changed > 0 {
		var tally []string
		for _, k := range slices.Sorted(maps.Keys(pairs)) {
			tally = append(tally, fmt.Sprintf("%s: %d", k, pairs[k]))
		}
		errs = append(errs, fmt.Sprintf("%d cells changed outside the stamped boxes (%s), first:\n  %s", changed, strings.Join(tally, ", "), strings.Join(first, "\n  ")))
	}
	if len(errs) > 0 {
		t.Fatalf("%d problems:\n%s", len(errs), strings.Join(errs, "\n"))
	}
	t.Logf("%d stamped boxes; %d cells changed inside them and none outside; %d props kept with their ids, %d converted props gone; %d plants and %d water bodies unchanged",
		len(boxes), inside, len(cur.Props), len(gone), len(cur.Plants), len(cur.Water))
}
