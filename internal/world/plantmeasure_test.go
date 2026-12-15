package world

import (
	"maps"
	"slices"
	"testing"

	c "symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

func BenchmarkLabCrowns(b *testing.B) {
	s := islandState(b)
	b.ReportAllocs()
	for b.Loop() {
		s.LabCrowns()
	}
}

// Compare the compact column index against direct XYZ membership in
// owner order, including the union across overlapping trees.
func TestLabCrownsOnIsland(t *testing.T) {
	s := islandState(t)
	got := s.LabCrowns()
	faces := map[c.BlockPos][]c.Slug{}
	counts := map[c.Slug]int64{}
	for _, p := range s.plants.Records {
		stage := s.bundle.species[p.Species].stages[p.Stage]
		b := cellOf(p.Support)
		_, col := s.fieldColumn(b.X, b.Z)
		if p.Stage == "withered" || stage.ShadePermille == 0 || len(col) == 0 || col[len(col)-1].bed != b {
			continue
		}
		r := int(stage.CanopyRadius)
		for dz := -r; dz <= r; dz++ {
			for dx := -r; dx <= r; dx++ {
				patch, col := s.fieldColumn(b.X+dx, b.Z+dz)
				if dx*dx+dz*dz > r*r || len(col) == 0 {
					continue
				}
				bed := col[len(col)-1].bed
				if bed.Y >= b.Y+int(stage.Height) || patch.zoneAt(bed) == nil {
					continue
				}
				pos := blockPos(int64(bed.X), int64(bed.Y), int64(bed.Z))
				if !slices.Contains(faces[pos], p.Species) {
					faces[pos] = append(faces[pos], p.Species)
					counts[p.Species]++
				}
			}
		}
	}
	if got.covered != int64(len(faces)) || !maps.Equal(got.counts, counts) {
		t.Fatalf("got union %d %v, want %d %v", got.covered, got.counts, len(faces), counts)
	}
	for pos, want := range faces {
		list := got.At(pos)
		if !slices.Equal(list, want) {
			t.Fatalf("at %v got %v, want %v", pos, list, want)
		}
		list[0] = "changed"
		if !slices.Equal(got.At(pos), want) {
			t.Fatal("At exposed a shared species list")
		}
		pos.Y--
		if got.At(pos) != nil {
			t.Fatal("wrong elevation", pos)
		}
	}
}

func TestLabCrownsShelter(t *testing.T) {
	s := canopyWorld(t, 540)
	face := s.plants.Records[0].Support
	if len(s.LabCrowns().At(face)) != 1 {
		t.Fatal("overlap should count the species once")
	}
	writeCell(s, Cell{1, 5, 1}, bt.Plank)
	crowns := s.LabCrowns()
	if crowns.At(face) != nil || crowns.covered != 2 || crowns.eligible != 3 {
		t.Fatal("roof must screen the bed, which remains eligible", crowns.covered, crowns.eligible)
	}
}

func TestLabBlockedExpansions(t *testing.T) {
	s := canopyWorld(t, 540)
	s.plants.Records[0].LimitingFactor = "blocked"
	s.plants.Records[2].LimitingFactor = "blocked"
	cadence := c.Tick((SoilSystem{}).Cadence(s))
	var owners []c.PlantKey
	for _, tick := range []c.Tick{0, cadence, cadence + 1} {
		s.Tick = tick
		err := s.LabBlockedExpansions(func(r c.LabVegetationTransfer) error {
			if _, err := c.Encode(r); err != nil {
				return err
			}
			if r.Tick != cadence || r.Count != 1 || r.Cause != "blocked" || r.Source != "stem" || r.Destination != "stem" {
				t.Fatalf("unexpected receipt %+v", r)
			}
			owners = append(owners, *r.OwnerID)
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(owners, []c.PlantKey{"ent_aaa", "ent_ccc"}) {
		t.Fatal(owners)
	}
}
