package main

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	goruntime "runtime"
	"strings"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

type reading struct {
	Ground                        world.LabGround
	Root                          world.RootSample
	Rooted, Access                bool
	WaterUptakeML, NutrientsTaken int64
	InundatedTicks                contracts.Tick
}
type instant struct {
	Sites     map[string]reading
	Budget    world.WaterBudget
	Inundated int64
}
type trial struct {
	d                               design
	dir                             string
	report                          contracts.LabReport
	channelFailure                  *contracts.LabFailure
	checkpoints                     map[contracts.Tick]*runtime.LabCheckpoint
	named                           map[contracts.Tick]bool
	samples                         map[contracts.Tick]instant
	latest                          map[string]reading
	first                           map[string]contracts.Tick
	stats                           map[string]int64
	events                          hash.Hash
	actions                         map[contracts.CommandID]contracts.Tick
	files                           []io.Closer
	compressTables                  bool
	sites, regions, budgets, bodies *csv.Writer
	previous                        world.LabTickReading
	lastRead                        contracts.Tick
	soilEvery                       contracts.Tick
	peakFinite                      int64
	peakWait                        contracts.Tick
	startFinite                     int64
	peakArea                        int64
	waterColumns                    map[[2]int]bool
	progress                        io.Writer
	capacityLimited                 bool
}

func (a *trial) fail(t contracts.Tick, rule string, format string, args ...any) {
	if a.report.FirstViolation == nil || t < a.report.FirstViolation.Tick {
		a.report.FirstViolation = &contracts.LabViolation{Tick: t, Invariant: rule, Detail: fmt.Sprintf(format, args...)}
	}
	a.report.Passed = false
}
func (a *trial) checkTick(t contracts.Tick, r world.LabTickReading) {
	if t == 0 {
		a.startFinite = r.FiniteML
	}
	if r.CapacityLimited {
		a.capacityLimited = true
		a.fail(t, "capacity", "unrepresented depth leaves a passable route: %+v", r.Delay)
	}
	if r.RootWaterML != r.UptakeML-a.previous.UptakeML {
		a.fail(t, "root_water", "roots took %d mL but the ledger credited %d mL", r.RootWaterML, r.UptakeML-a.previous.UptakeML)
	}
	if r.RootNutrients != r.UptakeNutrients-a.previous.UptakeNutrients {
		a.fail(t, "root_nutrients", "roots took %d units but the ledger credited %d", r.RootNutrients, r.UptakeNutrients-a.previous.UptakeNutrients)
	}
	if r.FiniteML != a.startFinite+r.FiniteNetML {
		a.fail(t, "finite_water", "%d mL stored, opening %d plus net transfers %d", r.FiniteML, a.startFinite, r.FiniteNetML)
	}
	if r.CarriedML != r.OpeningCarriedML+r.DrawnML-r.ConsumedML-r.IrrigatedML {
		a.fail(t, "carried_water", "%d mL held, opening %d plus %d drawn less %d consumed and %d irrigated", r.CarriedML, r.OpeningCarriedML, r.DrawnML, r.ConsumedML, r.IrrigatedML)
	}
	if r.WaterResidualML != 0 || r.WaterResidualUL != 0 || r.NutrientResidual != 0 {
		a.fail(t, "stores", "water %d mL + %d µL, nutrients %d", r.WaterResidualML, r.WaterResidualUL, r.NutrientResidual)
	}
	a.peakWait = max(a.peakWait, r.MaxWaitTicks)
	if r.FiniteML > a.peakFinite {
		a.peakFinite = r.FiniteML
		if a.stats != nil {
			a.stats["peakFiniteTick"] = int64(t)
		}
	}
	a.previous = r
}
func (a *trial) mark(name string, t contracts.Tick) {
	if _, ok := a.first[name]; !ok {
		a.first[name] = t
	}
}

func (a *trial) observe(s *world.State, events []contracts.WorldEvent) error {
	tick := s.LabTickReading()
	a.checkTick(s.Tick, tick)
	a.measureWork(s.Tick, tick.Work)
	if a.named[s.Tick] {
		var memory goruntime.MemStats
		goruntime.ReadMemStats(&memory)
		a.stats["peakSampledProcessHeapBytes"] = max(a.stats["peakSampledProcessHeapBytes"], int64(memory.HeapAlloc))
	}

	if s.Tick == 0 {
		a.initSites(s)
	}
	geometry, err := a.trackEvents(s, events)
	if err != nil {
		return err
	}
	if a.progress != nil && s.Tick > 0 && s.Tick%1_000_000 == 0 {
		if _, e := fmt.Fprintf(a.progress, "%s/%s tick=%d total=%d finiteMl=%d maxWaitTicks=%d\n", a.d.name, a.report.Experiment.Arm, s.Tick, a.report.DurationTicks, tick.FiniteML, a.peakWait); e != nil {
			return e
		}
	}
	sample := a.named[s.Tick] || s.Tick%contracts.Tick(a.report.SampleEveryTicks) == 0
	if tick.MaxWaitTicks > a.soilEvery {
		a.fail(s.Tick, "bounded_wait", "pool hold waited %d ticks, limit %d", tick.MaxWaitTicks, a.soilEvery)
	}
	soil := s.Tick > 0 && s.Tick%a.soilEvery == 0
	// These small fixtures assert continuous exposure at a fixed support.
	continuous := a.d.name == "sites" || a.d.name == "wetland" && s.Tick <= wetlandDryEnd
	if !sample && !soil && !geometry && !continuous {
		return nil
	}
	if err := a.readSites(s, soil, sample); err != nil {
		return err
	}
	if a.d.name == "sites" && (s.Tick == 0 || geometry || s.Tick == a.d.duration) {
		a.measureChoice(s)
	}
	if sample {
		return a.recordSample(s)
	}
	return nil
}

func (a *trial) initSites(s *world.State) {
	a.soilEvery = contracts.Tick((world.SoilSystem{}).Cadence(s))
	if a.d.name == "island" {
		s.Each(func(e *contracts.Entity) {
			if e.Kind != contracts.EntityKindFlora || len(a.d.sites) >= 12 {
				return
			}
			if root, ok := s.RootAt(e.ID); ok {
				a.d.sites = append(a.d.sites, probe{name: string(e.ID), at: blockPos(root.Support), plant: e.ID})
			}
		})
		for _, b := range s.LabWaterBodies() {
			c := cellAt(b.Anchor)
			for c.Y > 0 {
				c.Y--
				if s.LabGroundAt(c).Status == "ok" {
					a.d.sites = append(a.d.sites, probe{name: string(b.ID), at: blockPos(c)})
					break
				}
			}
		}
	}
	for _, p := range a.d.sites {
		a.report.Sites = append(a.report.Sites, contracts.LabSite{Name: p.name, Support: p.at})
	}
	s.LabWetColumns(func(x, z int) { a.waterColumns[[2]int{x, z}] = true })
}

// Digest every event in order. Only changed water columns need resampling.
func (a *trial) trackEvents(s *world.State, events []contracts.WorldEvent) (bool, error) {
	geometry := false
	for _, ev := range events {
		raw, e := contracts.Marshal(ev)
		if e != nil {
			return false, e
		}
		a.events.Write(raw)
		a.events.Write([]byte{'\n'})
		if act := ev.Payload.ActionStatusChangedEvent; act != nil {
			switch act.Status {
			case contracts.ActionStatusCompleted:
				a.actions[act.CommandID] = s.Tick
			case contracts.ActionStatusRejected, contracts.ActionStatusFailed:
				reason := "unspecified"
				if act.ReasonCode != nil {
					reason = string(*act.ReasonCode)
				}
				a.fail(s.Tick, "action", "%s %s: %s", act.CommandID, act.Status, reason)
			}
		}
		if b := ev.Payload.BlocksChangedEvent; b != nil {
			geometry = true
			for _, ch := range b.Changes {
				if ch.From == "water" || ch.To == "water" {
					k := [2]int{int(ch.B.X), int(ch.B.Z)}
					if s.LabWetColumn(k[0], k[1]) {
						a.waterColumns[k] = true
					} else {
						delete(a.waterColumns, k)
					}
				}
			}
		}
	}
	if area := int64(len(a.waterColumns)); area > a.peakArea {
		a.peakArea = area
		a.stats["peakInundatedTick"] = int64(s.Tick)
	}
	return geometry, nil
}

func (a *trial) readSites(s *world.State, soil, sample bool) error {
	// Both approaches use the same terrain and actor position at this tick.
	var nav *world.Navigation
	var from world.Cell
	if a.d.name == "building" && sample {
		var err error
		nav, err = s.Navigation()
		if err != nil {
			return err
		}
		var ok bool
		from, ok = nav.CellAt(s.Entity("ent_gardener").Transform.Position)
		if !ok {
			return fmt.Errorf("actor lies outside the building trial")
		}
	}
	for _, p := range a.d.sites {
		v := a.latest[p.name]
		wasWet := v.Ground.Wet
		if v.Ground.DepthMM > 0 {
			v.InundatedTicks += s.Tick - a.lastRead
		}
		v.Ground = s.LabGroundAt(cellAt(p.at))
		if p.plant != "" {
			v.Root, v.Rooted = s.RootAt(p.plant)
			if soil {
				v.WaterUptakeML += v.Root.WaterUptakeML
				v.NutrientsTaken += v.Root.NutrientsTaken
			}
		}
		a.trackGround(s.Tick, p.name, v.Ground, wasWet, soil && v.Root.WaterUptakeML > 0)
		if nav != nil {
			a.measureAccess(s.Tick, nav, from, p, &v)
		}
		a.latest[p.name] = v
		if sample {
			if e := a.writeSite(s.Tick, p, v); e != nil {
				return e
			}
		}
	}
	a.lastRead = s.Tick
	return nil
}

func (a *trial) trackGround(t contracts.Tick, name string, g world.LabGround, wasWet, uptake bool) {
	if a.d.name == "sites" && name == "east" && t <= a.d.duration {
		a.require(t, g.Status == "ok" && g.DepthMM >= 125, "persistent_flood", "eastern plot must remain flooded throughout the comparison")
	}
	if a.d.name == "wetland" && name == "pond" && t <= wetlandDryEnd {
		if g.Status != "ok" || !g.HasSoil {
			a.fail(t, "pond_support", "pond bed must remain measurable throughout the dry window")
			return
		}
		if g.WaterML != g.CapacityML {
			a.mark("below_saturation", t)
		}
		if g.Body == "" {
			a.mark("empty", t)
		}
	}
	// An excavated support has no contact or depth reading.
	if g.Status != "ok" {
		return
	}
	if g.DepthMM > 0 {
		a.mark(name+"_inundated", t)
	}
	if g.Wet {
		a.mark(name+"_contact", t)
		return
	}
	if wasWet {
		a.mark(name+"_receded", t)
	}
	if uptake && g.HasSoil && g.WaterML > 0 {
		if _, ok := a.first[name+"_receded"]; ok {
			a.mark(name+"_damp_uptake", t)
		}
	}
}

func (a *trial) measureAccess(t contracts.Tick, nav *world.Navigation, from world.Cell, p probe, v *reading) {
	dest := cellAt(p.at)
	dest.Y++
	v.Access = len(nav.Route(from, dest)) > 0
	if a.named[t] {
		a.stats[fmt.Sprintf("%s_depth_mm_tick_%d", p.name, t)] = v.Ground.DepthMM
		key := fmt.Sprintf("%s_access_tick_%d", p.name, t)
		a.stats[key] = 0
		if v.Access {
			a.stats[key] = 1
		}
	}
	if from == dest {
		a.fail(t, "actor_clear", "actor stands in tested approach")
	}
	if p.name == "low" && v.Ground.DepthMM > 0 && v.Ground.DepthMM <= 500 && v.Access {
		a.mark("shallow_access", t)
	}
}

func (a *trial) recordSample(s *world.State) error {
	b := s.WaterBudget()
	if b.ResidualML != 0 || b.ResidualUL != 0 || b.NutrientResidual != 0 {
		a.fail(s.Tick, "stores", "water %d mL + %d µL, nutrients %d", b.ResidualML, b.ResidualUL, b.NutrientResidual)
	}
	if e := a.writeRegions(s, b); e != nil {
		return e
	}
	if a.named[s.Tick] {
		a.samples[s.Tick] = instant{Sites: maps.Clone(a.latest), Budget: b, Inundated: int64(len(a.waterColumns))}
	}
	cp := a.checkpoints[s.Tick]
	final := s.Tick == a.report.DurationTicks
	if cp == nil && !final {
		return nil
	}
	// The final checkpoint and report describe the same state.
	h, err := s.Hash()
	if err != nil {
		return err
	}
	if cp != nil {
		file := fmt.Sprintf("checkpoint-%d.ckpt", s.Tick)
		if e := os.WriteFile(filepath.Join(a.dir, file), cp.State, 0600); e != nil {
			return e
		}
		if e := os.WriteFile(filepath.Join(a.dir, file+".sha256"), []byte(hex.EncodeToString(cp.Digest[:])+"\n"), 0600); e != nil {
			return e
		}
		a.report.Checkpoints = append(a.report.Checkpoints, contracts.LabCheckpointRef{Tick: s.Tick, File: file, Hash: contracts.LabDigest(h), EventCursor: s.DurableCursor()})
	}
	if final {
		a.report.FinalHash = contracts.LabDigest(h)
		a.report.Water, a.report.Nutrients = wireBudgets(b)
		a.report.Water.MaxWaitTicks = a.peakWait
		a.report.Water.CapacityLimited = a.capacityLimited
	}
	return nil
}

func (a *trial) measureChoice(s *world.State) {
	obs, e := world.Observe(s, "ent_gardener")
	if e != nil {
		a.fail(s.Tick, "observation", "%v", e)
		return
	}
	chosen := ""
	for _, p := range a.d.sites {
		for _, b := range obs.Blocks.Nearby {
			if b.B == p.at && b.GroundCondition != nil {
				a.mark(p.name+"_visible", s.Tick)
				if *b.GroundCondition == contracts.GroundConditionDamp {
					chosen = p.name
				}
			}
		}
	}
	if chosen != "" {
		a.mark("choose_"+chosen, s.Tick)
	}
}

func cellAt(p contracts.BlockPos) world.Cell {
	return world.Cell{X: int(p.X), Y: int(p.Y), Z: int(p.Z)}
}
func row(values ...any) []string {
	out := make([]string, len(values))
	for i, v := range values {
		if v != nil {
			out[i] = fmt.Sprint(v)
		}
	}
	return out
}
func (a *trial) writeSite(t contracts.Tick, p probe, r reading) error {
	g := r.Ground
	vals := row(t, p.name, p.at.X, p.at.Y, p.at.Z, g.Status)
	if g.Status != "ok" {
		return a.sites.Write(append(vals, make([]string, len(siteHeader)-len(vals))...))
	}
	vals = append(vals, row(g.Material, g.Wet, g.RainReceiver, g.Region, g.Body, g.DepthMM, g.FilmML, g.FilmRemainderUL, g.PendingML, g.PendingDepthMM, g.WaitTicks, g.GroundML, g.GroundRemainderUL, g.LightPermille, g.HasSoil)...)
	if g.HasSoil {
		vals = append(vals, row(g.WaterML, g.WaterRemainderUL, g.CapacityML, moisture(g), g.TempDeciC, g.Nutrients)...)
	} else {
		vals = append(vals, make([]string, 6)...)
	}
	vals = append(vals, row(r.InundatedTicks, p.plant)...)
	if r.Rooted {
		vals = append(vals, row(r.Root.WaterRequestedML, r.Root.WaterUptakeML, r.Root.NutrientsRequested, r.Root.NutrientsTaken, r.WaterUptakeML, r.NutrientsTaken, r.Root.ConditionPermille, r.Root.LimitingFactor)...)
	} else {
		vals = append(vals, make([]string, 8)...)
	}
	return a.sites.Write(vals)
}
func moisture(g world.LabGround) int64 {
	if g.CapacityML == 0 {
		return 0
	}
	return (1000*g.WaterML + g.WaterRemainderUL) / g.CapacityML
}

var siteHeader = strings.Fields("tick site x y z status material wet rainReceiver region body depthMm filmMl filmRemainderUl pendingMl pendingDepthMm waitTicks groundwaterMl groundRemainderUl lightPermille hasSoil waterMl waterRemainderUl capacityMl moisturePermille temperatureDeciC availableNutrients inundatedTicks plant rootDemandMl rootUptakeMl nutrientDemand nutrientUptake cumulativeRootUptakeMl cumulativeRootNutrients conditionPermille limitingFactor")
var regionHeader = strings.Fields("tick region dayFraction yearFraction clearDaylight daylight airC humidityPct naturalRainMmPerHour forcedRainMmPerHour rainRemainderNumeratorPer3600000 cloudCover windMPS seasonalCondition exposedM2 missingM2 supportM2 soilM2 inundatedSupportM2 meanMoisturePermille meanSoilTemperatureDeciC")

func (a *trial) writeRegions(s *world.State, b world.WaterBudget) error {
	for _, body := range s.LabWaterBodies() {
		var liters any
		if body.VolumeLiters != nil {
			liters = *body.VolumeLiters
		}
		if e := a.bodies.Write(row(s.Tick, body.ID, body.Kind, body.Anchor.X, body.Anchor.Y, body.Anchor.Z, body.LevelMm, liters)); e != nil {
			return e
		}
	}
	sky := s.CelestialAt(s.Tick)
	for _, r := range s.LabRegions() {
		env, _ := s.EnvironmentForRegion(r.ID)
		vars := map[contracts.EnvironmentVariable]float64{}
		for _, v := range env.Variables {
			vars[v.Variable] = v.Value
		}
		var forced, water, temp any
		for _, rain := range a.report.Rain {
			if rain.Region == r.ID && rain.StartTick <= s.Tick && s.Tick < rain.EndTick {
				forced = rain.MmPerHour
			}
		}
		if r.SoilSupports > 0 {
			water = float64(r.MoistureSumPermille) / float64(r.SoilSupports)
			temp = float64(r.TemperatureSumDeciC) / float64(r.SoilSupports)
		}
		values := row(s.Tick, r.ID, sky.DayFraction, sky.YearFraction, float64(sky.ClearDaylightPermille)/1000, env.Daylight,
			vars["air_temperature"], vars["humidity"], vars["precipitation_rate"], forced, r.RainRemainder,
			vars["cloud_cover"], vars["wind_speed"], *env.SeasonalCondition,
			float64(r.Exposed)/4, float64(r.Columns-r.Exposed)/4, float64(r.Supports)/4,
			float64(r.SoilSupports)/4, float64(r.Inundated)/4, water, temp)
		if e := a.regions.Write(values); e != nil {
			return e
		}
		if a.d.name == "pulse" && s.Tick == 36000 && r.RainRemainder != 0 {
			a.fail(s.Tick, "pulse_remainder", "region %s retains %d / 3600000 mm", r.ID, r.RainRemainder)
		}
	}
	w, n := wireBudgets(b)
	out := row(s.Tick, b.OpeningRemainderUL, b.StoredRemainderUL, b.ResidualUL, int64(len(a.waterColumns)), a.peakArea, a.peakFinite)
	out = append(out, flatRecord(w, false, "")...)
	out = append(out, flatRecord(n, false, "nutrient_")...)
	return a.budgets.Write(out)
}

// The column order and spelling follow the generated scalar budget contracts.
func flatRecord(x any, header bool, prefix string) []string {
	v := reflect.ValueOf(x)
	out := make([]string, v.NumField())
	for i := range out {
		if header {
			out[i] = prefix + v.Type().Field(i).Tag.Get("json")
		} else {
			out[i] = fmt.Sprint(v.Field(i).Interface())
		}
	}
	return out
}
func wireBudgets(b world.WaterBudget) (contracts.LabWaterBudget, contracts.LabNutrientBudget) {
	water := contracts.LabWaterBudget{
		OpeningCarriedMl:      b.OpeningCarriedML,
		CarriedMl:             b.CarriedML,
		DrawnMl:               b.DrawnML,
		ConsumedMl:            b.ConsumedML,
		IrrigatedMl:           b.IrrigatedML,
		OpeningMl:             b.OpeningML,
		FiniteMl:              b.FiniteML,
		FilmMl:                b.FilmML,
		SoilMl:                b.SoilML,
		GroundwaterMl:         b.GroundwaterML,
		TransitMl:             b.TransitML,
		CreditedFractionsMl:   b.CreditedFractionsML,
		AdmittedRainMl:        b.AdmittedRainML,
		ExcludedRainMl:        b.ExcludedRainML,
		AdmittedSnowMl:        b.AdmittedSnowML,
		ExcludedSnowMl:        b.ExcludedSnowML,
		MeltMl:                b.MeltML,
		SnowMl:                b.SnowML,
		OtherInputsMl:         b.OtherInputsML,
		SpringOutMl:           b.SpringOutML,
		SeaOutMl:              b.SeaOutML,
		LiquidToSeaMl:         b.LiquidToSeaML,
		GroundwaterToSeaMl:    b.GroundwaterToSeaML,
		GroundwaterToBodyMl:   b.GroundwaterToBodyML,
		OpenEvaporationMl:     b.OpenEvaporationML,
		FilmEvaporationMl:     b.FilmEvaporationML,
		SoilEvaporationMl:     b.SoilEvaporationML,
		UptakeMl:              b.UptakeML,
		TranspirationMl:       b.TranspirationML,
		InfiltrationMl:        b.InfiltrationML,
		DrainageMl:            b.DrainageML,
		GroundwaterExchangeMl: b.GroundwaterExchangeML,
		CapillaryRiseMl:       b.CapillaryRiseML,
		SeepageMl:             b.SeepageML,
		RunoffMl:              b.RunoffML,
		FieldInMl:             b.FieldInML,
		FieldOutMl:            b.FieldOutML,
		PendingMl:             b.PendingML,
		MaxWaitTicks:          b.MaxWaitTicks,
		CapacityLimited:       b.CapacityLimited,
		ResidualMl:            b.ResidualML,
	}
	nutrients := contracts.LabNutrientBudget{
		Opening:        b.OpeningNutrients,
		Available:      b.AvailableNutrients,
		Compost:        b.CompostNutrients,
		Uptake:         b.UptakeNutrients,
		Returned:       b.ReturnedNutrients,
		ExcavationLoss: b.ExcavatedNutrients,
		Residual:       b.NutrientResidual,
	}
	return water, nutrients
}
func newTrial(d design, arm string, data runtime.WorldData, in runtime.LabInputs, end, period contracts.Tick, dir string) *trial {
	d.sites = d.sitesForArm(arm)
	a := &trial{
		d: d, dir: dir, events: sha256.New(),
		actions: map[contracts.CommandID]contracts.Tick{}, first: map[string]contracts.Tick{},
		stats: map[string]int64{}, named: map[contracts.Tick]bool{},
		latest: map[string]reading{}, samples: map[contracts.Tick]instant{},
		waterColumns: map[[2]int]bool{}, checkpoints: map[contracts.Tick]*runtime.LabCheckpoint{},
	}
	for _, t := range ticksFor(d, end) {
		a.named[t] = true
	}
	a.report = contracts.LabReport{
		ProtocolVersion: contracts.CurrentProtocolVersion,
		Experiment:      contracts.LabExperiment{CaseID: d.name, Arm: wireArm(arm)},
		BundleID:        contracts.LabDigest(data.Bundle.ID()), Seed: data.Manifest.Seed, Clock: data.Manifest.Clock,
		Commands: append([]contracts.LabCommand{}, in.Commands...), Rain: append([]contracts.LabRainInterval{}, in.Rain...),
		DurationTicks: end, SampleEveryTicks: int64(period),
		Sites: []contracts.LabSite{}, Checkpoints: []contracts.LabCheckpointRef{}, Passed: true,
	}
	return a
}
