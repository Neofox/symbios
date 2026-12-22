package world

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	c "symbios/generated/go/contracts"
)

// Immutable, derived from one population. A staged clone can share the
// index until a plant write invalidates it. Terrain is queried live.
type plantSpace struct {
	boxes  []blockBox
	stems  map[int][]int
	crowns map[patchKey][]int
}

func (s *State) plantPivot(id c.PlantKey, support c.BlockPos) c.Vec3 {
	if e := s.entities[c.EntityID(id)]; e != nil {
		return e.Transform.Position
	}
	if id != "" {
		if i, ok := s.bundle.propIndex(c.SceneryID(id)); ok {
			p := s.bundle.props[i]
			return c.Vec3{X: p.X, Y: p.Y, Z: p.Z}
		}
	}
	spec := s.volume.Spec()
	pivot := blockCentreOf(spec, support)
	pivot.Y += spec.BlockMeters / 2
	return pivot
}

// Use ADR 0012's pivot snap even when a stage changes physical dimensions
// without changing its visual asset.
func (s *State) plantBox(p *plantRecord, st *c.StageProfile) blockBox {
	return s.stageBox(s.plantPivot(p.ID, p.Support), p.Support, p.Rotation, p.AssetID, st)
}

func (s *State) stageBox(pivot c.Vec3, support c.BlockPos, rotation c.QuarterTurns, asset c.Slug, st *c.StageProfile) blockBox {
	spec := s.volume.Spec()
	w, d := int(st.Width), int(st.Depth)
	if rotation%2 != 0 {
		w, d = d, w
	}
	x := int(math.Floor((pivot.X-spec.Origin.X)/spec.BlockMeters - float64(w)/2 + 0.5))
	z := int(math.Floor((pivot.Z-spec.Origin.Z)/spec.BlockMeters - float64(d)/2 + 0.5))
	y := int(support.Y) + 1
	return blockBox{Cell{x, y, z}, Cell{x + w - 1, y + int(st.Height) - 1, z + d - 1}, s.bundle.assets[asset].blocks}
}

func (s *State) plantSpace() *plantSpace {
	if s.plants.space != nil {
		return s.plants.space
	}
	ix := &plantSpace{stems: make(map[int][]int), crowns: make(map[patchKey][]int)}
	rules := s.bundle.fields
	for i := range s.plants.Records {
		p := &s.plants.Records[i]
		st := s.bundle.species[p.Species].stages[p.Stage]
		box := s.plantBox(p, st)
		ix.boxes = append(ix.boxes, box)
		for _, chunk := range chunksIn(s.volume, box) {
			ix.stems[chunk] = append(ix.stems[chunk], i)
		}
		if st.ShadePermille == 0 || p.Stage == "withered" {
			continue
		}
		b, r := cellOf(p.Support), int(st.CanopyRadius)
		// Patches align with world coordinates, including negative origins.
		x0, z0 := b.X-r, b.Z-r
		for z := z0 - ((z0 + rules.originZ) & (patchSide - 1)); z <= b.Z+r; z += patchSide {
			for x := x0 - ((x0 + rules.originX) & (patchSide - 1)); x <= b.X+r; x += patchSide {
				key := rules.patchKey(x, z)
				ix.crowns[key] = append(ix.crowns[key], i)
			}
		}
	}
	s.plants.space = ix
	return ix
}

// At creation and restore, owners and stages are validated before building
// the index. Every stem contains the cell above its support, so intersecting
// boxes also catch duplicate supports. Crowns impose no such restriction.
func (s *State) validateStemSpace() error {
	ix := s.plantSpace()
	for i, box := range ix.boxes {
		id := s.plants.Records[i].ID
		if !s.volume.Inside(box.min.X, box.min.Y, box.min.Z) || !s.volume.Inside(box.max.X, box.max.Y, box.max.Z) {
			return fmt.Errorf("world: plant %s footprint outside block volume", id)
		}
		for _, chunk := range chunksIn(s.volume, box) {
			for _, j := range ix.stems[chunk] {
				if j >= i {
					break
				}
				if box.intersects(ix.boxes[j]) {
					return fmt.Errorf("world: overlapping stems %s and %s", s.plants.Records[j].ID, id)
				}
			}
		}
	}
	return nil
}

func (s *State) plantLight(bed Cell, height int, self c.PlantKey) int64 {
	sample, _ := s.FieldAt(bed)
	return s.shadedLight(bed, height, self, sample.LightPermille)
}

func (s *State) shadedLight(bed Cell, height int, self c.PlantKey, light int64) int64 {
	if light == 0 {
		return 0
	}
	var shade int64
	for _, i := range s.plantSpace().crowns[s.bundle.fields.patchKey(bed.X, bed.Z)] {
		p := &s.plants.Records[i]
		b := cellOf(p.Support)
		sp := s.bundle.species[p.Species]
		st := sp.stages[p.Stage]
		dx, dz, r := b.X-bed.X, b.Z-bed.Z, int(st.CanopyRadius)
		if p.ID == self || b.Y+int(st.Height) <= bed.Y+height || dx*dx+dz*dz > r*r {
			continue
		}
		// FieldAt already screened the receiver. Only crowns in the same
		// open vertical space can intercept its incoming sky light.
		_, col := s.fieldColumn(b.X, b.Z)
		if len(col) == 0 || col[len(col)-1].bed != b {
			continue
		}
		shade += p.crownShade(sp, st)
		if shade >= 1000 {
			return 0
		}
	}
	return light * (1000 - shade) / 1000
}

type growthIntent struct {
	bed      Cell
	owner    c.PlantKey // empty for a seed cohort
	index    int        // canonical record or lot index
	stage    *c.StageProfile
	box      blockBox
	cost     plantStock
	products []c.ItemStack
}

type growthDecision struct {
	growthIntent
	ordinal          int64
	allowed, stalled bool
}

func (box blockBox) intersects(other blockBox) bool {
	return box.min.X <= other.max.X && box.max.X >= other.min.X && box.min.Y <= other.max.Y && box.max.Y >= other.min.Y && box.min.Z <= other.max.Z && box.max.Z >= other.min.Z
}

func (s *State) growthClear(g growthIntent, reserved map[int][]blockBox) bool {
	v, box := s.volume, g.box
	if !v.Inside(box.min.X, box.min.Y, box.min.Z) || !v.Inside(box.max.X, box.max.Y, box.max.Z) {
		return false
	}
	ix := s.plantSpace()
	for _, chunk := range chunksIn(v, box) {
		for _, i := range ix.stems[chunk] {
			if (g.owner == "" || s.plants.Records[i].ID != g.owner) && box.intersects(ix.boxes[i]) {
				return false
			}
		}
		for _, other := range reserved[chunk] {
			if box.intersects(other) {
				return false
			}
		}
		for _, j := range s.bundle.propsByChunk[chunk] {
			kind := s.bundle.sceneryKind(int(j))
			if kind.Species == nil && (kind.BlocksBuilding || kind.BlocksWalking) && !s.isCleared(int(j)) && box.intersects(s.bundle.propBoxes[j]) {
				return false
			}
		}
	}
	for y := box.min.Y; y <= box.max.Y; y++ {
		for z := box.min.Z; z <= box.max.Z; z++ {
			for x := box.min.X; x <= box.max.X; x++ {
				if s.solid(v.At(x, y, z)) {
					return false
				}
			}
		}
	}
	return true
}

// All opening stems keep precedence. Draw among physically viable seeds
// with the same support, weighting each individual equally. Reserve the
// whole winner before visiting the next support, without editing any owner.
func (s *State) reserveGrowth(intents []growthIntent) []growthDecision {
	if len(intents) == 0 {
		return nil
	}
	slices.SortFunc(intents, func(a, b growthIntent) int { return cmp.Or(compareBed(a.bed, b.bed), cmp.Compare(a.index, b.index)) })
	reserved := make(map[int][]blockBox)
	reserve := func(box blockBox) {
		for _, chunk := range chunksIn(s.volume, box) {
			reserved[chunk] = append(reserved[chunk], box)
		}
	}
	for _, id := range s.order {
		e := s.entities[id]
		if e.Kind == c.EntityKindFlora || e.Kind == c.EntityKindAnimal {
			continue // an animal makes room for a plant
		}
		if body, ok := s.bodyOf(e); ok {
			body.blocking = true
			reserve(body)
		} else if box, err := s.bundle.entityBox(*e); err == nil {
			reserve(box)
		}
	}
	var decisions []growthDecision
	count := len(s.plants.Records)
	for len(intents) > 0 {
		g := intents[0]
		if g.owner != "" {
			ok := s.growthClear(g, reserved)
			if ok {
				reserve(g.box)
			}
			decisions = append(decisions, growthDecision{growthIntent: g, allowed: ok})
			intents = intents[1:]
			continue
		}
		viable := intents[:0]
		total := 0
		for len(intents) > 0 && intents[0].bed == g.bed {
			candidate := intents[0]
			intents = intents[1:]
			if s.growthClear(candidate, reserved) {
				viable = append(viable, candidate)
				total += int(s.plants.Lots[candidate.index].Count)
			}
		}
		rank := 0
		if total > 1 {
			rank = s.plants.RNG.IntN(total)
		}
		for _, candidate := range viable {
			n := int(s.plants.Lots[candidate.index].Count)
			if rank >= n {
				rank -= n
				continue
			}
			ok := count < 32768
			if ok {
				count++
				reserve(candidate.box)
			}
			decisions = append(decisions, growthDecision{growthIntent: candidate, ordinal: int64(rank), allowed: ok, stalled: !ok})
			break
		}
	}
	return decisions
}
