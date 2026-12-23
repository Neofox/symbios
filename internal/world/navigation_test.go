package world

import (
	"encoding/json/v2"

	"os"

	"testing"

	"symbios/generated/go/contracts"
	bt "symbios/internal/blocks/blockstest"
)

const testBundleID = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func readWorldJSON[T any](t testing.TB, path string) T {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var data T
	if err = json.Unmarshal(raw, &data, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	return data
}

func flatInputs(size int) (contracts.WorldManifest, contracts.AssetManifest) {
	m := contracts.WorldManifest{
		ProtocolVersion: contracts.CurrentProtocolVersion, WorldID: "wld_test",
		Clock:      contracts.ClockRules{StepMillis: 100, BioStepMillis: 1000, DayLengthMillis: 86400000},
		Climate:    law1Climate(60, 40, 25),
		Vegetation: contracts.VegetationConfig{Species: []contracts.SpeciesProfile{}, Founders: []contracts.PlantFounder{}, SeedLots: []contracts.SeedLot{}},
		Soil:       contracts.SoilRules{Profiles: []contracts.SoilProfile{}},
		Blocks:     bt.Rules(size, size, size), AssetManifestVersion: "test",
		Inventory: contracts.InventoryRules{Slots: 16, MaxStack: 32},
		Placement: contracts.PlacementBounds{Max: contracts.BlockPos{X: int64(size - 1), Y: int64(size - 1), Z: int64(size - 1)}},
	}
	m.Workshop = flatWorkshop(m.Blocks)
	return m, contracts.AssetManifest{ManifestVersion: "test", VoxelSizeMeters: 0.0625}
}

// The flat test palette carries one item per dig yield or placeable block.
// The field fixtures also use mud and the carrot profile.
func flatWorkshop(blocks contracts.BlockRules) contracts.WorkshopRules {
	rules := contracts.WorkshopRules{
		Items: []contracts.ItemRule{},
		Tools: []contracts.ToolRule{}, Stations: []contracts.StationRule{}, Objects: []contracts.ObjectRule{},
	}
	seen := make(map[contracts.Slug]bool)
	add := func(item contracts.Slug) {
		if !seen[item] {
			rules.Items = append(rules.Items, contracts.ItemRule{ItemType: item})
			seen[item] = true
		}
	}
	add("material.mud")
	add("seed.carrot")
	for _, mat := range blocks.Materials {
		if mat.Placeable {
			add(contracts.Slug("block." + mat.Slug))
		}
		if mat.Yields != nil {
			add(*mat.Yields)
		}
	}
	return rules
}

func TestDynamicFootprintsFollowEntityChanges(t *testing.T) {
	s := islandState(t)
	reserved := func(box blockBox) bool {
		return s.placementBlocked(contracts.BlockPos{X: int64(box.min.X), Y: int64(box.min.Y), Z: int64(box.min.Z)}, "")
	}
	// The cottage's bed: 2 blocks wide and 3 deep at a half turn.
	bed := s.Entity("ent_000036")
	old, err := s.bundle.entityBox(*bed)
	if err != nil {
		t.Fatal(err)
	}
	if old.min != (Cell{237, 30, 278}) || old.max.X-old.min.X+1 != 2 || old.max.Z-old.min.Z+1 != 3 || !reserved(old) {
		t.Fatal(old)
	}
	bed.Construction.Anchor.X += 40
	bed.Construction.Rotation = 1
	moved, err := s.bundle.entityBox(*bed)
	if err != nil {
		t.Fatal(err)
	}
	if moved.min.X != old.min.X+40 || moved.max.X-moved.min.X+1 != 3 || reserved(old) || !reserved(moved) {
		t.Fatal("rotated occupancy did not move")
	}
	s.Remove(bed.ID)
	decor := s.Entity("ent_000031")
	box, err := s.bundle.entityBox(*decor)
	if err != nil {
		t.Fatal(err)
	}
	if box.blocking || !reserved(box) {
		t.Fatal("decoration must reserve placement")
	}
	decor.AssetID = "unknown.asset"
	if _, err := s.Navigation(); err == nil {
		t.Fatal("unknown asset accepted")
	}
}
