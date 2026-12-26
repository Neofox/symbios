package runtime

import (
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// LoadWorld requires exact parity with the independently authored TS projection.
func TestW4Woodland(t *testing.T) {
	data, err := LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	s, err := world.NewState(data.Bundle, data.Entities)
	if err != nil {
		t.Fatal(err)
	}
	w, err := s.BlockWorld(nil)
	if err != nil {
		t.Fatal(err)
	}
	owners := map[c.PlantKey]c.PublicPlant{}
	stems := map[c.BlockPos]bool{}
	var adopted, named, duplicateStems, landmarks int
	for _, p := range w.Plants {
		if stems[p.Support] {
			duplicateStems++
		}
		stems[p.Support] = true
		owners[p.OwnerID] = p
		if strings.HasPrefix(string(p.OwnerID), "ent_") {
			named++
		} else {
			adopted++
		}
	}
	audit := []int{adopted, named, duplicateStems}
	if adopted != 1187 || named != 3 || duplicateStems != 0 {
		t.Fatal(audit)
	}
	for _, p := range w.Props {
		owner, ok := owners[c.PlantKey(p.ID)]
		landmark := p.AssetID == "flora.giant_mushroom" || p.AssetID == "prop.beehive_tree" || p.AssetID == "prop.flower_bank"
		if landmark {
			landmarks++
		}
		if (landmark || strings.HasPrefix(string(p.AssetID), "flora.")) && (!ok || owner.AssetID != p.AssetID || owner.Rotation != p.Rotation) {
			t.Fatal("lost variant", p.ID)
		}
	}
	if landmarks != 9 {
		t.Fatal(landmarks)
	}
	for i, k := range data.Manifest.Scenery {
		if k.Species != nil && *k.Species == "flora.pine" {
			other := c.Slug("flora.birch")
			data.Manifest.Scenery[i].Species = &other
			if _, err := NewLabWorld(data.Manifest, data.Entities, w, "../../assets/runtime"); err == nil || !strings.Contains(err.Error(), "has no stage for flora.pine.small") {
				t.Fatal("expected swapped stage rejection", err)
			}
			return
		}
	}
	t.Fatal("unbound pine")
}
