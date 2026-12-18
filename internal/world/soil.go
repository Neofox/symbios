package world

import (
	"slices"

	"symbios/generated/go/contracts"
	"symbios/internal/blocks"
)

// SoilSystem samples the current weather on its own cadence. The water
// step can land between soil steps. It never changes their elapsed time.
// Law 5 adds winter: snowmelt into film, snow insulating the soil at 0 °C
// and frozen ground. Each of its rules is inert with winter disabled. Law 6
// adds baseflow: groundwater drains through seepage faces into pools and
// the sea (groundwater.go). Its root allocation also draws transpiration
// beside growth uptake, the plant rule of vegetation law 5
// (transpiration.go).
type SoilSystem struct{}

func (SoilSystem) Name() string { return "soil" }
func (SoilSystem) Spec() SystemSpec {
	return SystemSpec{Version: 6, After: []string{"rain"},
		Reads:  []Facet{FacetWeather, FacetBlocks, FacetLiquids, FacetEntities, FacetFields, FacetVegetation},
		Writes: []Facet{FacetFields, FacetVegetation}, Emits: []string{"snow_cover_changed"}}
}
func (SoilSystem) Cadence(s *State) int {
	return (WeatherSystem{}).Cadence(s)
}

func (SoilSystem) Dirty(s *State) []int {
	f := s.fields
	x := s.liquids.index
	var chunks []int
	for _, site := range f.Floor {
		chunks = append(chunks, x.chunkOf(site.Base))
	}
	// A dry zone can sleep at thermal equilibrium while its plant
	// continues to respond to drought.
	for i := range s.plants.Records {
		if bed, _, ok := s.rootBed(&s.plants.Records[i]); ok {
			chunks = append(chunks, x.chunkOf(bed))
		}
	}
	for _, key := range f.soilWork(s.soilForcing()) {
		i, _ := f.patchIndex(key)
		for _, a := range f.Patches[i].terrain {
			chunks = append(chunks, x.chunkOf(a.bed))
		}
	}
	if f.unflushedML > 0 || f.unflushedSnowML > 0 {
		for _, p := range f.Patches {
			for _, a := range p.terrain {
				if f.rainML(p, a.region) > 0 || f.snowML(p, a.region) > 0 {
					chunks = append(chunks, x.chunkOf(a.bed))
				}
			}
		}
	}
	for _, e := range x.byID {
		if x.liquidOf(e.slot) == s.bundle.fields.water && !fixedLevel(x.kindOf(e.slot)) {
			for _, ch := range x.chunksOf(e.slot) {
				chunks = append(chunks, int(ch.Chunk))
			}
		}
	}
	slices.Sort(chunks)
	return slices.Compact(chunks)
}

func (sys SoilSystem) Step(s *State, out *StepOutput) {
	step := contracts.Tick(sys.Cadence(s))
	if s.Tick < step || s.Tick%step != 0 {
		return
	}
	out.openingPlants = s.publicPlants()
	if out.Err = s.exchangeSoil(int64(step) * s.StepMillis); out.Err == nil {
		s.publishSnowCover(out)
	}
}

type soilForcing struct {
	Air   int64 `json:"air"`
	Light int64 `json:"light"`
}

func (s *State) soilForcing() [4]soilForcing {
	sky := s.CelestialAt(s.Tick)
	var out [4]soilForcing
	for i, r := range s.weather.Regions {
		out[i] = soilForcing{int64(r.TemperatureDeciC), int64(r.transmittedLight(sky)) / 4000}
	}
	return out
}

// Dry beds at their thermal target can skip identical forcing. Rain,
// geometry and neighbouring cell changes wake their patches directly. A
// patch holding snow never sleeps.
// A forcing change wakes all soil zones, skipping bare rock and empty land.
func (f *fieldState) soilWork(now [4]soilForcing) []patchKey {
	if now == f.LastSoil {
		return f.Active
	}
	return mergePatchKeys(f.Active, f.thermal)
}

func mergePatchKeys(a, b []patchKey) []patchKey {
	out := make([]patchKey, 0, len(a)+len(b))
	for len(a) > 0 && len(b) > 0 {
		c := comparePatch(a[0], b[0])
		switch {
		case c < 0:
			out = append(out, a[0])
			a = a[1:]
		case c > 0:
			out = append(out, b[0])
			b = b[1:]
		default:
			out = append(out, a[0])
			a, b = a[1:], b[1:]
		}
	}
	return append(append(out, a...), b...)
}

func (s *State) exchangeSoil(dtMS int64) error {
	f := s.fields
	if dtMS <= 0 {
		return nil
	}
	// The kernel interval is <=300999 ms. Bound intermediates for
	// callers integrating longer fixed-forcing windows as well.
	for dtMS > millisPerHour {
		if err := s.exchangeSoil(millisPerHour); err != nil {
			return err
		}
		dtMS -= millisPerHour
	}
	s.flushRain()
	now := s.soilForcing()
	f.detach()
	work := f.soilWork(now)
	f.LastSoil = now
	pass := s.beginSoilPass()
	s.tickFieldWork().SoilPatches += len(work)
	pages := make([]*fieldPatch, 0, len(work))
	for _, key := range work {
		i, _ := f.patchIndex(key)
		p := f.editPatch(i)
		pages = append(pages, p)
		s.meltSnow(p, now, dtMS)
		for j := range p.Zones {
			z := &p.Zones[j]
			if !s.zoneFrozen(z) {
				pass.absorb(p, z, dtMS)
			}
			z.relax(now[z.region], s.insulated(p, z), dtMS)
		}
	}

	s.sampleSeedBeds()
	if err := s.allocateRoots(dtMS); err != nil {
		return err
	}
	f.Active = f.Active[:0]
	for _, p := range pages {
		if s.evaporateLand(p, now, dtMS) {
			f.Active = append(f.Active, p.Key)
		}
	}
	// After land evaporation, so a zone ends the step at or above its stop.
	if err := s.transpire(); err != nil {
		return err
	}
	pass.evaporateWater(now, dtMS)
	pass.exchangeGroundwater(dtMS)
	s.seedSurface()
	return nil
}

func (pass *soilPass) absorb(p *fieldPatch, z *fieldZone, dtMS int64) {
	s := pass.s
	rate := s.bundle.fields.profiles[z.material].InfiltrationMmPerHour
	// At most 10000 mm/h * 250 mL/mm * 3600000 ms per wet
	// column. Never let a dry neighbour lend its infiltration area.
	carry := z.InfiltrationCarryML
	z.InfiltrationCarryML = 0
	for _, bed := range z.beds {
		if rate == 0 || z.spareML() <= pass.receiving[z.Bed] {
			break
		}
		s.tickFieldWork().ColumnInspections++
		i, film := slices.BinarySearchFunc(p.Beds, bed, compareBalance)
		source := Cell{bed.X, bed.Y + 1, bed.Z}
		b := s.liquids.index.slotAt(source)
		available := b != 0 && s.liquids.index.liquidOf(b) == s.bundle.fields.water && !fixedLevel(s.liquids.index.kindOf(b))
		if !film && !available {
			continue
		}
		n := rate*columnMLPerMM*dtMS + z.InfiltrationRemainder
		ml := min(z.spareML()-pass.receiving[z.Bed], n/millisPerHour+carry)
		z.InfiltrationRemainder = n % millisPerHour
		carry = 0
		if film {
			take := min(ml, p.Beds[i].FilmML)
			p.Beds[i].FilmML -= take
			z.WaterML += take
			s.fields.InfiltrationML += take
			ml -= take
		}
		if available && ml > 0 {
			pass.reserve(source, z, ml)
		}
	}
}

// zoneFrozen reports frozen ground: with winter enabled, a zone at or below
// 0 °C takes no infiltration, recharge or soil evaporation. Absorption sees
// the temperature before this step's relaxation, recharge and evaporation
// the temperature after it.
func (s *State) zoneFrozen(z *fieldZone) bool {
	return s.bundle.manifest.Climate.Winter.Enabled && z.TempDeciC <= 0
}

const heatScale = millisPerHour // signed 1/3,600,000 of a deci-degree

func (z *fieldZone) target(r soilForcing, insulated bool) int64 {
	if insulated {
		return 0 // the snowpack holds the soil at 0 °C
	}
	// 8 °C at full direct light over the entire connected zone.
	return r.Air + 80*r.Light*z.exposed/(1000*int64(len(z.beds)))
}

func (z *fieldZone) relax(r soilForcing, insulated bool, dtMS int64) {
	// One to four hours, linear in actual fill. A zone holds at
	// most 40 billion µL. Both products fit signed 64-bit counters.
	tau := millisPerHour + 3*millisPerHour*(z.WaterML*1000+z.WaterRemainderUL)/(z.capacityML*1000)
	change := (z.target(r, insulated)-z.TempDeciC)*dtMS*heatScale/tau + z.HeatRemainder
	z.TempDeciC += change / heatScale
	z.HeatRemainder = change % heatScale
}

// One demand per surface. At 30 °C in dry air a 0.25 m² column
// loses 200 mL/h in darkness and 600 mL/h in full daylight.
// Sheltered surfaces retain a quarter of the dark rate.
const evaporationScale = 4_000_000 * millisPerHour

func evaporation(temp, light, dry, dtMS int64, sheltered bool, rest *int64) int64 {
	exposure := 4 * (500 + light)
	if sheltered {
		exposure = 500
	}
	// 600 * 1000 * 6000 * 3600000 < 1.3e16
	n := min(600, max(0, temp+100))*dry*exposure*dtMS + *rest
	*rest = n % evaporationScale
	return n / evaporationScale
}

func (s *State) evaporateLand(p *fieldPatch, now [4]soilForcing, dtMS int64) bool {
	active := p.GroundML > 0 || p.GroundRemainderUL > 0 || len(p.Snow) > 0
	for j, surface := range p.terrain {
		s.tickFieldWork().ColumnInspections++
		bed := surface.bed
		if s.liquids.index.slotAt(Cell{bed.X, bed.Y + 1, bed.Z}) != 0 {
			active = active || surface.zone > 0
			continue // submerged ground gets no second demand
		}
		if s.snowCovered(p, bed) {
			continue
		}
		r := now[surface.region]
		temp := r.Air
		i, film := slices.BinarySearchFunc(p.Beds, bed, compareBalance)
		film = film && p.Beds[i].FilmML > 0
		var z *fieldZone
		if !film {
			if surface.zone == 0 {
				continue
			}
			z = &p.Zones[surface.zone-1]
			if z.WaterML == 0 || s.zoneFrozen(z) {
				continue
			}
			temp = z.TempDeciC
		}
		if len(p.Evaporation) == 0 {
			p.Evaporation = make([]int64, len(p.terrain))
		}
		dry := int64(1000 - s.weather.Regions[surface.region].HumidityPermille)
		demand := evaporation(temp, r.Light, dry, dtMS, p.sheltered(j), &p.Evaporation[j])
		if film {
			loss := min(demand, p.Beds[i].FilmML)
			p.Beds[i].FilmML -= loss
			s.fields.FilmEvaporationML += loss
		} else {
			loss := min(demand, z.WaterML)
			z.WaterML -= loss
			s.fields.SoilEvaporationML += loss
		}
	}
	p.Beds = slices.DeleteFunc(p.Beds, func(b bedBalance) bool { return b.FilmML == 0 && b.FilmRemainderUL == 0 })
	for j := range p.Zones {
		z := &p.Zones[j]
		if z.WaterML > 0 || z.WaterRemainderUL > 0 || z.TempDeciC != z.target(now[z.region], s.insulated(p, z)) {
			return true
		}
	}
	return active || len(p.Beds) > 0
}

// Key each vertical water run by its bottom cell. Its top may rise
// or fall without resetting the rate. Two levels at the same (x,z)
// stay independent even if both belong to one body.
type openRate struct {
	Base      Cell  `json:"base"`
	Remainder int64 `json:"remainder"`
}

func (pass *soilPass) evaporateWater(now [4]soilForcing, dtMS int64) {
	s := pass.s
	f, x := s.fields, s.liquids.index
	before := len(f.OpenRates)
	// A run on the physical floor keeps its rate when it shrinks
	// to a film. Only the exposed owner makes a demand this step.
	demandAt := func(base Cell, sheltered bool) int64 {
		region := slices.Index(weatherRegions[:], s.weatherRegionAt(base.X, base.Z))
		r := now[region]
		i, ok := slices.BinarySearchFunc(f.OpenRates[:before], base, func(a openRate, b Cell) int { return compareBed(a.Base, b) })
		var rest int64
		if ok {
			rest = f.OpenRates[i].Remainder
		}
		dry := int64(1000 - s.weather.Regions[region].HumidityPermille)
		demand := evaporation(r.Air, r.Light, dry, dtMS, sheltered, &rest)
		if ok {
			f.OpenRates[i].Remainder = rest
		} else if rest > 0 {
			f.OpenRates = append(f.OpenRates, openRate{base, rest})
		}
		return demand
	}
	if len(f.Floor) > 0 {
		f.labStocks.markSparse()
	}
	for i := range f.Floor {
		site := &f.Floor[i]
		if x.slotAt(site.Base) == 0 {
			_, col := s.fieldColumn(site.Base.X, site.Base.Z)
			loss := min(site.ML, demandAt(site.Base, len(col) > 0))
			site.ML -= loss
			f.FilmEvaporationML += loss
		}
	}
	f.Floor = slices.DeleteFunc(f.Floor, func(site floorFilm) bool { return site.ML == 0 })
	// A frozen pool loses nothing to the air (liquids law 9).
	var finite [maxLiquidBodies + 1]bool
	for _, e := range x.byID {
		finite[e.slot] = x.liquidOf(e.slot) == s.bundle.fields.water && !fixedLevel(x.kindOf(e.slot)) && !s.bodyFrozen(e.id)
	}
	for _, page := range f.waterPages {
		s.tickFieldWork().WaterPageProbes++
		k := page.chunk
		// Rain's top-only counts can rule out a fixed boundary chunk
		// only when no deeper water surface is hidden beneath a top.
		if page.hidden == 0 && !slices.ContainsFunc(x.columns[k].counts, func(c columnCount) bool { return finite[c.Body] }) {
			continue
		}
		for _, run := range page.runs {
			const side = blocks.ChunkSize
			s.tickFieldWork().ColumnInspections++
			j := int(run.local)
			c := Cell{k%x.nx*side + j%side, int(run.top), k/x.nx*side + j/side}
			b := x.slotAt(c)
			if !finite[b] || x.litersOf(b)*1000 <= pass.held[b] {
				continue
			}
			base := Cell{c.X, int(run.bottom), c.Z}
			if demand := demandAt(base, run.sheltered); demand > 0 {
				pass.reserve(c, nil, demand)
			}
		}
	}
	if len(f.OpenRates) != before {
		slices.SortFunc(f.OpenRates, func(a, b openRate) int { return compareBed(a.Base, b.Base) })
	}
	f.OpenRates = slices.DeleteFunc(f.OpenRates, func(a openRate) bool { return a.Remainder == 0 })
}
