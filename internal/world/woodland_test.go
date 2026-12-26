package world

import (
	"testing"

	c "symbios/generated/go/contracts"
)

func TestW4WoodlandIndex(t *testing.T) {
	s := islandState(t)
	if len(s.plants.Records) != 1190 {
		t.Fatal("missing woodland", len(s.plants.Records))
	}
	pine, ok := s.plant("scn_000322") // dig-and-build.json clears it
	if !ok || pine.Stage != "young" || pine.AssetID != "flora.pine.small" {
		t.Fatal("scripted pine lost")
	}
	products, ms := pine.clearOffer(s.bundle.species[pine.Species])
	if ms != 6000 || len(products) != 2 || products[0] != stack("block.log", 2) || products[1] != stack("material.sapling", 1) {
		t.Fatal("scripted clear", products, ms)
	}
	ix := s.plantSpace()
	nav := blockNav(t, s)
	var intents []growthIntent
	for i, p := range s.plants.Records {
		if j, ok := s.bundle.propIndex(c.SceneryID(p.ID)); ok {
			want := s.bundle.propBoxes[j]
			// The flower bank's low foliage spreads past its central
			// 2×2 bed. Both rotations root at the original pivot.
			if p.Species == "flora.flower_bank" {
				width, depth := 6, 4
				if p.Rotation%2 != 0 {
					width, depth = depth, width
				}
				if want.blocking || want.max != (Cell{want.min.X + width - 1, want.min.Y + 1, want.min.Z + depth - 1}) {
					t.Fatal("changed flower bank model", p.ID, want)
				}
				x, z := want.min.X+width/2, want.min.Z+depth/2
				want.min.X, want.max.X = x-1, x
				want.min.Z, want.max.Z = z-1, z
			}
			// Both short models fit in one layer. Their Field Lab stages
			// reserve a second layer for growth over the same 2×2 base.
			if p.Species == "flora.herb" || p.Species == "flora.mushroom" {
				if want.blocking || want.max != (Cell{want.min.X + 1, want.min.Y, want.min.Z + 1}) {
					t.Fatal("changed crop footprint", p.ID, want)
				}
				want.max.Y++
				want.each(func(at Cell) {
					if !s.placementBlocked(blockPos(int64(at.X), int64(at.Y), int64(at.Z)), "") || at.Y == want.min.Y && !nav.Standable(at) {
						t.Errorf("%s: wrong crop occupancy at %v", p.ID, at)
					}
				})
			}
			if ix.boxes[i] != want {
				t.Errorf("%s opening collision %+v, want %+v", p.ID, ix.boxes[i], want)
			}
		}
		intents = append(intents, growthIntent{owner: p.ID, bed: cellOf(p.Support), box: ix.boxes[i]})
		base := p.Support
		base.Y++
		eye := blockCentreOf(s.volume.Spec(), base)
		eye.Y += s.volume.Spec().BlockMeters
		if !s.placementBlocked(base, "") || !s.visiblePivot(eye, s.plantPivot(p.ID, p.Support)) {
			t.Error("placement or sight", p.ID)
		}
	}
	for _, d := range s.reserveGrowth(intents) {
		if !d.allowed {
			t.Error("overlap", d.owner, d.box)
		}
	}
	s.Tick = c.Tick(SoilSystem{}.Cadence(s))
	var out StepOutput
	SoilSystem{}.Step(s, &out)
	if out.Err != nil {
		t.Fatal(out.Err)
	}
	var uptake int64
	for _, p := range s.plants.Records {
		if p.opening.CapacityML == 0 {
			t.Fatal("missing root sample", p.ID)
		}
		uptake += p.WaterUptakeML
	}
	if uptake != s.fields.UptakeML {
		t.Fatal("duplicate root debit", uptake, s.fields.UptakeML)
	}
}

// The garden fence surrounds the bed. Its single rectangular asset box
// must not reserve the soil inside it. Exercise the actual next-stage claim.
func TestW4WoodlandGarden(t *testing.T) {
	s := islandState(t)
	i, ok := s.plants.index("ent_000031")
	if !ok {
		t.Fatal("missing carrot")
	}
	p := &s.plants.Records[i]
	next := s.bundle.species[p.Species].stages["young"]
	g := growthIntent{bed: cellOf(p.Support), owner: p.ID, index: i, stage: next, box: s.plantBox(p, next)}
	if !s.reserveGrowth([]growthIntent{g})[0].allowed {
		t.Fatal("garden blocks carrot growth")
	}
	if err := s.reserveStage(g); err != nil || p.Stage != "young" {
		t.Fatal(p.Stage, err)
	}
	for i, prop := range s.bundle.props {
		if prop.AssetID != "prop.fence.garden" && !s.bundle.sceneryKind(i).BlocksBuilding {
			t.Fatal("lost building reservation", prop.ID)
		}
	}
}
