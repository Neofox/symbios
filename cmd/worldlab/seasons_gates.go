package main

import (
	"encoding/csv"
	"slices"
	"strconv"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

// seasonLot is a seed lot as the plant population stores it, with the
// suitable time it has banked toward germination.
type seasonLot struct {
	c.SeedLot
	Released   c.Tick `json:"released"`
	SuitableMS int64  `json:"suitableMs"`
}

// The germination gates of settleGrowth, in the order the kernel applies
// them. A lot is held at the first gate it fails. "accruing" lots meet every
// bed condition but have not yet banked the seed stage's duration. Lots past
// "occupied" are split by the kernel's habitat test (LabHabitat: soil,
// headroom and room for the sprout's box among stems, props and solids):
// "blocked" fails it, "ready" passes every gate and sprouts at this step
// unless the population cap or a sibling lot takes the bed first.
var lotGates = []string{"nosoil", "flood", "dark", "bright", "dry", "wet", "cold", "hot", "accruing", "occupied", "blocked", "ready"}

const (
	gateDark     = 2
	gateDry      = 4 // dry, wet, cold and hot follow in bedHolds order
	gateAccruing = 8
)

func seedStage(sp c.SpeciesProfile) c.StageProfile {
	return sp.Stages[slices.IndexFunc(sp.Stages, func(p c.StageProfile) bool { return p.Stage == "seed" })]
}

// bedHolds tests each moisture and temperature limit of seed stage st on
// soil bed g on its own: dry, wet, cold, hot.
func bedHolds(st c.StageProfile, g world.LabGround) [4]bool {
	fill := (g.WaterML*1000 + g.WaterRemainderUL) / max(1, g.CapacityML)
	return [4]bool{fill < st.MinMoisturePermille, fill > st.MaxMoisturePermille, g.TempDeciC < st.MinTemperatureDeciC, g.TempDeciC > st.MaxTemperatureDeciC}
}

// lotGate names the first germination gate that holds lot l on ground g.
func lotGate(sp c.SpeciesProfile, l seasonLot, g world.LabGround, occupied, habitat bool) int {
	st := seedStage(sp)
	if !g.HasSoil || g.CapacityML == 0 {
		return 0
	}
	if g.ExposureDepthMM() >= sp.FloodDepthMm {
		return 1
	}
	if !sp.LightIndependent && g.LightPermille < st.MinLightPermille {
		return gateDark
	}
	if !sp.LightIndependent && g.LightPermille > st.MaxLightPermille {
		return gateDark + 1
	}
	for i, held := range bedHolds(st, g) {
		if held {
			return gateDry + i
		}
	}
	switch {
	case l.SuitableMS < st.DurationMs:
		return gateAccruing
	case occupied:
		return gateAccruing + 1
	case !habitat:
		return gateAccruing + 2
	}
	return gateAccruing + 3
}

// lotGateDays tallies, per calendar day, the gate holding each annual seed
// lot, and the day's germinations and population-cap denials per species.
// A lot whose bed was suitable at some soil step that day is counted at the
// furthest gate it reached. A lot whose bed was never suitable is counted at
// the gate that held it for the most lit steps (light within the seed
// stage's band), or at "dark" when no step that day was lit. A lot that
// germinates its last seed leaves the bank at that step, so it is counted
// at its gate before then. The four "All" columns test dry, wet, cold and
// hot each on its own: lots held by that condition at every lit step.
type lotGateDays struct {
	w        *csv.Writer
	species  []c.Slug
	profiles map[c.Slug]c.SpeciesProfile
	day      int64
	lots     map[c.SeedLot]*lotDay // keyed by species and support only
	born     map[c.Slug]int
	capped   int64
}

type lotDay struct {
	best   int
	held   [gateAccruing]int // lit steps held at each gate before "accruing"
	lit    int
	always [4]int // lit steps on which each bedHolds condition held
}

func (l *lotDay) gate() int {
	if l.best >= gateAccruing {
		return l.best
	}
	k := gateDark
	for i, n := range l.held {
		if n > l.held[k] {
			k = i
		}
	}
	return k
}

func newLotGateDays(w *csv.Writer, species []c.Slug, profiles map[c.Slug]c.SpeciesProfile) (*lotGateDays, error) {
	header := append([]string{"day", "lots"}, lotGates...)
	header = append(header, "dryAll", "wetAll", "coldAll", "hotAll")
	for _, sp := range species {
		header = append(header, strings.TrimPrefix(string(sp), "flora.")+"Germinated")
	}
	header = append(header, "capacityDenials")
	return &lotGateDays{w: w, species: species, profiles: profiles, day: -1}, w.Write(header)
}

// step reads one soil step of day.
func (g *lotGateDays) step(s *world.State, day int64, lots []seasonLot, plants []seasonPlant) error {
	if day != g.day {
		if err := g.flush(); err != nil {
			return err
		}
		g.day, g.lots, g.born, g.capped = day, map[c.SeedLot]*lotDay{}, map[c.Slug]int{}, 0
	}
	occupied := map[c.BlockPos]bool{}
	for _, p := range plants {
		occupied[p.Support] = true
	}
	for _, l := range lots {
		if !slices.Contains(g.species, l.Species) {
			continue
		}
		sp := g.profiles[l.Species]
		st := seedStage(sp)
		ground := s.LabGroundAt(cellAt(l.Support))
		_, habitat := s.LabHabitat(int(l.Support.X), int(l.Support.Z), l.Species)
		k := lotGate(sp, l, ground, occupied[l.Support], habitat)
		key := c.SeedLot{Species: l.Species, Support: l.Support}
		d := g.lots[key]
		if d == nil {
			d = &lotDay{best: -1}
			g.lots[key] = d
		}
		d.best = max(d.best, k)
		if !sp.LightIndependent && (ground.LightPermille < st.MinLightPermille || ground.LightPermille > st.MaxLightPermille) {
			continue
		}
		d.lit++
		if k < gateAccruing {
			d.held[k]++
		}
		for i, held := range bedHolds(st, ground) {
			if held {
				d.always[i]++
			}
		}
	}
	s.VisitSeedTransfers(func(x world.SeedTransfer) {
		if !slices.Contains(g.species, x.Source.Species) {
			return
		}
		switch x.Cause {
		case "germination":
			g.born[x.Source.Species]++
		case "population_capacity":
			g.capped += x.Count
		}
	})
	return nil
}

func (g *lotGateDays) flush() error {
	if g.day < 0 {
		return nil
	}
	counts := make([]int, len(lotGates))
	var always [4]int
	for _, d := range g.lots {
		counts[d.gate()]++
		for i, n := range d.always {
			if d.lit > 0 && n == d.lit {
				always[i]++
			}
		}
	}
	row := []string{strconv.FormatInt(g.day, 10), strconv.Itoa(len(g.lots))}
	for _, n := range counts {
		row = append(row, strconv.Itoa(n))
	}
	for _, n := range always {
		row = append(row, strconv.Itoa(n))
	}
	for _, sp := range g.species {
		row = append(row, strconv.Itoa(g.born[sp]))
	}
	row = append(row, strconv.FormatInt(g.capped, 10))
	return g.w.Write(row)
}
