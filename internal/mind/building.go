package mind

import (
	"cmp"
	"fmt"
	"slices"

	"symbios/generated/go/contracts"
)

// Project is what the creature has set itself to do (D7). It begins and ends it
// itself. The hands only know its building.
type Project struct {
	Title   string         `json:"title"`
	Why     string         `json:"why"`
	Since   contracts.Tick `json:"since"`
	Touched contracts.Tick `json:"touched"` // when it last did something
	Steps   []Milestone    `json:"steps"`
	// Building is what it drew, if it builds something.
	Building *Building `json:"building,omitzero"`
}

// Milestone is a step of a project in its own words.
type Milestone struct {
	Text string `json:"text"`
	Done bool   `json:"done"`
}

// Past is a project that is over.
type Past struct {
	Title    string         `json:"title"`
	Tick     contracts.Tick `json:"tick"`
	Finished bool           `json:"finished"`
}

// Building is a drawing and how far it is laid. A layer is a list of rows, and
// a row one mark for each block. The first row is the northernmost, the first
// mark of a row the westernmost, and the first layer stands on the ground.
type Building struct {
	Blocks map[string]string `json:"blocks"` // a mark, and the item it stands for
	Layers [][]string        `json:"layers"`
	// Site is where the northwest corner of the first layer came to lie.
	Site *contracts.BlockPos `json:"site,omitzero"`
	// Laid holds a mark for each block of the drawing, in order: . still to do,
	// x laid, - given up.
	Laid []byte `json:"laid,omitzero"`
	// Paced is how many corners of the site it has walked to before it lays the
	// first block, and Low and High are the lowest and the highest of them.
	Paced int   `json:"paced,omitzero"`
	Low   int64 `json:"low,omitzero"`
	High  int64 `json:"high,omitzero"`
	Sites int   `json:"sites,omitzero"` // how many it has turned down
	// Fails counts what went wrong with the block it is at.
	At    int `json:"at"`
	Fails int `json:"fails"`
	// Again says that it is going round once more for what it had given up.
	Again bool `json:"again,omitzero"`
}

// The largest drawing. Higher than five layers it cannot reach from the ground.
const (
	mostAcross = 11
	mostLayers = 5
	empty      = "."
)

// block is one block of a drawing.
type block struct {
	at   contracts.BlockPos // from the site
	item string
}

// drawn lists the blocks of a drawing, the lowest layer first.
func (b *Building) drawn() []block {
	var out []block
	for y, layer := range b.Layers {
		for z, row := range layer {
			for x, mark := range row {
				if item := b.Blocks[string(mark)]; item != "" {
					out = append(out, block{contracts.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}, item})
				}
			}
		}
	}
	return out
}

func (b *Building) size() (across, deep int64) {
	for _, layer := range b.Layers {
		deep = max(deep, int64(len(layer)))
		for _, row := range layer {
			across = max(across, int64(len(row)))
		}
	}
	return across, deep
}

// placed says how many blocks are laid, of how many.
func (b *Building) placed() (laid, all int) {
	for _, state := range b.Laid {
		if state == 'x' {
			laid++
		}
	}
	return laid, len(b.drawn())
}

func plus(a, b contracts.BlockPos) contracts.BlockPos {
	return contracts.BlockPos{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z}
}

// covers says whether a column of ground belongs to its building.
func (p *Project) covers(c [2]int64) bool {
	if p == nil || p.Building == nil || p.Building.Site == nil {
		return false
	}
	across, deep := p.Building.size()
	x, z := c[0]-p.Building.Site.X, c[1]-p.Building.Site.Z
	return x >= 0 && z >= 0 && x < across && z < deep
}

// holds says whether its building stands on or in a cell: it does not dig there.
func (p *Project) holds(at contracts.BlockPos) bool {
	return p.covers([2]int64{at.X, at.Z}) && at.Y >= p.Building.Site.Y-3
}

// build lays the next block of its building.
func (m *Mind) build(o contracts.Observation, seen []thing, s *Step, last Verb, came Result) (outcome, Result) {
	p := m.Inner.Project
	if p == nil || p.Building == nil {
		return stuck, "nothing_drawn"
	}
	b := p.Building
	all := b.drawn()
	if b.Laid == nil {
		if how := m.pace(o, s, b, last, came); how != done {
			return how, "no_level_ground"
		}
		b.Laid = slices.Repeat([]byte{'.'}, len(all))
	}
	switch full := came == Result(contracts.ActionReasonCodeCellNotEmpty); {
	case last == Build && (came == Good || full):
		// What it laid below the drawing, to fill a dip, is no part of it.
		if b.At < len(all) && s.Spot == cellName(plus(*b.Site, all[b.At].at)) {
			b.Laid[b.At] = 'x'
		}
		b.Fails, s.Tries = 0, 0
		if came == Good {
			s.Got++
		}
	case (last == Build || last == GoTo) && came != Good:
		// The world may refuse one block for many reasons. After a few tries from
		// other sides it lets this one be.
		if b.Fails++; b.Fails > sides {
			b.Laid[b.At], b.Fails = '-', 0
		}
		s.Tries = 0
	}
	if s.Count > 1 && s.Got >= s.Count {
		return done, ""
	}
	from := o.Self.Transform.Position
	solid := map[contracts.BlockPos]string{}
	for _, n := range o.Blocks.Nearby {
		solid[n.B] = string(n.Material)
	}
	want := map[contracts.BlockPos]bool{}
	for _, d := range all {
		want[plus(*b.Site, d.at)] = true
	}
	// What grows there is in its way, and ground where the drawing has a room.
	across, deep := b.size()
	size := o.Blocks.BlockMeters
	low := middle(o, *b.Site)
	for i := range seen {
		t := &seen[i]
		if x, z := (t.at.X-low.X)/size, (t.at.Z-low.Z)/size; t.scenery == nil || x < -1.5 || z < -1.5 || x > float64(across)+0.5 || z > float64(deep)+0.5 || distance(low, t.at) > 800 || m.Known.Avoid[t.id] > m.Tick {
			continue
		}
		idea := Idea{Verb: GoTo, Thing: t.id, Kind: t.kind, Why: "The " + plain(t.kind) + " stands where it wants to build."}
		switch {
		case t.scenery.Clearable:
			idea.Verb = Fell
			return m.act(s, idea, t.felling(o), o), ""
		case t.cm > near && t.id != m.Known.Beside:
			return m.act(s, idea, t.approach(1.2), o), ""
		}
		m.Known.Avoid[t.id] = m.Tick + m.ticks(dayMillis) // that one it has to leave
	}
	for _, n := range o.Blocks.Nearby {
		if x, y, z := n.B.X-b.Site.X, n.B.Y-b.Site.Y, n.B.Z-b.Site.Z; x >= 0 && z >= 0 && y >= 0 && x < across && z < deep && y < int64(len(b.Layers)) && !want[n.B] &&
			(natural[string(n.Material)] || m.Known.Built[cellName(n.B)]) && distance(from, middle(o, n.B)) <= digReach && m.Known.Avoid[cellName(n.B)] <= m.Tick && (n.B.X != o.Blocks.Cell.X || n.B.Z != o.Blocks.Cell.Z) {
			return m.act(s, Idea{Verb: Dig, Thing: cellName(n.B), Kind: groundGroup + string(n.Material), Why: "It makes room for its building."}, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: n.B}}, o), ""
		}
	}
	next := -1
	if b.At < len(all) && b.Fails > 0 && b.Laid[b.At] == '.' {
		next = b.At // it does not give up on one block for the sake of a nearer one
	} else {
		next = b.next(all, func(i int) int { return distance(from, middle(o, plus(*b.Site, all[i].at))) })
	}
	if next < 0 && !b.Again && slices.Contains(b.Laid, '-') {
		// What it could not lay it tries once more, now that the rest stands.
		b.Again = true
		for i := range b.Laid {
			if b.Laid[i] == '-' {
				b.Laid[i] = '.'
			}
		}
		return m.build(o, seen, s, "", "")
	}
	if next < 0 {
		laid, _ := b.placed()
		if laid > 0 {
			m.built(o)
		}
		if n := len(all) - laid; n > 0 {
			return stuck, Result(fmt.Sprintf("missing:%d", n))
		}
		return done, "it_stands"
	}
	if next != b.At {
		b.At, b.Fails = next, 0
	}
	item, at := all[next].item, plus(*b.Site, all[next].at)
	if g := solid[at]; g != "" && natural[g] && item != "block."+g && m.Known.Avoid[cellName(at)] <= m.Tick {
		if distance(from, middle(o, at)) > digReach || at.X == o.Blocks.Cell.X && at.Z == o.Blocks.Cell.Z {
			return m.beside(o, s, b, at), ""
		}
		return m.act(s, Idea{Verb: Dig, Thing: cellName(at), Kind: groundGroup + g, Why: "It makes room for its building."}, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: at}}, o), ""
	} else if g != "" {
		b.Laid[next] = 'x' // ground that stays, or laid before
		return m.build(o, seen, s, "", "")
	}
	if held(o, item) == 0 {
		// Enough for a while, so that it does not run for each one.
		need := int64(0)
		for i, d := range all {
			if d.item == item && b.Laid[i] == '.' {
				need++
			}
		}
		how, lack := m.obtain(o, seen, s, item, min(need, 12), 1)
		if how == acting {
			return how, ""
		}
		if held(o, item) == 0 {
			return stuck, lack
		}
	}
	here := o.Blocks.Cell
	inside := here.X == at.X && here.Z == at.Z && at.Y >= here.Y-1 && at.Y < here.Y+4
	if away := distance(from, middle(o, at)) > digReach || inside; away || b.Fails > 0 && last != GoTo {
		if away && last == GoTo && came == Good {
			if b.Fails++; b.Fails > sides { // from there it does not reach it either
				b.Laid[next], b.Fails = '-', 0
				return m.build(o, seen, s, "", "")
			}
		}
		return m.beside(o, s, b, at), ""
	}
	if all[next].at.Y == 0 {
		// Where the ground dips it fills up first, so that the wall stands on it.
		for low := int64(2); low > 0; low-- {
			under := contracts.BlockPos{X: at.X, Y: at.Y - low, Z: at.Z}
			if solid[under] == "" && (low == 1 || solid[contracts.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z}] == "") && m.Known.Avoid[cellName(under)] <= m.Tick && distance(from, middle(o, under)) <= digReach {
				at = under
				break
			}
		}
	}
	return m.act(s, Idea{Verb: Build, Thing: cellName(at), Kind: item, Why: "It builds: " + p.Title + "."}, contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{ItemType: contracts.Slug(item), Cell: at}}, o), ""
}

// mostSites is how many sites it looks at before it says that the ground here is
// nowhere level. On a slope a door leads against a bank, or into the air.
const mostSites = 16

// pace finds a site and walks round it before the first block is laid: from
// where it stands it cannot see whether the ground goes on level, and a house on
// a slope has a door that leads nowhere.
func (m *Mind) pace(o contracts.Observation, s *Step, b *Building, last Verb, came Result) outcome {
	level := o.Blocks.Cell.Y
	if b.Site != nil && last == GoTo {
		b.Low, b.High = min(b.Low, level), max(b.High, level)
		if b.Paced++; came != Good || b.High != b.Low || !b.level(o) {
			m.Known.Avoid[cellName(*b.Site)] = m.Tick + m.ticks(dayMillis)
			b.Site, s.Tries = nil, 0
			if b.Sites++; b.Sites >= mostSites {
				b.Sites = 0
				return stuck
			}
			how, _ := m.aside(o, s)
			return how
		}
	}
	if b.Site == nil {
		b.Site, b.Paced, b.Low, b.High = m.site(o, b), 0, level, level
	}
	across, deep := b.size()
	// Two blocks off, where it will stand to lay the highest ones.
	// The middle comes first, so that it does not end up inside.
	corners := [][2]int64{{across / 2, deep / 2}, {-2, -2}, {across + 1, -2}, {across + 1, deep + 1}, {-2, deep + 1}}
	if b.Paced == len(corners) {
		b.Site.Y = b.Low
		return done
	}
	c := corners[b.Paced]
	to := middle(o, contracts.BlockPos{X: b.Site.X + c[0], Y: level, Z: b.Site.Z + c[1]})
	to.Y -= o.Blocks.BlockMeters / 2
	within := 0.4
	return m.act(s, Idea{Verb: GoTo, Thing: "corner " + cellName(contracts.BlockPos{X: b.Site.X + c[0], Z: b.Site.Z + c[1]}), Why: "It paces out the ground for its building."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &to, ArriveWithinMeters: &within}}, o)
}

// level says whether all the ground it can see inside its outline is as high as
// where it stands. A path sunk into the grass is easily stepped over.
func (b *Building) level(o contracts.Observation) bool {
	across, deep := b.size()
	top := map[[2]int64]int64{}
	for _, n := range o.Blocks.Nearby {
		if x, z := n.B.X-b.Site.X, n.B.Z-b.Site.Z; x >= -1 && z >= -1 && x <= across && z <= deep {
			c := [2]int64{x, z}
			if y, ok := top[c]; !ok || n.B.Y > y {
				top[c] = n.B.Y
			}
		}
	}
	for _, y := range top { // in any order: one is enough
		if y != o.Blocks.Cell.Y-1 {
			return false
		}
	}
	return true
}

// next is the nearest block still to lay in the lowest layer that has one.
func (b *Building) next(all []block, far func(int) int) int {
	laid := map[contracts.BlockPos]bool{}
	for i, d := range all {
		laid[d.at] = b.Laid[i] == 'x'
	}
	// What stands on something goes first, then what touches something. So a roof
	// begins over the walls, where its middle would hide what is still to do.
	holds := func(i int) int {
		p := all[i].at
		if p.Y == 0 || laid[plus(p, contracts.BlockPos{Y: -1})] {
			return 0
		}
		for _, n := range []contracts.BlockPos{{X: 1}, {X: -1}, {Z: 1}, {Z: -1}} {
			if laid[plus(p, n)] {
				return 1
			}
		}
		return 2
	}
	best := -1
	for i, d := range all {
		if b.Laid[i] == '.' && (best < 0 || cmp.Or(cmp.Compare(d.at.Y, all[best].at.Y), cmp.Compare(holds(i), holds(best)), cmp.Compare(far(i), far(best))) < 0) {
			best = i
		}
	}
	return best
}

// besideCell begins the name of a place that it lays a block from.
const besideCell = "beside "

// lost notes that a block of its drawing is gone, as when it had to break out.
func (p *Project) lost(cell string) {
	if p == nil || p.Building == nil || p.Building.Site == nil {
		return
	}
	for i, b := range p.Building.drawn() {
		if i < len(p.Building.Laid) && cellName(plus(*p.Building.Site, b.at)) == cell {
			p.Building.Laid[i] = '-'
		}
	}
}

// sides is how many places it tries to lay one block from.
const sides = 6

// beside goes to where it can lay a block from: another place each time. A
// block of the roof it lays from right below, or, where that is a wall, from two
// blocks off, since closer by the wall hides it.
func (m *Mind) beside(o contracts.Observation, s *Step, b *Building, at contracts.BlockPos) outcome {
	across, deep := b.size()
	// Which way is out of the building, along its nearer side and the other one.
	dx, dz := 2*(at.X-b.Site.X)-across+1, 2*(at.Z-b.Site.Z)-deep+1
	sign := func(n int64) int64 {
		if n < 0 {
			return -1
		}
		return 1
	}
	out, other := [2]int64{sign(dx), 0}, [2]int64{0, sign(dz)}
	if dx*dx < dz*dz {
		out, other = other, out
	}
	type stand struct {
		way [2]int64
		far int64
	}
	tries := [sides]stand{{out, 2}, {other, 2}, {out, -1}, {other, -1}, {out, 1}, {out, -2}}
	if at.Y >= b.Site.Y+4 {
		tries = [sides]stand{{out, 0}, {out, 2}, {other, 2}, {out, -2}, {other, -2}, {out, 1}}
	}
	// Where the drawing has a wall it does not stand: it would climb it as it
	// grows, and not come down again.
	wall := map[[2]int64]bool{}
	for _, d := range b.drawn() {
		if d.at.Y < 4 {
			wall[[2]int64{b.Site.X + d.at.X, b.Site.Z + d.at.Z}] = true
		}
	}
	to := contracts.BlockPos{X: at.X, Y: b.Site.Y, Z: at.Z}
	for i := range sides {
		t := tries[(b.Fails+i)%sides]
		x, z := at.X+t.way[0]*t.far, at.Z+t.way[1]*t.far
		if to.X, to.Z = x, z; !wall[[2]int64{x, z}] {
			break
		}
	}
	spot, within := middle(o, to), 0.1
	spot.Y -= o.Blocks.BlockMeters / 2
	return m.act(s, Idea{Verb: GoTo, Thing: besideCell + cellName(at), Why: "It goes to the other side of what it builds."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &spot, ArriveWithinMeters: &within}}, o)
}

// site finds where a building goes: beside where it stands, on the side where
// the least is in the way.
func (m *Mind) site(o contracts.Observation, b *Building) *contracts.BlockPos {
	here := o.Blocks.Cell
	across, deep := b.size()
	type spot struct {
		at  contracts.BlockPos
		bad int
	}
	var all []spot
	for _, d := range [][2]int64{{2, -deep / 2}, {-1 - across, -deep / 2}, {-across / 2, 2}, {-across / 2, -1 - deep}, {2, 2}, {-1 - across, 2}, {2, -1 - deep}, {-1 - across, -1 - deep}} {
		c := spot{at: contracts.BlockPos{X: here.X + d[0], Y: here.Y, Z: here.Z + d[1]}}
		if m.Known.Avoid[cellName(c.at)] > m.Tick {
			c.bad += 50
		}
		lo, hi := middle(o, c.at), middle(o, contracts.BlockPos{X: c.at.X + across, Y: c.at.Y, Z: c.at.Z + deep})
		inside := func(p contracts.Vec3, margin float64) bool {
			return p.X > lo.X-margin && p.X < hi.X+margin && p.Z > lo.Z-margin && p.Z < hi.Z+margin && p.Y > lo.Y-3 && p.Y < lo.Y+4
		}
		for _, t := range things(o) {
			if inside(t.at, 1) && !t.alive() {
				c.bad += 10
			}
		}
		for _, p := range m.Known.Places { // in any order: it only counts
			if inside(p.At, 1) && !p.Moves {
				c.bad += 5
			}
		}
		for _, n := range o.Blocks.Nearby {
			x, z := n.B.X-c.at.X, n.B.Z-c.at.Z
			if x < 0 || z < 0 || x >= across || z >= deep {
				continue
			}
			if n.B.Y >= here.Y {
				c.bad += 2 // it would have to dig first
			}
			if !natural[string(n.Material)] {
				c.bad += 20 // somebody built here
			}
		}
		// The ground should go on level: a drop shows as no ground in reach.
		edge := contracts.BlockPos{X: min(max(here.X, c.at.X), c.at.X+across-1), Y: here.Y - 1, Z: min(max(here.Z, c.at.Z), c.at.Z+deep-1)}
		if !slices.ContainsFunc(o.Blocks.Nearby, func(n contracts.ObservedBlock) bool { return n.B == edge }) {
			c.bad += 8
		}
		all = append(all, c)
	}
	best := slices.MinFunc(all, func(a, b spot) int { return cmp.Compare(a.bad, b.bad) })
	return &best.at
}

// built remembers a finished building as a place of its own.
func (m *Mind) built(o contracts.Observation) {
	p := m.Inner.Project
	across, deep := p.Building.size()
	at := middle(o, contracts.BlockPos{X: p.Building.Site.X + across/2, Y: p.Building.Site.Y, Z: p.Building.Site.Z + deep/2})
	at.Y -= o.Blocks.BlockMeters / 2
	m.Known.Places[cellName(*p.Building.Site)] = &Place{Kind: p.Title, At: at, Seen: m.Tick, Went: m.Tick, Is: "building", Own: true}
}
