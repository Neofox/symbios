package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json/v2"
	"fmt"
	"hash"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

const groundEnd = 180 * gardenDay

var groundArms = [...]string{"original", "layered", "peat-control", "peat-dig", "gravel-control", "gravel-dig"}

// Use the original terrain, clock, founders and reference supports, including
// the same two existing pond profiles. Only grass qualifies for the island's
// damp margins here. No sand means no depth-zero bank gravel deposit.
func groundPlans(seed uint64, end c.Tick) ([]*vegetationRun, error) {
	original, err := prepareVegetation("forest-basins", "single", seed, end, 3000)
	if err != nil {
		return nil, err
	}
	plans := []*vegetationRun{original}
	base, _, err := vegetationCase("forest-basins", "single", seed)
	if err != nil {
		return nil, err
	}
	start, err := runtime.LoadLabStart(base, labPath(layoutAssets))
	if err != nil {
		return nil, err
	}
	_, actors, err := runtime.LoadLabSeed(labPath("worlds/fieldlab"))
	if err != nil {
		return nil, err
	}
	l := terrain{manifest: base.Manifest, start: start.Blocks, indices: map[c.BlockMaterialSlug]uint16{}}
	island, _, err := runtime.LoadLabSeed(labPath("worlds/island"))
	if err != nil {
		return nil, err
	}
	for _, slug := range []c.BlockMaterialSlug{"peat", "gravel", "grey_clay", "limestone"} {
		mi := slices.IndexFunc(island.Blocks.Materials, func(p c.BlockMaterial) bool { return p.Slug == slug })
		si := slices.IndexFunc(island.Soil.Profiles, func(p c.SoilProfile) bool { return p.Material == slug })
		ii := slices.IndexFunc(island.Workshop.Items, func(p c.ItemRule) bool { return p.ItemType == "block."+c.Slug(slug) })
		if mi < 0 || si < 0 || ii < 0 {
			return nil, fmt.Errorf("missing island profile %s", slug)
		}
		mat, soil := island.Blocks.Materials[mi], island.Soil.Profiles[si]
		if slug == "peat" || slug == "gravel" {
			mat.Slug = "w5_" + slug
			soil.Material = mat.Slug
		}
		// Aliased materials keep the original dig yield. Their placeable items
		// follow the local palette name, with the same properties as on the island.
		item := island.Workshop.Items[ii]
		item.ItemType = "block." + c.Slug(mat.Slug)
		l.manifest.Workshop.Items = append(l.manifest.Workshop.Items, item)
		l.indices[mat.Slug] = uint16(len(l.start.Materials))
		l.start.Materials = append(l.start.Materials, mat.Slug)
		l.manifest.Blocks.Materials = append(l.manifest.Blocks.Materials, mat)
		l.manifest.Soil.Profiles = append(l.manifest.Soil.Profiles, soil)
	}
	for j := range l.manifest.Vegetation.Species {
		soils := &l.manifest.Vegetation.Species[j].AllowedSoils
		for _, alias := range [][2]c.BlockMaterialSlug{{"dirt", "w5_peat"}, {"clay", "grey_clay"}, {"gravel", "w5_gravel"}} {
			if slices.Contains(*soils, alias[0]) {
				*soils = append(*soils, alias[1])
			}
		}
	}
	if island.Geology == nil || len(island.Geology.Regions) == 0 || len(island.Geology.Regions[0].Layers) == 0 || len(actors) == 0 {
		return nil, fmt.Errorf("incomplete ground source")
	}
	region := island.Geology.Regions[0]
	region.Surfaces = []c.BlockMaterialSlug{"grass"}
	region.Layers[0].Material = "w5_peat"
	l.manifest.Geology = &c.GeologyConfig{
		Seed: island.Geology.Seed, FixedSurfaces: []c.BlockMaterialSlug{}, OutcropSurfaces: []c.BlockMaterialSlug{},
		Regions: []c.GeologyRegion{region}, Deposits: []c.GeologyDeposit{}, Protected: []c.GeologyBox{},
	}
	layered, err := world.GenerateGeology(l.manifest, start.AssetManifest, l.start, base.Entities)
	if err != nil {
		return nil, err
	}
	actor := actors[0]
	actor.Transform.Position = l.feet(13, 6, 9)
	for _, arm := range groundArms[1:] {
		var in runtime.LabInputs
		opening, entities := layered, base.Entities
		if arm != "layered" {
			entities = append(slices.Clone(entities), actor)
			v, err := blocks.NewVolume(opening, l.manifest.Blocks)
			if err != nil {
				return nil, err
			}
			soil, _, _ := strings.Cut(arm, "-")
			v.Set(15, 4, 9, l.indices[c.BlockMaterialSlug("w5_"+soil)])
			opening.Chunks, err = v.Chunks(nil)
			if err != nil {
				return nil, err
			}
			opening.Fingerprint = v.PublicFingerprint(opening.Props, opening.Plants, nil)
			if strings.HasSuffix(arm, "-dig") {
				commandAt(&in, l.manifest.WorldID, 1, c.ActionParams{DigParams: &c.DigParams{Cell: bed(15, 5, 9)}})
			}
		}
		d, err := runtime.NewLabWorld(l.manifest, entities, opening, labPath(layoutAssets))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", arm, err)
		}
		r, err := prepareVegetationRun("forest-basins", arm, d, in, end, 3000, original.report.Vegetation.Inputs.Regions)
		if err != nil {
			return nil, err
		}
		plans = append(plans, r)
	}
	return plans, nil
}

// Bind the entire design, including species, drainage, mask, poses,
// command and opening fingerprints. The only free input is climate seed.
func checkGround(plans []*vegetationRun, seed uint64) error {
	if len(plans) != len(groundArms) {
		return fmt.Errorf("incomplete ground matrix")
	}
	var inputs []any
	for _, r := range plans {
		m := r.data.Manifest
		if m.Seed != int64(seed) || len(r.in.Rain) != 0 {
			return fmt.Errorf("changed climate")
		}
		m.Seed = 0
		s, err := world.NewState(r.data.Bundle, r.data.Entities)
		if err != nil {
			return err
		}
		inputs = append(inputs, m, r.data.Entities, s.BlocksFingerprint(), r.in.Commands, r.report.Schedule, r.report.Vegetation.Inputs.Regions)
	}
	raw, err := json.Marshal(inputs, json.Deterministic(true))
	if err != nil {
		return err
	}
	if sum := digest(raw); sum != "54482e540a59c70ebb87729eb47b8cba5b2af42fc1cfe66a7ba9de9e33cea813" {
		return fmt.Errorf("changed ground design: %s", sum)
	}
	return nil
}

// Compare the decoded cells. A lateral exposure does not make a supporting
// bed. Count those faces separately from the caps, including underwater.
func groundChanges(plans []*vegetationRun, log io.Writer) error {
	var volumes []*blocks.Volume
	for _, r := range plans {
		start, err := runtime.LoadLabStart(r.data, labPath(layoutAssets))
		if err != nil {
			return err
		}
		v, err := blocks.NewVolume(start.Blocks, r.data.Manifest.Blocks)
		if err != nil {
			return err
		}
		volumes = append(volumes, v)
	}
	original, layered := volumes[0], volumes[1]
	var changed, sides int
	for z := range 32 {
		for x := range 48 {
			for y := range 32 {
				base, next := original.At(x, y, z), layered.At(x, y, z)
				if base != next {
					if original.Category(base) != "ground" || layered.Category(next) != "ground" || y == 31 || original.Category(original.At(x, y+1, z)) != "ground" {
						return fmt.Errorf("changed exposed top or non-ground at %d,%d,%d", x, y, z)
					}
					changed++
					for _, off := range [][2]int{{0, 1}, {0, -1}, {1, 0}, {-1, 0}} {
						a, b := x+off[0], z+off[1]
						if original.Inside(a, y, b) && original.Category(original.At(a, y, b)) != "ground" {
							sides++
						}
					}
				}
				for i, v := range volumes[2:] {
					if x == 15 && y == 4 && z == 9 {
						slug := c.BlockMaterialSlug("w5_peat")
						if i >= 2 {
							slug = "w5_gravel"
						}
						if plans[2+i].data.Manifest.Blocks.Materials[v.At(x, y, z)].Slug != slug {
							return fmt.Errorf("wrong buried bed")
						}
					} else if v.At(x, y, z) != next {
						return fmt.Errorf("changed valley")
					}
				}
			}
		}
	}
	if changed == 0 {
		return fmt.Errorf("no layers")
	}
	_, err := fmt.Fprintf(log, "changed=%d sideFaces=%d topOutcrops=0 cap=15,5,9 receiver=15,4,10\n", changed, sides)
	return err
}

type groundSurvey struct {
	arm                                                          string
	weather                                                      hash.Hash
	plants, rng                                                  c.LabDigest
	fields                                                       bytes.Buffer
	initial, wet                                                 [48 * 32]bool
	area, openingArea, edits, credits                            int
	pooled, initialPooled, capPooled, receiverPooled, downstream int64
}

func (a *groundSurvey) observe(s *world.State, events []c.WorldEvent) error {
	if s.Tick == 0 {
		plants, rng, err := s.LabPlantEvidence()
		if err != nil {
			return err
		}
		a.plants, a.rng = digest(plants), digest(rng)
		s.LabWetColumns(func(x, z int) { i := x + 48*z; a.wet[i], a.initial[i] = true, true; a.area++; a.openingArea++ })
		if a.area != 50 {
			return fmt.Errorf("expected two springs and 48 pond columns")
		}
		fmt.Fprintln(&a.fields, "tick,pooled,openingWet,capWet,receiverWet,capWaterUl,capCapacityMl,receiverWaterUl,receiverCapacityMl,capDepthMm,receiverDepthMm,weatherSHA256")
	}
	dig := strings.HasSuffix(a.arm, "-dig")
	for _, e := range events {
		b, inv := e.Payload.BlocksChangedEvent, e.Payload.InventoryChangedEvent
		if b != nil {
			for _, ch := range b.Changes {
				i := int(ch.B.X + 48*ch.B.Z)
				now := s.LabWetColumn(int(ch.B.X), int(ch.B.Z))
				if now != a.wet[i] {
					delta := 1
					if !now {
						delta = -1
					}
					a.wet[i] = now
					a.area += delta
					if a.initial[i] {
						a.openingArea += delta
					}
				}
			}
			if b.Cause == "flow" || b.Cause == "vegetation" {
				continue
			}
			if b.Cause != "dig" || len(b.Changes) != 1 || b.Changes[0].B != bed(15, 5, 9) || b.Changes[0].From != "grass" || b.Changes[0].To != "air" {
				return fmt.Errorf("unexpected edit at %d", s.Tick)
			}
			a.edits++
		} else if inv != nil {
			if inv.ItemType != "block.dirt" || inv.Delta != 1 || inv.QuantityAfter != 1 || inv.EntityID != "ent_gardener" {
				return fmt.Errorf("wrong cut yield")
			}
			a.credits++
		} else {
			continue
		}
		if !dig || e.Tick != 21 || e.CorrelationID == nil || *e.CorrelationID != "cmd_trial0000" {
			return fmt.Errorf("unexpected edit timing or correlation")
		}
	}
	if dig && s.Tick == 21 {
		if a.edits != 1 || a.credits != 1 || carried(s.Entity("ent_gardener"))["block.dirt"] != 1 {
			return fmt.Errorf("incomplete cut")
		}
	}
	if s.Tick%3000 != 0 && s.Tick != 21 {
		return nil
	}
	y, slug := 5, c.BlockMaterialSlug("grass")
	if dig && s.Tick >= 21 {
		y = 4
		soil, _, _ := strings.Cut(a.arm, "-")
		slug = c.BlockMaterialSlug("w5_" + soil)
	}
	site, down := s.LabGroundAt(world.Cell{X: 15, Y: y, Z: 9}), s.LabGroundAt(world.Cell{X: 15, Y: 4, Z: 10})
	if site.Material != slug || down.Material != "grass" || !site.HasSoil || !down.HasSoil {
		return fmt.Errorf("unexpected supports %s/%s at %d", site.Material, down.Material, s.Tick)
	}
	if s.Tick == 21 {
		return nil
	}
	var weather [4]c.Environment
	for i, id := range c.WeatherRegionValues {
		var ok bool
		weather[i], ok = s.EnvironmentForRegion(id)
		if !ok {
			return fmt.Errorf("missing region %s", id)
		}
	}
	raw, err := json.Marshal(weather)
	if err != nil {
		return err
	}
	forcing := digest(raw)
	a.weather.Write([]byte(forcing))
	if s.Tick > 0 {
		a.pooled += int64(a.area)
		a.initialPooled += int64(a.openingArea)
		if a.wet[15+48*9] {
			a.capPooled++
		}
		if a.wet[15+48*10] {
			a.receiverPooled++
		}
		a.downstream += (down.WaterML*1000 + down.WaterRemainderUL) / down.CapacityML
	}
	if s.Tick%gardenDay == 0 {
		n := 0
		s.LabWetColumns(func(x, z int) {
			if a.wet[x+48*z] {
				n++
			} else {
				n -= 1536
			}
		})
		if n != a.area {
			return fmt.Errorf("wet column index drift")
		}
	}
	fmt.Fprintf(&a.fields, "%d,%d,%d,%t,%t,%d,%d,%d,%d,%d,%d,%s\n", s.Tick, a.area, a.openingArea, a.wet[15+48*9], a.wet[15+48*10], site.WaterML*1000+site.WaterRemainderUL, site.CapacityML, down.WaterML*1000+down.WaterRemainderUL, down.CapacityML, site.DepthMM, down.DepthMM, forcing)
	return nil
}

type groundResult struct {
	plants, rng, weather, fields, report c.LabDigest
	forest                               string
}

func recordGround(r *vegetationRun, dir, arm string, log io.Writer) (groundResult, error) {
	var result groundResult
	a := groundSurvey{arm: arm, weather: sha256.New()}
	// Keep the expected inputs separate from the writer. Verify the
	// serialized report and its linked tables before comparing the arms.
	expected := *r
	expected.report.Vegetation = new(*r.report.Vegetation)
	expected.dir = dir
	r.dir, r.progress, r.observe = dir, log, a.observe
	if err := r.record(); err != nil {
		return result, err
	}
	if r.report.FirstViolation != nil || r.completed != len(r.in.Commands) {
		return result, fmt.Errorf("invalid trial: %+v", r.report.FirstViolation)
	}
	if err := writeEvidence(filepath.Join(dir, "fields.csv"), a.fields.Bytes()); err != nil {
		return result, err
	}
	if err := checkDigest(dir, "fields.csv", digest(a.fields.Bytes())); err != nil {
		return result, err
	}
	var daily bytes.Buffer
	csvOut := csv.NewWriter(&daily)
	data, err := os.ReadFile(filepath.Join(dir, "report.json"))
	if err != nil {
		return result, err
	}
	report, err := c.Decode[c.LabReport](data)
	if err != nil {
		return result, err
	}
	if report.Vegetation == nil || report.DurationTicks != expected.report.DurationTicks || report.SampleEveryTicks != 3000 || report.FirstViolation != nil {
		return result, fmt.Errorf("invalid recorded arm")
	}
	proof, err := verifyArm(&expected, report, csvOut)
	if err != nil {
		return result, err
	}
	csvOut.Flush()
	if err := csvOut.Error(); err != nil {
		return result, err
	}
	if err := writeEvidence(filepath.Join(dir, "daily.csv"), daily.Bytes()); err != nil {
		return result, err
	}
	result.forest = "partial"
	if r.report.DurationTicks == groundEnd {
		if !r.report.Passed || !r.report.Vegetation.Complete {
			return result, fmt.Errorf("incomplete trial")
		}
		result.forest = "pass"
		if err := proof.forest(); err != nil {
			result.forest = strings.ReplaceAll(err.Error(), "\n", ", ")
		}
	}
	normalized := report
	normalized.TicksPerSecond = 0
	raw, err := json.Marshal(normalized, json.Deterministic(true))
	if err != nil {
		return result, err
	}
	result.plants, result.rng, result.weather, result.fields, result.report = a.plants, a.rng, c.LabDigest(fmt.Sprintf("%x", a.weather.Sum(nil))), digest(a.fields.Bytes()), digest(raw)
	w, b := report.Water, report.Vegetation.Budget
	if _, err = fmt.Fprintf(log, "readings=%s infiltrationMl=%d drainageMl=%d pooled=%d openingPooled=%d capPooled=%d receiverPooled=%d downstreamMoistureSum=%d liveMass=%d nutrientLoss=%d gapBirths=%d floodDays=%d\n",
		arm, w.InfiltrationMl, w.DrainageMl, a.pooled, a.initialPooled, a.capPooled, a.receiverPooled, a.downstream, b.LiveMass, report.Nutrients.ExcavationLoss+b.ExcavatedNutrients+b.HarvestedNutrients+b.ExportedSeedNutrients, proof.gapBirths, proof.floodDays); err != nil {
		return result, err
	}
	_, err = fmt.Fprintf(log, "verified=%s rng=%s plants=%s weather=%s fields=%s report=%s events=%s final=%s\n", arm, result.rng, result.plants, result.weather, result.fields, result.report, report.Vegetation.EventDigest, report.FinalHash)
	return result, err
}

func runGround(seed uint64, end c.Tick, out string, log io.Writer) error {
	if end < 3000 || end > groundEnd || end%3000 != 0 {
		return fmt.Errorf("ecology ticks must be whole field intervals within three years")
	}
	plans, err := groundPlans(seed, end)
	if err != nil {
		return err
	}
	if err := checkGround(plans, seed); err != nil {
		return err
	}
	if err := groundChanges(plans, log); err != nil {
		return err
	}
	if out == "" {
		out, err = os.MkdirTemp("", "ground-*")
	} else {
		err = os.Mkdir(out, 0700)
	}
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(log, "ecology seed=%d end=%d out=%s\n", seed, end, out); err != nil {
		return err
	}
	var original groundResult
	for i, arm := range groundArms {
		dir := filepath.Join(out, arm)
		first, err := recordGround(plans[i], dir, arm, log)
		if err != nil {
			return fmt.Errorf("%s: %w", arm, err)
		}
		if i == 0 {
			original = first
		}
		if first.plants != original.plants || first.rng != original.rng || first.weather != original.weather {
			return fmt.Errorf("unmatched vegetation opening or weather")
		}
		fresh, err := groundPlans(seed, end)
		if err != nil {
			return err
		}
		if err := checkGround(fresh, seed); err != nil {
			return err
		}
		other := dir + "-repeat"
		second, err := recordGround(fresh[i], other, arm, log)
		if err != nil {
			return fmt.Errorf("%s repeat: %w", arm, err)
		}
		if first != second {
			return fmt.Errorf("diverged repeat %s", arm)
		}
		// Only release our own duplicate after checking every recorded digest.
		if err := os.Rename(filepath.Join(other, "report.json"), filepath.Join(dir, "repeat.json")); err != nil {
			return err
		}
		if err := os.RemoveAll(other); err != nil {
			return err
		}
		if _, err := fmt.Fprintf(log, "arm=%s repeat=exact forest=%s\n", arm, first.forest); err != nil {
			return err
		}
	}
	return nil
}
