package main

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	c "symbios/generated/go/contracts"
	"symbios/internal/blocks"
	"symbios/internal/world"
)

// homeMilestones are the home trip's proofs, in the order the creature must
// complete them.
var homeMilestones = []string{
	"sleep in the bed",
	"salvage cut stone from a ruin wall",
	"gather reeds, make rope, cut a log and make planks",
	"craft ladders",
	"place and climb ladders on the watchtower to its top",
	"dig and rebuild a cottage wall block",
	"pick up the table, dig and rebuild its floor block and place the table",
	"climb a cottage ladder and replace an eave block",
}

// homeLedger is the home proof's checkpointed state, beside the shared
// workshop ledger.
type homeLedger struct {
	Reached []c.Tick // the completion tick of each milestone, in order
	// Progress inside the current milestone.
	Asleep                                       int64 // ticks asleep in the bed under the current sleep
	Reeds, Rope, Log, Plank, TableLifted, Relaid bool
	Rung                                         int64 // the highest tower ladder cell climbed to on a line that starts on the ground
	Open                                         *homeEdit
	Ladders                                      []homeLadder
	Created                                      []c.EntityID // every entity the trip created
	Table                                        c.EntityID   // the table set back
	Closing                                      homeClosing
}

// homeEdit is a dug building block awaiting its rebuild.
type homeEdit struct {
	Cell      c.BlockPos
	Material  c.BlockMaterialSlug
	Milestone int
}

// homeLadder is a ladder the trip placed, by the structure its back rests on.
type homeLadder struct {
	ID       c.EntityID
	Cell     c.BlockPos
	Rotation c.QuarterTurns
	On       string // tower, cottage or terrain
}

// homeClosing is the end state against the opening.
type homeClosing struct {
	Tick    c.Tick
	Cells   int // cottage cells compared
	Ladders int // trip ladders still standing
	Table   c.EntityID
	Diff    []string
}

type homeAudit struct {
	*workshopAudit
	homeLedger
	opening *homeOpening
}

// homeCheckpoint is the audit snapshot: both ledgers, as named members.
type homeCheckpoint struct {
	Workshop workshopLedger
	Home     homeLedger
}

func newHomeAudit(base *workshopAudit) (tripAudit, error) {
	o, err := base.run.homeOpening()
	if err != nil {
		return nil, err
	}
	a := &homeAudit{workshopAudit: base, opening: o}
	base.completed = a.completed
	return a, nil
}

func restoreHomeAudit(base *workshopAudit, raw []byte) (tripAudit, error) {
	var cp homeCheckpoint
	if err := json.Unmarshal(raw, &cp, json.RejectUnknownMembers(true)); err != nil {
		return nil, err
	}
	t, err := newHomeAudit(base)
	if err != nil {
		return nil, err
	}
	a := t.(*homeAudit)
	a.workshopLedger, a.homeLedger = cp.Workshop, cp.Home
	return a, nil
}

func (a *homeAudit) boundary(s *world.State, binding [32]byte) (workshopWindow, []byte, error) {
	return a.window(s, binding, homeCheckpoint{a.workshopLedger, a.homeLedger})
}

func (a *homeAudit) visit(s *world.State, events []c.WorldEvent) error {
	if s.Tick == 0 {
		a.homeLedger = homeLedger{}
	}
	if err := a.workshopAudit.visit(s, events); err != nil {
		return err
	}
	walker := s.Entity(islandWalker)
	feet := a.opening.cellOf(walker.Transform.Position)
	commands := a.run.in.Commands
	if a.Status == "running" && a.Next < len(commands) && commands[a.Next].Command.Action.SleepParams != nil {
		if !walker.Creature.Asleep {
			return errors.New("awake during sleep")
		}
		if a.inBed(commands[a.Next].Command.Action.SleepParams, walker.Transform.Position) {
			a.Asleep++
		}
	}
	// The climb: every tick the feet stand up a tower ladder the trip
	// placed, on a line that starts on the ground, keep the highest such rung.
	if a.up(feet, "tower") && a.fromGround(feet) {
		a.Rung = max(a.Rung, feet.Y)
	}
	if s.Tick == a.run.end {
		return a.close(s)
	}
	return nil
}

// inBed reports whether a sleep targets the opening bed, still at its
// opening place, with the feet within the sleep range of its footprint.
func (a *homeAudit) inBed(p *c.SleepParams, feet c.Vec3) bool {
	bed := a.opening.bed
	if p.TargetEntityID == nil || *p.TargetEntityID != bed.ID {
		return false
	}
	return a.opening.footprintDistance(*bed.Construction, feet) <= 2
}

func (a *homeAudit) ladderAt(cell c.BlockPos) *homeLadder {
	for i := range a.Ladders {
		if a.Ladders[i].Cell == cell {
			return &a.Ladders[i]
		}
	}
	return nil
}

// completed advances the milestones with one completed command.
func (a *homeAudit) completed(s *world.State, entry c.LabCommand, x workshopTransaction) error {
	p := entry.Command.Action
	o := a.opening
	walker := s.Entity(islandWalker)
	feet := o.cellOf(walker.Transform.Position)
	if x.created != nil {
		id := x.created.EntityID
		if o.ids[id] || slices.Contains(a.Created, id) {
			return fmt.Errorf("reused entity id %s", id)
		}
		a.Created = append(a.Created, id)
	}
	// step names the milestone this command advances, if any.
	step := -1
	var edit *c.BlockCellChange
	if x.edit != nil && len(x.edit.Changes) == 1 {
		edit = &x.edit.Changes[0]
	}
	switch {
	case p.SleepParams != nil:
		if a.inBed(p.SleepParams, walker.Transform.Position) && a.Asleep > 0 {
			step = 0
		}
		a.Asleep = 0
	case p.DigParams != nil && edit != nil:
		at := edit.B
		switch {
		case o.ruin(at) && edit.From == "cut_stone":
			step = 1
		case o.walls[at]:
			step = 5
		case o.floor[at] && o.under(o.table, at):
			step = 6
		case o.eaves[at]:
			step = 7
		}
	case p.BuildBlockParams != nil && edit != nil:
		if a.Open != nil && a.Open.Cell == edit.B {
			step = a.Open.Milestone
		}
	case p.GatherParams != nil && p.GatherParams.ItemType != nil && *p.GatherParams.ItemType == "material.reed":
		step = 2
	case p.ClearParams != nil && slices.ContainsFunc(x.changes, func(v c.InventoryChangedEvent) bool { return v.ItemType == "block.log" && v.Delta > 0 }):
		step = 2
	case p.CraftParams != nil:
		switch p.CraftParams.RecipeID {
		case "recipe.reed_rope", "recipe.plank":
			step = 2
		case "recipe.ladder":
			step = 3
		}
	case p.PlaceParams != nil && p.PlaceParams.ItemType == "furniture.ladder":
		l := homeLadder{ID: x.created.EntityID, Cell: p.PlaceParams.Cell, Rotation: p.PlaceParams.Rotation, On: o.mountedOn(p.PlaceParams.Cell, p.PlaceParams.Rotation)}
		a.Ladders = append(a.Ladders, l)
		if l.On == "tower" {
			step = 4
		}
	case p.MoveToParams != nil && o.towerTop(feet):
		step = 4
	case p.PickUpParams != nil && p.PickUpParams.TargetEntityID == o.table.ID:
		step = 6
	case p.PlaceParams != nil && p.PlaceParams.ItemType == "furniture.table":
		step = 6
	}
	m := len(a.Reached)
	switch {
	case step < 0 || step < m:
		return nil
	case step > m:
		if m == len(homeMilestones) {
			return nil
		}
		why := ""
		if m == 4 {
			why = "; no line of the trip's tower ladders was climbed from the ground"
			if a.Rung > 0 {
				why = fmt.Sprintf("; the trip's tower ladder line was climbed from the ground to y %d", a.Rung)
			}
		}
		return judgeError("home_trip", fmt.Errorf("milestone %d (%s) not done before a step of milestone %d (%s) at tick %d%s", m+1, homeMilestones[m], step+1, homeMilestones[step], s.Tick, why))
	}
	fail := func(format string, args ...any) error {
		return judgeError("home_trip", fmt.Errorf("milestone %d (%s): %s", m+1, homeMilestones[m], fmt.Sprintf(format, args...)))
	}
	done := false
	switch m {
	case 0:
		done = true
	case 1:
		done = slices.ContainsFunc(x.changes, func(v c.InventoryChangedEvent) bool { return v.ItemType == "block.cut_stone" && v.Delta == 1 })
	case 2:
		switch {
		case p.GatherParams != nil:
			a.Reeds = true
		case p.ClearParams != nil:
			a.Log = true
		case p.CraftParams.RecipeID == "recipe.reed_rope":
			a.Rope = a.Rope || a.Reeds
		case p.CraftParams.RecipeID == "recipe.plank":
			a.Plank = a.Plank || a.Log
		}
		done = a.Reeds && a.Rope && a.Log && a.Plank
	case 3:
		done = true
	case 4:
		// Arrival on the top course counts only once the trip's own line
		// of tower ladders, unbroken from the ground, has been climbed to
		// that course: a rung level with the top blocks, one step below the
		// arrival. Reaching the top any other way does not: neither a line
		// that stops short, nor ladders that start on the tower's own walls.
		done = p.MoveToParams != nil && a.Rung >= feet.Y-1
	case 5, 7:
		if m == 7 && !a.up(feet, "cottage") {
			return fail("edit at %v made from %v, not from up a cottage ladder", edit.B, feet)
		}
		relaid, err := a.relay(edit, m)
		if err != nil {
			return fail("%v", err)
		}
		done = relaid
	case 6:
		switch {
		case p.PickUpParams != nil:
			a.TableLifted = true
		case !a.TableLifted:
			return fail("floor or table before the table was lifted")
		case p.PlaceParams != nil:
			e := s.Entity(x.created.EntityID)
			want := o.table
			if !a.Relaid || e == nil || e.Construction == nil || e.Construction.Anchor != want.Construction.Anchor || e.Construction.Rotation != want.Construction.Rotation || e.Transform != want.Transform {
				return fail("table %s set at %v, not back at %v", x.created.EntityID, p.PlaceParams.Cell, want.Construction.Anchor)
			}
			a.Table = e.ID
			done = true
		default:
			relaid, err := a.relay(edit, m)
			if err != nil {
				return fail("%v", err)
			}
			a.Relaid = a.Relaid || relaid
		}
	}
	if done {
		a.Reached = append(a.Reached, s.Tick)
		a.Open = nil
	}
	return nil
}

// relay pairs a dig with the rebuild of the same cell in the same
// material: it reports true on the rebuild.
func (a *homeAudit) relay(edit *c.BlockCellChange, m int) (bool, error) {
	if edit.To == "air" {
		if a.Open != nil {
			return false, fmt.Errorf("%v dug while %v is open", edit.B, a.Open.Cell)
		}
		a.Open = &homeEdit{Cell: edit.B, Material: edit.From, Milestone: m}
		return false, nil
	}
	if edit.To != a.Open.Material {
		return false, fmt.Errorf("%v rebuilt in %s, not %s", edit.B, edit.To, a.Open.Material)
	}
	a.Open = nil
	return true, nil
}

// up reports feet standing up a line of the trip's ladders on a structure:
// in one of its ladders with another below it, off the ground.
func (a *homeAudit) up(feet c.BlockPos, on string) bool {
	l, below := a.ladderAt(feet), a.ladderAt(c.BlockPos{X: feet.X, Y: feet.Y - 1, Z: feet.Z})
	return l != nil && below != nil && l.On == on && below.On == on
}

// fromGround reports a rung whose line of the trip's ladders runs unbroken
// down to natural ground: not to masonry, its rubble or a block the trip built.
func (a *homeAudit) fromGround(rung c.BlockPos) bool {
	for a.ladderAt(rung) != nil {
		rung.Y--
	}
	return a.opening.natural[a.opening.at(rung)]
}

// close compares the end state with the opening: every cottage cell, every
// opening object of the cottage, the table set back and every trip ladder.
// Nothing else that the trip placed may still stand, anywhere.
func (a *homeAudit) close(s *world.State) error {
	o := a.opening
	w, err := s.BlockWorld(nil)
	if err != nil {
		return err
	}
	v, err := blocks.NewVolume(w, a.run.data.Manifest.Blocks)
	if err != nil {
		return err
	}
	end := homeClosing{Tick: s.Tick, Table: a.Table}
	for y := o.lo.Y; y <= o.hi.Y; y++ {
		for z := o.lo.Z; z <= o.hi.Z; z++ {
			for x := o.lo.X; x <= o.hi.X; x++ {
				end.Cells++
				at := c.BlockPos{X: x, Y: y, Z: z}
				if got := w.Materials[v.At(int(x), int(y), int(z))]; got != o.box[at] {
					end.Diff = append(end.Diff, fmt.Sprintf("%v %s, opening %s", at, got, o.box[at]))
				}
			}
		}
	}
	for _, want := range o.objects {
		if want.ID == o.table.ID {
			want.ID = a.Table
		}
		e := s.Entity(want.ID)
		if e == nil || e.Construction == nil || *e.Construction != *want.Construction || e.Transform != want.Transform || e.PlacedItemType == nil || *e.PlacedItemType != *want.PlacedItemType {
			end.Diff = append(end.Diff, fmt.Sprintf("object %s (%s) moved or missing", want.ID, *want.PlacedItemType))
		}
	}
	for _, l := range a.Ladders {
		if e := s.Entity(l.ID); e != nil && e.Construction != nil && e.Construction.Anchor == l.Cell && e.Construction.Rotation == l.Rotation {
			end.Ladders++
		} else {
			end.Diff = append(end.Diff, fmt.Sprintf("ladder %s gone from %v", l.ID, l.Cell))
		}
	}
	for _, id := range a.Created {
		if s.Entity(id) != nil && id != a.Table && !slices.ContainsFunc(a.Ladders, func(l homeLadder) bool { return l.ID == id }) {
			end.Diff = append(end.Diff, fmt.Sprintf("stray %s (%s)", id, a.Placed[id]))
		}
	}
	a.Closing = end
	if len(end.Diff) > 0 {
		return judgeError("home_trip", fmt.Errorf("closing state differs from the opening cottage: %s", strings.Join(end.Diff, "; ")))
	}
	return nil
}

func (a *homeAudit) verdicts() []workshopVerdict {
	out := make([]workshopVerdict, 0, len(homeMilestones)+1)
	for i, name := range homeMilestones {
		out = append(out, workshopVerdict{name, i < len(a.Reached)})
	}
	return append(out, workshopVerdict{"closing state equals the opening cottage plus the trip's ladders", a.Closing.Tick == a.run.end && len(a.Closing.Diff) == 0})
}

func (a *homeAudit) finish() error {
	if len(a.Jobs) > 0 || a.Status != "" {
		return errors.New("missing collection or completed action")
	}
	var missing []string
	for i, v := range a.verdicts() {
		if !v.ok {
			missing = append(missing, fmt.Sprintf("%d %s", i+1, v.name))
		}
	}
	if len(missing) > 0 {
		return judgeError("home_trip", fmt.Errorf("missing home proof: %s", strings.Join(missing, ", ")))
	}
	return nil
}

// homeOpening is what the audit knows of the installed island before the
// trip, derived from the bundle and its opening entities alone.
type homeOpening struct {
	spec    c.BlockVolumeSpec
	volume  *blocks.Volume
	names   []c.BlockMaterialSlug
	natural map[c.BlockMaterialSlug]bool // the ground's own materials
	ids     map[c.EntityID]bool
	bed     c.Entity
	table   c.Entity
	objects []c.Entity // the opening furniture inside the cottage
	// The cottage: its building blocks, connected to the door's sill, and
	// every cell of their bounding box with its opening material.
	lo, hi                       c.BlockPos
	box                          map[c.BlockPos]c.BlockMaterialSlug
	cottage, walls, floor, eaves map[c.BlockPos]bool
	masonry                      map[c.BlockPos]*homeStructure
}

// homeStructure is one connected mass of masonry: the tower when its
// footprint spans at least six blocks both ways, a ruin wall when it is one
// block thick.
type homeStructure struct {
	lo, hi c.BlockPos
}

func (h *homeStructure) tower() bool { return h.hi.X-h.lo.X >= 5 && h.hi.Z-h.lo.Z >= 5 }
func (h *homeStructure) wall() bool  { return h.hi.X == h.lo.X || h.hi.Z == h.lo.Z }

// The cottage's opening objects: door, windows, bed, table and lantern.
const homeDoor c.EntityID = "ent_000032"

func (r *workshopRun) homeOpening() (*homeOpening, error) {
	if r.home != nil {
		return r.home, nil
	}
	s, err := world.NewState(r.data.Bundle, r.data.Entities)
	if err != nil {
		return nil, err
	}
	w, err := s.BlockWorld(nil)
	if err != nil {
		return nil, err
	}
	v, err := blocks.NewVolume(w, r.data.Manifest.Blocks)
	if err != nil {
		return nil, err
	}
	o := &homeOpening{spec: r.data.Manifest.Blocks.Volume, volume: v, natural: map[c.BlockMaterialSlug]bool{}, ids: map[c.EntityID]bool{}, masonry: map[c.BlockPos]*homeStructure{}}
	o.names = w.Materials
	category := map[c.BlockMaterialSlug]c.BlockCategory{}
	for _, m := range r.data.Manifest.Blocks.Materials {
		category[m.Slug] = m.Category
		o.natural[m.Slug] = m.Category == "ground" || m.Category == "bedrock"
	}
	var door *c.Entity
	for i, e := range r.data.Entities {
		o.ids[e.ID] = true
		switch e.ID {
		case homeBed:
			o.bed = e
		case homeTable:
			o.table = e
		case homeDoor:
			door = &r.data.Entities[i]
		}
	}
	if door == nil || door.Construction == nil || o.bed.Construction == nil || o.table.Construction == nil {
		return nil, errors.New("home opening lacks the cottage's door, bed or table")
	}
	// The cottage: building blocks connected to the door's sill, within
	// sixteen blocks of it.
	sill := door.Construction.Anchor
	sill.Y--
	cottage := o.flood(sill, 16, func(m c.BlockMaterialSlug) bool { return category[m] == "building" })
	if len(cottage) < 100 {
		return nil, fmt.Errorf("home opening: cottage of %d blocks", len(cottage))
	}
	o.lo, o.hi = cottage[0], cottage[0]
	for _, b := range cottage {
		o.lo = c.BlockPos{X: min(o.lo.X, b.X), Y: min(o.lo.Y, b.Y), Z: min(o.lo.Z, b.Z)}
		o.hi = c.BlockPos{X: max(o.hi.X, b.X), Y: max(o.hi.Y, b.Y), Z: max(o.hi.Z, b.Z)}
	}
	o.box = map[c.BlockPos]c.BlockMaterialSlug{}
	for y := o.lo.Y; y <= o.hi.Y; y++ {
		for z := o.lo.Z; z <= o.hi.Z; z++ {
			for x := o.lo.X; x <= o.hi.X; x++ {
				at := c.BlockPos{X: x, Y: y, Z: z}
				o.box[at] = o.at(at)
			}
		}
	}
	roof := o.hi.Y
	for _, b := range cottage {
		if o.at(b) == "clay_tile" {
			roof = min(roof, b.Y)
		}
	}
	o.cottage, o.walls, o.floor, o.eaves = map[c.BlockPos]bool{}, map[c.BlockPos]bool{}, map[c.BlockPos]bool{}, map[c.BlockPos]bool{}
	for _, b := range cottage {
		o.cottage[b] = true
		switch m := o.at(b); {
		case b.Y == o.lo.Y && m == "plank":
			o.floor[b] = true
		case m == "clay_tile" && b.Y == roof:
			o.eaves[b] = true
		case b.Y > o.lo.Y && b.Y < roof:
			o.walls[b] = true
		}
	}
	for _, e := range r.data.Entities {
		if k := e.Construction; k != nil && e.PlacedItemType != nil && k.Anchor.X >= o.lo.X && k.Anchor.X <= o.hi.X && k.Anchor.Z >= o.lo.Z && k.Anchor.Z <= o.hi.Z && k.Anchor.Y >= o.lo.Y && k.Anchor.Y <= o.hi.Y {
			o.objects = append(o.objects, e)
		}
	}
	if len(o.floor) == 0 || len(o.eaves) == 0 || len(o.walls) == 0 || !slices.ContainsFunc(o.objects, func(e c.Entity) bool { return e.ID == homeTable }) {
		return nil, errors.New("home opening: cottage without floor, walls, eaves or table")
	}
	r.home = o
	return o, nil
}

func (o *homeOpening) at(b c.BlockPos) c.BlockMaterialSlug {
	if !o.volume.Inside(int(b.X), int(b.Y), int(b.Z)) {
		return ""
	}
	return o.names[o.volume.At(int(b.X), int(b.Y), int(b.Z))]
}

// flood collects the 6-connected opening blocks whose material keep admits,
// within reach blocks of start on each axis, in a fixed order.
func (o *homeOpening) flood(start c.BlockPos, reach int64, keep func(c.BlockMaterialSlug) bool) []c.BlockPos {
	if !keep(o.at(start)) {
		return nil
	}
	seen := map[c.BlockPos]bool{start: true}
	out := []c.BlockPos{start}
	for i := 0; i < len(out); i++ {
		b := out[i]
		for _, d := range []c.BlockPos{{X: 1}, {X: -1}, {Y: 1}, {Y: -1}, {Z: 1}, {Z: -1}} {
			n := c.BlockPos{X: b.X + d.X, Y: b.Y + d.Y, Z: b.Z + d.Z}
			if seen[n] || abs64(n.X-start.X) > reach || abs64(n.Y-start.Y) > reach || abs64(n.Z-start.Z) > reach || !keep(o.at(n)) {
				continue
			}
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

// structure is the masonry mass holding b in the opening, if any.
func (o *homeOpening) structure(b c.BlockPos) *homeStructure {
	if h, ok := o.masonry[b]; ok {
		return h
	}
	cells := o.flood(b, 24, func(m c.BlockMaterialSlug) bool { return m == "cut_stone" || m == "stone_wall" })
	if len(cells) == 0 {
		o.masonry[b] = nil
		return nil
	}
	h := &homeStructure{lo: cells[0], hi: cells[0]}
	for _, x := range cells {
		h.lo = c.BlockPos{X: min(h.lo.X, x.X), Y: min(h.lo.Y, x.Y), Z: min(h.lo.Z, x.Z)}
		h.hi = c.BlockPos{X: max(h.hi.X, x.X), Y: max(h.hi.Y, x.Y), Z: max(h.hi.Z, x.Z)}
	}
	for _, x := range cells {
		o.masonry[x] = h
	}
	return h
}

func (o *homeOpening) ruin(b c.BlockPos) bool {
	h := o.structure(b)
	return h != nil && h.wall() && !h.tower()
}

// mountedOn names what a ladder's back rests on: its mount cell (ADR 0012
// ladders: behind the ladder at its rotation).
func (o *homeOpening) mountedOn(cell c.BlockPos, turn c.QuarterTurns) string {
	back := []c.BlockPos{{Z: -1}, {X: -1}, {Z: 1}, {X: 1}}[turn%4]
	mount := c.BlockPos{X: cell.X + back.X, Y: cell.Y, Z: cell.Z + back.Z}
	if o.cottage[mount] {
		return "cottage"
	}
	if h := o.structure(mount); h != nil && h.tower() {
		return "tower"
	}
	return "terrain"
}

// towerTop reports feet standing on the tower's highest course: on a
// tower block whose mass rises no higher.
func (o *homeOpening) towerTop(feet c.BlockPos) bool {
	below := c.BlockPos{X: feet.X, Y: feet.Y - 1, Z: feet.Z}
	h := o.structure(below)
	return h != nil && h.tower() && below.Y == h.hi.Y
}

// under reports whether a block lies under an object's footprint.
func (o *homeOpening) under(e c.Entity, b c.BlockPos) bool {
	k := e.Construction
	w, d := int64(k.Footprint.Width), int64(k.Footprint.Depth)
	if k.Rotation%2 == 1 {
		w, d = d, w
	}
	return b.Y == k.Anchor.Y-1 && b.X >= k.Anchor.X && b.X < k.Anchor.X+w && b.Z >= k.Anchor.Z && b.Z < k.Anchor.Z+d
}

// footprintDistance is the horizontal distance in metres from feet to the
// nearest point of an object's footprint.
func (o *homeOpening) footprintDistance(k c.Construction, feet c.Vec3) float64 {
	w, d := float64(k.Footprint.Width), float64(k.Footprint.Depth)
	if k.Rotation%2 == 1 {
		w, d = d, w
	}
	b := o.spec.BlockMeters
	x0, z0 := o.spec.Origin.X+b*float64(k.Anchor.X), o.spec.Origin.Z+b*float64(k.Anchor.Z)
	dx := max(x0-feet.X, 0, feet.X-(x0+b*w))
	dz := max(z0-feet.Z, 0, feet.Z-(z0+b*d))
	return math.Hypot(dx, dz)
}

// cellOf is the cell a position stands in, as navigation counts it.
func (o *homeOpening) cellOf(p c.Vec3) c.BlockPos {
	b := o.spec.BlockMeters
	return c.BlockPos{
		X: int64(math.Floor((p.X - o.spec.Origin.X) / b)),
		Y: int64(math.Round((p.Y - o.spec.Origin.Y) / b)),
		Z: int64(math.Floor((p.Z - o.spec.Origin.Z) / b)),
	}
}
