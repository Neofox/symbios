package world

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
)

type fieldGeneration struct{ marker byte }

type fieldState struct {
	fieldRecord
	workTick       contracts.Tick
	work           FieldWork
	catchments     [16][]patchKey // sorted patch keys grouped by their regional coverage
	pendingRegions uint8          // regions with unflushed rain since the last soil exchange
	patchDirectory patchDirectory // immutable hints from startup, verified after structural edits
	owner          *fieldGeneration
	labStocks      *labStockIndex // optional derived measurement, never checkpointed

	// Derived from the current surfaces and offsets, never saved.
	poolCapped  bool // all offers checked with no free slot, reset by local changes
	landColumns [4]int64
	covered     []Cell // liquid tops under a solid, ordered by column
	unflushedML int64
	thermal     []patchKey          // derived index of patches with heat-bearing soil
	waterPages  []*waterSurfacePage // independent vertical runs, by horizontal chunk

	// Snow keeps the same lazy bookkeeping as rain, never saved.
	pendingSnowRegions uint8 // regions with unflushed snow since the last soil exchange
	unflushedSnowML    int64
}

// FieldWork reports work completed during the current simulation tick. Gauges
// describe pending work at the instant of observation. None enters a save.
type FieldWork struct {
	WaterPageProbes, EditRegionInspections                            int
	ExportedChunks, ExportLimit                                       int
	ActivePatches, SoilPatches, ColumnInspections, RouteVisits        int
	QueuedSeeds, QueuedWithdrawals, WaitingPools, BodyCapacityDenials int
	MaxWaitTicks                                                      contracts.Tick
	Bodies, BodyLimit, RouteLimit                                     int
	LiquidWrites, TouchedChunks, SplitVisits                          int
}

func (s *State) tickFieldWork() *FieldWork {
	f := s.fields
	if f.workTick != s.Tick {
		f.workTick = s.Tick
		f.work = FieldWork{}
	}
	return &f.work
}

// FieldWork reads only the active offer list to determine its oldest age.
func (s *State) FieldWork() FieldWork {
	var age contracts.Tick
	for _, o := range s.fields.Pools {
		age = max(age, s.Tick-o.Since)
	}
	return s.fieldWork(age)
}

func (s *State) fieldWork(age contracts.Tick) FieldWork {
	f := s.fields
	var w FieldWork
	if f.workTick == s.Tick {
		w = f.work
	}
	w.ActivePatches = len(f.Active)
	w.QueuedSeeds = len(f.Surface.Seeds) - f.Surface.Cursor
	w.QueuedWithdrawals = len(f.Withdrawals)
	w.WaitingPools = len(f.Pools)
	w.MaxWaitTicks = age
	w.ExportedChunks, w.ExportLimit = s.liquids.exportedChunks, maxExportedChunks
	w.Bodies, w.BodyLimit, w.RouteLimit = len(s.liquids.index.byID), maxLiquidBodies, surfaceVisitLimit
	return w
}

type fieldRecord struct {
	Surface surfaceQueue `json:"surface"`
	Pools   []poolOffer  `json:"pools"`
	fieldLedger
	Withdrawals []fieldWithdrawal `json:"withdrawals"`
	OpenRates   []openRate        `json:"openRates"`
	LastSoil    [4]soilForcing    `json:"lastSoil"`
	RainMM      [4]int64          `json:"rainMm"`
	SnowMM      [4]int64          `json:"snowMm"`
	PoolRain    []poolCredit      `json:"poolRain"`
	Floor       []floorFilm       `json:"floor"` // sub-litre change at the closed lower boundary
	Patches     []*fieldPatch     `json:"patches"`
	Active      []patchKey        `json:"active"`
	Pending     []bedBalance      `json:"pending"` // sites with no receiving surface yet
	Buried      []buriedStock     `json:"buried"`  // soil stock under a cover, in bed order
}

// buriedStock is a soil bed's nutrients while a block covers it.
type buriedStock struct {
	Bed       Cell  `json:"bed"`
	Nutrients int64 `json:"nutrients"`
}

type fieldPatch struct {
	Key               patchKey     `json:"key"`
	AppliedMM         [4]int64     `json:"appliedMm"`
	AppliedSnowMM     [4]int64     `json:"appliedSnowMm"`
	GroundML          int64        `json:"groundMl"`
	GroundRemainderUL int64        `json:"groundRemainderUl"`
	GroundRates       groundRates  `json:"groundRates"`
	Zones             []fieldZone  `json:"zones"`
	Beds              []bedBalance `json:"beds"`                // sparse surface balances in bed order
	DryFlats          []dryFlat    `json:"dryFlats"`            // in terrain order, allocated on first retained dry path
	Evaporation       []int64      `json:"evaporation"`         // per supporting bed in terrain order, allocated on first use
	Snow              []bedSnow    `json:"snow"`                // sparse snowpack on exposed supports in bed order
	CoverLevel        uint8        `json:"coverLevel,omitzero"` // the snow cover level last published for the patch, 0 to 2

	groundCapacityML int64
	ground           groundGeometry
	terrain          []fieldSurface // immutable, compareBed order
	fullColumns      bool           // exactly one surface in each of the 16 columns
	owner            *fieldGeneration
}

type fieldZone struct {
	Bed                   Cell  `json:"bed"` // smallest supporting cell
	WaterML               int64 `json:"waterMl"`
	WaterRemainderUL      int64 `json:"waterRemainderUl"`
	TempDeciC             int64 `json:"tempDeciC"`
	HeatRemainder         int64 `json:"heatRemainder"`
	Nutrients             int64 `json:"nutrients"`
	InfiltrationRemainder int64 `json:"infiltrationRemainder"`
	DrainageRemainder     int64 `json:"drainageRemainder"`
	InfiltrationCarryML   int64 `json:"infiltrationCarryMl"`
	DrainageCarryML       int64 `json:"drainageCarryMl"`

	// Rebuilt from the current volume, immutable across clones.
	beds       []Cell
	material   uint16
	region     int
	capacityML int64
	exposed    int64
}

type bedBalance struct {
	Routing         bool  `json:"routing"`
	Bed             Cell  `json:"bed"`
	FilmML          int64 `json:"filmMl"`
	FilmRemainderUL int64 `json:"filmRemainderUl"`
}

type floorFilm struct {
	Base Cell  `json:"base"`
	ML   int64 `json:"ml"`
}

func compareFloor(a floorFilm, b Cell) int { return compareBed(a.Base, b) }

func (f *fieldState) patchIndex(key patchKey) (int, bool) {
	i := f.patchDirectory.hint(key)
	// A key outside the directory can alias another row. Always check the
	// complete key, including after an insertion or removal shifts indices.
	if uint(i) < uint(len(f.Patches)) && f.Patches[i].Key == key {
		return i, true
	}
	// A shifted or new key takes the sorted lookup. A local insertion never
	// rewrites the startup hints or touches the terrain of another patch.
	return slices.BinarySearchFunc(f.Patches, key, func(p *fieldPatch, key patchKey) int { return comparePatch(p.Key, key) })
}

// Cloning revokes the writer on both branches. The next write copies the
// page directory once, and each changed patch only on its first write.
func (f *fieldState) clone() *fieldState {
	f.owner = nil
	out := *f
	out.labStocks = nil
	return &out
}

func (f *fieldState) detach() {
	if f.owner == nil {
		f.owner = &fieldGeneration{}
		f.Patches = slices.Clone(f.Patches)
		f.Active = slices.Clone(f.Active)
		f.thermal = slices.Clone(f.thermal)
		f.Withdrawals = slices.Clone(f.Withdrawals)
		f.OpenRates = slices.Clone(f.OpenRates)
		f.Pending = slices.Clone(f.Pending)
		f.Buried = slices.Clone(f.Buried)
		f.Floor = slices.Clone(f.Floor)
		f.PoolRain = slices.Clone(f.PoolRain)
		f.Surface.detach()
		f.Pools = slices.Clone(f.Pools)
		f.covered = slices.Clone(f.covered)
		f.waterPages = slices.Clone(f.waterPages)
	}
}

func (f *fieldState) editPatch(i int) *fieldPatch {
	f.detach()
	f.labStocks.mark(f.Patches[i].Key)
	if p := f.Patches[i]; p.owner != f.owner {
		out := *p
		out.owner = f.owner
		out.Zones = slices.Clone(p.Zones)
		out.Beds = slices.Clone(p.Beds)
		out.DryFlats = slices.Clone(p.DryFlats)
		out.Evaporation = slices.Clone(p.Evaporation)
		out.Snow = slices.Clone(p.Snow)
		f.Patches[i] = &out
	}
	return f.Patches[i]
}

func (f *fieldState) setActive(key patchKey, active bool) {
	f.setPatchKey(&f.Active, key, active)
}

func (f *fieldState) setPatchKey(keys *[]patchKey, key patchKey, want bool) {
	i, found := slices.BinarySearchFunc(*keys, key, comparePatch)
	if want == found {
		return
	}
	f.detach()
	if want {
		*keys = slices.Insert(*keys, i, key)
	} else {
		*keys = slices.Delete(*keys, i, i+1)
	}
}

// savedFields is a read-only view for the hash and checkpoint encoders.
// Unexported geometry and copy-on-write tokens never enter the record.
func (s *State) savedFields() *fieldRecord {
	return &s.fields.fieldRecord
}

// JSON records retained in the checkpoint require explicit zero values too.
func decodeCompleteRecord(data []byte, v any, kind string) error {
	if err := json.Unmarshal(data, v, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if !bytes.Equal(data, b) {
		src, dst := jsontext.Value(data).Clone(), jsontext.Value(b)
		if src.Format(jsontext.ReorderRawObjects(true)) != nil || dst.Format(jsontext.ReorderRawObjects(true)) != nil || !bytes.Equal(src, dst) {
			return fmt.Errorf("world: incomplete %s checkpoint record", kind)
		}
	}
	return nil
}

func validFieldBalance(wholeML, remainderUL, capacityML int64) bool {
	return wholeML >= 0 && wholeML <= capacityML && remainderUL >= 0 && remainderUL < 1000 &&
		(wholeML < capacityML || remainderUL == 0)
}

// All stored water may eventually become film. Reserve headroom in µL
// for that transfer before accepting any part of the saved field record.
type fieldRoom int64

func (room *fieldRoom) take(ml, ul int64) bool {
	if ml < 0 || ml > int64(*room)/1000 || ul < 0 || ul >= 1000 {
		return false
	}
	*room -= fieldRoom(ml*1000 + ul)
	return *room >= 0
}

func (room *fieldRoom) takeFilm(list []bedBalance, i int) bool {
	b := list[i]
	return (b.FilmML > 0 || b.FilmRemainderUL > 0) && room.take(b.FilmML, b.FilmRemainderUL) &&
		(i == 0 || compareBed(list[i-1].Bed, b.Bed) < 0)
}

// A rate remainder follows overlapping cells only. Before the next
// exchange, even repeated splits and joins cannot collect more than
// sixteen original fractions at a given elevation in a patch.
type rateCarry struct{ infiltration, drainage int64 }

func (c *rateCarry) add(z *fieldZone) bool {
	const maxOwners = patchSide * patchSide
	if z.InfiltrationCarryML < 0 || z.InfiltrationCarryML >= maxOwners ||
		z.DrainageCarryML < 0 || z.DrainageCarryML >= maxOwners ||
		z.InfiltrationRemainder < 0 || z.InfiltrationRemainder >= millisPerHour ||
		z.DrainageRemainder < 0 || z.DrainageRemainder >= millisPerHour {
		return false
	}
	c.infiltration += z.InfiltrationCarryML*millisPerHour + z.InfiltrationRemainder
	c.drainage += z.DrainageCarryML*millisPerHour + z.DrainageRemainder
	return c.infiltration < maxOwners*millisPerHour && c.drainage < maxOwners*millisPerHour
}

func (s *State) restoreFields(r *fieldRecord) error {
	// decodeFields populated the current volume's geometry directly.
	// The private lab reports whole-world balances in exact integers.
	// Check remaining headroom before summing untrusted checkpoint values.
	if !r.fieldLedger.valid() || r.soilStock() < r.ExcavatedNutrients || r.soilStock() > fieldLimit {
		return fmt.Errorf("world: invalid field counters")
	}
	waterRoom, stockRoom := fieldRoom(fieldLimit*1000), fieldLimit-r.ExcavatedNutrients
	if !waterRoom.take(s.carriedWaterML(), 0) {
		return fmt.Errorf("world: invalid carried water stock")
	}
	for i, mm := range r.RainMM {
		if mm < 0 || mm > fieldLimit/columnMLPerMM {
			return fmt.Errorf("world: invalid field rain depth")
		}
		if snow := r.SnowMM[i]; snow < 0 || snow > fieldLimit/columnMLPerMM {
			return fmt.Errorf("world: invalid field snow depth")
		}
	}
	for _, v := range r.LastSoil {
		if v.Light < 0 || v.Light > 1000 || v.Air < -400 || v.Air > 500 {
			return fmt.Errorf("world: invalid field forcing")
		}
	}
	for i, rate := range r.OpenRates {
		c := rate.Base
		if !s.volume.Inside(c.X, c.Y, c.Z) || rate.Remainder <= 0 || rate.Remainder >= evaporationScale ||
			i > 0 && compareBed(r.OpenRates[i-1].Base, c) >= 0 {
			return fmt.Errorf("world: invalid field evaporation base %d", i)
		}
	}
	x := s.liquids.index
	for i, c := range r.PoolRain {
		b, ok := x.slotOf(c.Body)
		if !ok || fixedLevel(x.kindOf(b)) || x.liquidOf(b) != s.bundle.fields.water || c.ML <= 0 || !waterRoom.take(c.ML, 0) ||
			i > 0 && r.PoolRain[i-1].Body >= c.Body {
			return fmt.Errorf("world: invalid field pool rain %d", i)
		}
	}
	for i, site := range r.Floor {
		c := site.Base
		if c.Y != 0 || !s.volume.Inside(c.X, c.Y, c.Z) || s.solid(s.at(c)) ||
			site.ML <= 0 || site.ML >= 1000 || !waterRoom.take(site.ML, 0) ||
			i > 0 && compareFloor(r.Floor[i-1], c) >= 0 {
			return fmt.Errorf("world: invalid field floor film %d", i)
		}
	}
	for i, b := range r.Pending {
		c := b.Bed
		if b.Routing || !s.volume.Inside(c.X, c.Y, c.Z) || !waterRoom.takeFilm(r.Pending, i) {
			return fmt.Errorf("world: invalid pending field site %d", i)
		}
		if _, ok := s.surfaceAfterEdit(c); ok {
			return fmt.Errorf("world: pending field site %d already has a receiver", i)
		}
	}
	for i, b := range r.Buried {
		if b.Nutrients <= 0 || b.Nutrients > stockRoom || !s.buriedSoil(b.Bed) || i > 0 && compareBed(r.Buried[i-1].Bed, b.Bed) >= 0 {
			return fmt.Errorf("world: invalid buried soil stock %d", i)
		}
		stockRoom -= b.Nutrients
	}
	for i, p := range r.Patches {
		if !p.GroundRates.valid() || !validFieldBalance(p.GroundML, p.GroundRemainderUL, p.groundCapacityML) ||
			!waterRoom.take(p.GroundML, p.GroundRemainderUL) {
			return fmt.Errorf("world: invalid field patch %d", i)
		}
		for _, rest := range p.Evaporation {
			if rest < 0 || rest >= evaporationScale {
				return fmt.Errorf("world: invalid field evaporation in patch %d", i)
			}
		}
		for j, mm := range p.AppliedMM {
			if mm < 0 || mm > r.RainMM[j] {
				return fmt.Errorf("world: invalid field rain offset in patch %d", i)
			}
			if snow := p.AppliedSnowMM[j]; snow < 0 || snow > r.SnowMM[j] {
				return fmt.Errorf("world: invalid field snow offset in patch %d", i)
			}
		}
		rates := make(map[int]rateCarry)
		for j := range p.Zones {
			z := &p.Zones[j]
			carry := rates[z.Bed.Y]
			if !validFieldBalance(z.WaterML, z.WaterRemainderUL, z.capacityML) ||
				z.HeatRemainder <= -heatScale || z.HeatRemainder >= heatScale ||
				z.TempDeciC < -1000 || z.TempDeciC > 1500 || z.Nutrients < 0 || z.Nutrients > stockRoom ||
				!waterRoom.take(z.WaterML, z.WaterRemainderUL) || !carry.add(z) {
				return fmt.Errorf("world: invalid field zone %d in patch %d", j, i)
			}
			rates[z.Bed.Y] = carry
			stockRoom -= z.Nutrients
		}
		for j, b := range p.Beds {
			if !waterRoom.takeFilm(p.Beds, j) || !s.fieldSupport(b.Bed) ||
				s.bundle.fields.patchKey(b.Bed.X, b.Bed.Z) != p.Key {
				return fmt.Errorf("world: invalid field bed %d in patch %d", j, i)
			}
		}
		for j, b := range p.Snow {
			if b.ML <= 0 || !waterRoom.take(b.ML, 0) || b.MeltRemainder < 0 || b.MeltRemainder >= s.meltScale() ||
				j > 0 && compareBed(p.Snow[j-1].Bed, b.Bed) >= 0 || !s.fieldSupport(b.Bed) ||
				s.bundle.fields.patchKey(b.Bed.X, b.Bed.Z) != p.Key {
				return fmt.Errorf("world: invalid field snow %d in patch %d", j, i)
			}
		}
	}
	if !s.bundle.manifest.Climate.Winter.Enabled && r.holdsSnow() {
		return fmt.Errorf("world: checkpoint snow without winter")
	}
	f := &fieldState{fieldRecord: *r}
	for i, key := range f.Active {
		if _, ok := f.patchIndex(key); !ok || (i > 0 && comparePatch(f.Active[i-1], key) >= 0) {
			return fmt.Errorf("world: invalid active field patch %d", i)
		}
	}
	s.fields = f
	if err := s.validatePlants(); err != nil {
		return err
	}
	if err := s.restoreSurface(); err != nil {
		return err
	}
	if len(f.Withdrawals) > 0 {
		// A valid checkpoint replays exactly. Reject unknown, duplicate
		// or overdrawn requests instead of silently clipping them.
		saved := f.Withdrawals
		s.beginSoilPass() // detaches, leaving saved untouched
		if !slices.Equal(saved, f.Withdrawals) {
			return fmt.Errorf("world: invalid field withdrawals")
		}
	}
	for i, p := range f.Patches {
		if !waterRoom.take(s.patchRain(p, false), 0) || !waterRoom.take(s.patchSnow(p, false), 0) {
			return fmt.Errorf("world: invalid field rain or snow total at patch %d", i)
		}
	}
	s.indexFields()
	return nil
}

// A saved contour contains coordinates only. Check its bounds, local
// storage and heap before rebuilding the one-column-per-layer index.
func (s *State) restoreSurface() error {
	f := s.fields
	for i, o := range f.Pools {
		if o.ML <= 0 || o.Since < 0 || o.Since > s.Tick || s.filmML(o.Bed) < o.ML || s.poolAmount(o.Bed, o.ML) != o.ML ||
			i > 0 && compareBed(f.Pools[i-1].Bed, o.Bed) >= 0 {
			return fmt.Errorf("world: invalid field pool offer %d", i)
		}
	}
	q := &f.Surface
	if q.Cursor < 0 || q.Cursor >= len(q.Seeds) && (len(q.Seeds) > 0 || q.Cursor != 0 || q.Walk != nil) {
		return fmt.Errorf("world: invalid field surface cursor")
	}
	seeds := make(map[Cell]bool)
	for i, c := range q.Seeds {
		if !s.volume.Inside(c.X, c.Y, c.Z) {
			return fmt.Errorf("world: invalid field surface seed %d", i)
		}
		if i >= q.Cursor {
			seeds[c] = true
		}
	}
	for _, p := range f.Patches {
		if len(p.DryFlats) > 0 && len(p.DryFlats) != len(p.terrain) {
			return fmt.Errorf("world: invalid field dry flat area")
		}
		for j, mark := range p.DryFlats {
			if mark > flatQueued || mark == flatQueued && !seeds[p.terrain[j].bed] {
				return fmt.Errorf("world: invalid field dry flat work")
			}
		}
		for _, b := range p.Beds {
			if b.Routing && !seeds[b.Bed] {
				return fmt.Errorf("world: missing field surface work")
			}
		}
	}
	w := q.Walk
	if w == nil {
		return nil
	}
	n := len(w.Beds)
	_, h, _ := s.volume.Size()
	seed := q.Seeds[q.Cursor]
	if w.Level < seed.Y || w.Level >= h-1 || n+len(w.Frontier) == 0 || w.ML < 0 || w.ML > fieldLimit ||
		w.Donor < 0 || w.Donor > n || w.Receiver < 0 || w.Receiver > n ||
		len(w.Frontier) > 0 && (w.Donor != 0 || w.Receiver != 0) || (w.Outlet != nil || s.localFilm(w)) && w.Donor != w.Receiver {
		return fmt.Errorf("world: invalid field surface walk")
	}
	w.seen = make(map[uint32]uint64)
	check := func(b Cell, start bool) bool {
		c, ok := s.surfaceLanding(b.X, w.Level, b.Z)
		if !ok || c != b || w.contains(b) {
			return false
		}
		// New positions must touch an already explored face. A rising
		// contour may also start over a full lower column.
		if start {
			return b == seed
		}
		for _, d := range cardinal {
			if w.counted(Cell{X: b.X + d.X, Z: b.Z + d.Z}) {
				return true
			}
		}
		return w.Level > seed.Y && b.Y < w.Level && s.filmML(b) >= w.base(b)
	}
	var open *Cell
	total := w.ML
	for i, c := range w.Beds {
		if !check(c, i == 0 && w.Level == seed.Y) || s.surfaceSink(w, c) {
			return fmt.Errorf("world: invalid field surface bed")
		}
		w.mark(c, true)
		ml := s.filmML(c)
		base := w.base(c)
		if ml < base || ml-base > total || !s.localFilm(w) && (i < w.Donor && ml > w.target(i) || i < w.Receiver && ml < w.target(i)) {
			return fmt.Errorf("world: invalid field surface share")
		}
		total -= ml - base
		if open == nil && s.openAbove(w, c) {
			open = &c
		}
		if i < w.Donor {
			s.liftSurface(w, c)
		}
	}
	for i, c := range w.Frontier {
		if !check(c, false) || s.surfaceSink(w, c) || i > 0 && bedLess(c, w.Frontier[(i-1)/2]) {
			return fmt.Errorf("world: invalid field surface frontier")
		}
		w.mark(c, false)
	}
	if total != 0 || (open == nil) != (w.Open == nil) || open != nil && *open != *w.Open || w.Outlet != nil && !check(*w.Outlet, false) {
		return fmt.Errorf("world: invalid field surface contour")
	}
	return nil
}
