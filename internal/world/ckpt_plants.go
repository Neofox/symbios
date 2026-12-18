package world

import (
	"slices"

	"symbios/generated/go/contracts"
)

func encodePlants(p *plantState, s *State) ([]byte, error) {
	c := &recordCodec{room: maxEnvelopeBytes, data: make([]byte, 0, min(len(p.Records), 32768)*128)}
	c.plants(p, s)
	return c.data, c.finish()
}

func decodePlants(data []byte, s *State) (*plantState, error) {
	c := newRecordReader(data, s)
	p := new(plantState)
	c.plants(p, s)
	return p, c.finish()
}

// Stems occupy one face each. Seed and litter cohorts can survive cover,
// so the bound must include hidden soil as well as current terrain.
func (c *recordCodec) plants(p *plantState, s *State) {
	cells := checkpointCells(s.volume)
	species := len(s.bundle.species)
	if species == 0 {
		cells = 0
	}
	recordSlice(c, &p.Records, "plant", min(32768, cells), 32)
	rows := make([]*plantRecord, len(p.Records))
	for i := range p.Records {
		if c.err != nil {
			return
		}
		r := &p.Records[i]
		rows[i] = r
		recordString(c, &r.ID)
		recordString(c, &r.Species)
		recordString(c, &r.AssetID)
		recordString(c, &r.Stage)
		recordString(c, &r.LimitingFactor)
		recordSlice(c, &r.Products, "product", 8, 2)
		for j := range r.Products {
			recordString(c, &r.Products[j].ItemType)
			c.values(&r.Products[j].Quantity)
		}
	}
	recordColumns(c, rows,
		func(r *plantRecord) *int64 { return &r.Support.X },
		func(r *plantRecord) *int64 { return &r.Support.Y },
		func(r *plantRecord) *int64 { return &r.Support.Z },
		func(r *plantRecord) *int64 { return (*int64)(&r.Rotation) },
		func(r *plantRecord) *int64 { return &r.AgeMS },
		func(r *plantRecord) *int64 { return &r.ProgressPermille },
		func(r *plantRecord) *int64 { return &r.Biomass },
		func(r *plantRecord) *int64 { return &r.NutrientReserve },
		func(r *plantRecord) *int64 { return &r.ProductionRemainder },
		func(r *plantRecord) *int64 { return &r.TurnoverRemainder },
		func(r *plantRecord) *int64 { return &r.MaintenanceRemainder },
		func(r *plantRecord) *int64 { return &r.ProgressRemainder },
		func(r *plantRecord) *int64 { return &r.StressMS },
		func(r *plantRecord) *int64 { return &r.LightPermille },
		func(r *plantRecord) *int64 { return &r.EffectiveLightPermille },
		func(r *plantRecord) *int64 { return &r.CompetingWaterML },
		func(r *plantRecord) *int64 { return &r.CompetingNutrients },
		func(r *plantRecord) *int64 { return &r.ConditionPermille },
		func(r *plantRecord) *int64 { return &r.WaterRequestedML },
		func(r *plantRecord) *int64 { return &r.WaterUptakeML },
		func(r *plantRecord) *int64 { return &r.NutrientsRequested },
		func(r *plantRecord) *int64 { return &r.NutrientsTaken },
		func(r *plantRecord) *int64 { return &r.TranspiredML },
		func(r *plantRecord) *int64 { return &r.WaterRemainder },
		func(r *plantRecord) *int64 { return &r.NutrientRemainder },
		func(r *plantRecord) *int64 { return &r.ConditionRemainder },
		func(r *plantRecord) *int64 { return &r.SubmergedMS },
		func(r *plantRecord) *int64 { return &r.TranspirationRemainder },
	)
	// Only a bundle with a dormant species stores each plant's dormancy
	// flag and warm run. The section of the installed island, which has
	// none, keeps its bytes. Bare is derived from the flag and the species.
	if s.bundle.dormancy() {
		for _, r := range rows {
			if on := c.flag(r.Dormant); c.reading {
				r.Dormant = on
			}
			c.values(&r.WarmMS)
		}
	} else if !c.reading && slices.ContainsFunc(p.Records, func(r plantRecord) bool { return r.Dormant || r.WarmMS != 0 }) {
		c.fail("dormant plant without a dormant species")
	}
	if c.reading {
		for i := range p.Records {
			r := &p.Records[i]
			if !c.inside(r.Support) {
				c.fail("plant support outside volume at record %d", i)
				return
			}
			if sp := s.bundle.species[r.Species]; sp != nil {
				r.Bare = r.Dormant && sp.Deciduous
			}
		}
	}
	recordSlice(c, &p.Lots, "seed cohort", min(cells, maxEnvelopeBytes/16)*16, 9)
	for i := range p.Lots {
		if c.err != nil {
			return
		}
		v := &p.Lots[i]
		c.support(&v.Support)
		recordString(c, &v.Species)
		c.values(&v.AgeMs, &v.Count, (*int64)(&v.Released), &v.FirstOrdinal, &v.SuitableMS)
	}
	// At most one new litter age per tick, species and supporting bed.
	// Saturate each factor before multiplication, even for the last tick.
	ages := min(int64(s.Tick), int64(maxEnvelopeBytes)-1) + 1
	perFace := min(int(ages), maxEnvelopeBytes/max(1, species)) * species
	maxLitter := min(cells, maxEnvelopeBytes/max(1, perFace)) * perFace
	recordSlice(c, &p.Litter, "litter", maxLitter, 10)
	for i := range p.Litter {
		if c.err != nil {
			return
		}
		v := &p.Litter[i]
		c.support(&v.Support)
		recordString(c, &v.Species)
		c.values(&v.Held, &v.AgeMS, &v.Mass, &v.Nutrients, &v.MassRemainder, &v.NutrientRemainder)
	}
	c.values(&p.OpeningMass, &p.OpeningNutrients, &p.AddedMass, &p.AddedNutrients, &p.ExportedMass, &p.ExportedNutrients,
		&p.RemovedMass, &p.RemovedNutrients, &p.OnSiteSeedMass, &p.OnSiteSeedNutrients, &p.ProducedMass, &p.RespiredMass,
		&p.DecomposedMass, &p.HarvestedMass, &p.HarvestedNutrients, &p.ExcavatedMass, &p.ExcavatedNutrients, &p.ExportedSeedMass, &p.ExportedSeedNutrients)
	if ordinal := c.unsigned(p.NextOrdinal); c.reading {
		p.NextOrdinal = ordinal
	}
	if c.err != nil {
		return
	}
	// The complete PCG state occupies the rest of the section. Its own
	// decoder checks the magic and exact size, including trailing bytes.
	if c.reading {
		p.RNG = new(Rand)
		c.err = p.RNG.UnmarshalBinary(c.data)
		c.data = nil
	} else if p.RNG == nil {
		c.fail("missing plant RNG")
	} else {
		data, err := p.RNG.MarshalBinary()
		c.err = err
		c.data = append(c.data, data...)
	}
}

func (c *recordCodec) support(pos *contracts.BlockPos) {
	c.values(&pos.X, &pos.Y, &pos.Z)
	if c.reading && !c.inside(*pos) {
		c.fail("plant support outside volume")
	}
}

func (c *recordCodec) inside(pos contracts.BlockPos) bool {
	return uint64(pos.X) < uint64(c.width) && uint64(pos.Y) < uint64(c.height) && uint64(pos.Z) < uint64(c.depth)
}
