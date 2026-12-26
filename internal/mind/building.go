package mind

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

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
	// Hidden are the blocks that it could not lay from where it is up on its pile,
	// and Misses how often it failed with each block, from wherever it was.
	Hidden []int       `json:"hidden,omitzero"`
	Misses map[int]int `json:"misses,omitzero"`
	// Down says that it is done up there, and comes all the way down.
	Down bool `json:"down,omitzero"`
	// Again says that it is going round once more for what it had given up.
	Again bool `json:"again,omitzero"`
}

// The largest drawing: eight metres across and six high.
const (
	mostAcross = 16
	mostLayers = 12
	empty      = "."
)

// block is one block of a drawing, or a thing that stands in it, such as a door.
type block struct {
	at   contracts.BlockPos // from the site; of a thing, its northwest corner
	item string
	size [3]int64               // of a thing: how many blocks it covers, across, deep and high
	turn contracts.QuarterTurns // of a thing: how it stands
}

func (b block) thing() bool { return b.size[0] > 0 }

// covers says whether a thing takes up a cell of the drawing.
func (b block) covers(at contracts.BlockPos) bool {
	x, y, z := at.X-b.at.X, at.Y-b.at.Y, at.Z-b.at.Z
	return b.thing() && x >= 0 && y >= 0 && z >= 0 && x < b.size[0] && z < b.size[1] && y < b.size[2]
}

func (b *Building) mark(x, y, z int) string {
	if y < 0 || y >= len(b.Layers) || z < 0 || z >= len(b.Layers[y]) || x < 0 || x >= len(b.Layers[y][z]) {
		return ""
	}
	return b.Blocks[b.Layers[y][z][x:x+1]]
}

// drawn lists the blocks of a drawing, the lowest layer first, and after them
// the things that stand in it.
func (b *Building) drawn() []block {
	var out, things []block
	for y, layer := range b.Layers {
		for z, row := range layer {
			for x := range row {
				item, at := b.mark(x, y, z), contracts.BlockPos{X: int64(x), Y: int64(y), Z: int64(z)}
				if strings.HasPrefix(item, "block.") {
					out = append(out, block{at: at, item: item})
				} else if item != "" && !slices.ContainsFunc(things, func(t block) bool { return t.item == item && t.covers(at) }) {
					things = append(things, b.thingAt(item, at))
				}
			}
		}
	}
	return append(out, things...)
}

// thingAt is a thing with its corner here. It stands along the marks: a door
// drawn from north to south is turned.
func (b *Building) thingAt(item string, at contracts.BlockPos) block {
	size, ok := sizes[item]
	if !ok {
		size = [3]int64{1, 1, 2}
	}
	t := block{at: at, item: item, size: size}
	if x, y, z := int(at.X), int(at.Y), int(at.Z); size[0] != size[1] && b.mark(x+1, y, z) != item && b.mark(x, y, z+1) == item {
		t.size[0], t.size[1], t.turn = size[1], size[0], 1
	}
	return t
}

// misdrawn says what is wrong with the things in a drawing.
func (b *Building) misdrawn() string {
	for _, t := range b.drawn() {
		if !t.thing() {
			continue
		}
		size := fmt.Sprintf("a %s is %d by %d blocks and %d high", plain(t.item), t.size[0], t.size[1], t.size[2])
		for x := range t.size[0] {
			for z := range t.size[1] {
				for y := range t.size[2] {
					switch is := b.mark(int(t.at.X+x), int(t.at.Y+y), int(t.at.Z+z)); {
					case y == 0 && is != t.item:
						return size + ", so draw it that large"
					case is != "" && is != t.item:
						return size + ", and something else is drawn in its place"
					}
				}
			}
		}
	}
	return ""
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

// Done says how many blocks are laid, of how many.
func (b *Building) Done() (laid, all int) {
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
	if p != nil && p.Building == nil && m.mayDraw(s) {
		return m.act(s, Idea{Verb: Think, Why: "It thinks about what it wants to build."}, contracts.ActionParams{WaitParams: &contracts.WaitParams{DurationMillis: 3000}}, o), ""
	}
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
	if last == Build && came != Good && came != Result(contracts.ActionReasonCodeCellNotEmpty) && b.At < len(all) && b.Laid[b.At] == '.' && s.Spot == cellName(plus(*b.Site, all[b.At].at)) && lived(Build, came) {
		if b.Misses == nil {
			b.Misses = map[int]int{}
		}
		// What nothing holds it need not try from every side.
		if b.Misses[b.At]++; b.Misses[b.At] >= mostMisses || came == Result(contracts.ActionReasonCodeNoSupport) {
			b.Laid[b.At], b.Fails = '-', 0
		}
	}
	switch full := last == Build && came == Result(contracts.ActionReasonCodeCellNotEmpty); {
	case (last == Build || last == SetDown) && (came == Good || full):
		// What it laid below the drawing, to fill a dip, is no part of it.
		if b.At < len(all) && s.Spot == cellName(plus(*b.Site, all[b.At].at)) {
			b.Laid[b.At] = 'x'
			if came == Good {
				s.Got++
			}
		}
		b.Fails, s.Tries = 0, 0
	case last == Rise && came == Good || last == Sink && came == Good:
		s.Tries, b.Hidden = 0, nil
	case last == Build && len(m.Known.Scaffold) > 0:
		s.Tries, b.Hidden = 0, append(b.Hidden, b.At)
	case last == Rise && len(m.Known.Scaffold) > 0:
		s.Tries = 0 // there is a ceiling
	case (last == Build || last == SetDown || last == GoTo || last == Rise) && came != Good:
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
	if came == Result(contracts.ActionReasonCodeInventoryFull) && len(m.Known.Scaffold) == 0 && m.unload(o, s, func(item string) bool {
		ground, isBlock := strings.CutPrefix(item, "block.")
		return isBlock && !natural[ground] || slices.ContainsFunc(all, func(b block) bool { return b.item == item })
	}) {
		return acting, ""
	}
	if b.Down = b.Down && len(m.Known.Scaffold) > 0; b.Down {
		return m.sink(o, s), ""
	}
	from := o.Self.Transform.Position
	solid := map[contracts.BlockPos]string{}
	for _, n := range o.Blocks.Nearby {
		solid[n.B] = string(n.Material)
	}
	want := map[contracts.BlockPos]bool{}
	for _, d := range all {
		if !d.thing() {
			want[plus(*b.Site, d.at)] = true
		}
	}
	for _, at := range m.Known.Scaffold {
		want[at] = true // it stands on that, and takes it away itself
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
		case t.scenery.Stage == nil || t.offersGather() || len(t.products()) > 0 || m.Known.Places[t.id].preserve():
			continue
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
	here := o.Blocks.Cell
	next := -1
	far := func(i int) int { return distance(from, middle(o, plus(*b.Site, all[i].at))) }
	if len(m.Known.Scaffold) > 0 {
		// While it is up there it lays all it can reach of the lowest layer. What
		// it laid above that would hide the gaps.
		low := int64(mostLayers)
		for i, d := range all {
			if b.Laid[i] == '.' && !d.thing() {
				low = min(low, d.at.Y)
			}
		}
		next = b.next(all, func(i int) int {
			if all[i].at.Y > low || !m.reaches(o, *b.Site, all[i]) || held(o, all[i].item) == 0 || slices.Contains(b.Hidden, i) {
				return -1
			}
			return far(i)
		})
	} else if b.At < len(all) && b.Fails > 0 && b.Laid[b.At] == '.' {
		next = b.At // it does not give up on one block for the sake of a nearer one
	}
	if next < 0 {
		next = b.next(all, far)
		if len(m.Known.Scaffold) > 0 && slices.Contains(b.Hidden, next) {
			// Something hides it from here. From higher up it may see over the edge,
			// and else it tries another side.
			if at := plus(*b.Site, all[next].at); here.Y <= at.Y && level2(here, at) <= wide && (last != Rise || came == Good) {
				if held(o, all[next].item) > 1 {
					b.At = next
					return m.rise(o, seen, s, all[next].item, 1)
				}
			}
			if b.At, b.Fails = next, b.Fails+1; b.Fails > sides {
				b.Laid[next], b.Fails = '-', 0
			}
			return m.sink(o, s), ""
		}
	}
	if next < 0 && !b.Again && slices.Contains(b.Laid, '-') {
		// What it could not lay it tries once more, now that the rest stands.
		b.Again, b.Misses = true, nil
		for i := range b.Laid {
			if b.Laid[i] == '-' {
				b.Laid[i] = '.'
			}
		}
		return m.build(o, seen, s, "", "")
	}
	if next < 0 && len(m.Known.Scaffold) > 0 {
		return m.sink(o, s), ""
	}
	if next < 0 {
		laid, _ := b.Done()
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
	if all[next].thing() {
		return m.furnish(o, seen, s, all[next], next, last, came)
	}
	if g := solid[at]; g != "" && natural[g] && item != "block."+g && m.Known.Avoid[cellName(at)] <= m.Tick {
		if distance(from, middle(o, at)) > digReach || at.X == o.Blocks.Cell.X && at.Z == o.Blocks.Cell.Z {
			return m.beside(o, s, b, at), ""
		}
		return m.act(s, Idea{Verb: Dig, Thing: cellName(at), Kind: groundGroup + g, Why: "It makes room for its building."}, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: at}}, o), ""
	} else if g != "" {
		b.Laid[next] = 'x' // ground that stays, or laid before
		return m.build(o, seen, s, "", "")
	}
	if held(o, item) == 0 && len(m.Known.Scaffold) > 0 {
		return m.sink(o, s), ""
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
	if !m.reaches(o, *b.Site, all[next]) {
		// From the ground right by it, or from a pile of blocks under its feet.
		if up := at.Y - here.Y - above(here, at); up > 0 && level2(here, at) <= wide && (last == GoTo || last == Rise || last == "") && came == Good {
			return m.rise(o, seen, s, item, up)
		} else if len(m.Known.Scaffold) > 0 {
			if last == Rise && came != Good {
				b.At, b.Fails = next, b.Fails+1
			}
			return m.sink(o, s), ""
		}
	} else if b.Fails >= 2 && at.Y > b.Site.Y && len(m.Known.Scaffold) == 0 && last == GoTo && came == Good && level2(here, at) <= wide {
		return m.rise(o, seen, s, item, 1) // it cannot see it from down here
	}
	inside := here.X == at.X && here.Z == at.Z && at.Y >= here.Y-1 && at.Y < here.Y+4
	if away := distance(from, middle(o, at)) > digReach || inside; away || b.Fails > 0 && last != GoTo && len(m.Known.Scaffold) == 0 {
		if len(m.Known.Scaffold) > 0 {
			return m.sink(o, s), ""
		}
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

// otherSite gives a site up and goes to look for another one.
func (m *Mind) otherSite(o contracts.Observation, s *Step, b *Building) outcome {
	m.Known.Avoid[cellName(*b.Site)] = m.Tick + m.ticks(dayMillis)
	b.Site, s.Tries = nil, 0
	if b.Sites++; b.Sites >= mostSites {
		b.Sites = 0
		return stuck
	}
	how, _ := m.aside(o, s, 5+float64(b.Sites))
	return how
}

// Landmarks and known sources of supplies are worth choosing a different
// site for. Taking them down should be a choice of its own.
func (p *Place) preserve() bool {
	return p != nil && (p.Is == "thing" || p.Is == "part of the landscape" || p.Shows)
}

// occupied says that something stands where it wants to build.
func (m *Mind) occupied(o contracts.Observation, b *Building) bool {
	across, deep := b.size()
	lo, hi := middle(o, *b.Site), middle(o, contracts.BlockPos{X: b.Site.X + across - 1, Y: b.Site.Y, Z: b.Site.Z + deep - 1})
	for _, p := range m.Known.Places { // in any order: one is enough
		if p.preserve() && p.At.X > lo.X-0.6 && p.At.X < hi.X+0.6 && p.At.Z > lo.Z-0.6 && p.At.Z < hi.Z+0.6 && p.At.Y > lo.Y-1.5 && p.At.Y < lo.Y+3 {
			return true
		}
	}
	return false
}

// pace finds a site and walks round it before the first block is laid: from
// where it stands it cannot see whether the ground goes on level, and a house on
// a slope has a door that leads nowhere.
func (m *Mind) pace(o contracts.Observation, s *Step, b *Building, last Verb, came Result) outcome {
	level := o.Blocks.Cell.Y
	if b.Site != nil && last == GoTo {
		b.Low, b.High = min(b.Low, level), max(b.High, level)
		if b.Paced++; came != Good || b.High != b.Low || !b.level(o) {
			return m.otherSite(o, s, b)
		}
	}
	if b.Site == nil {
		b.Site, b.Paced, b.Low, b.High = m.site(o, b), 0, level, level
	}
	if m.occupied(o, b) {
		return m.otherSite(o, s, b)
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

// next is the nearest block still to lay in the lowest layer that has one, and
// after the last block the things. Where far is negative it does not look.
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
	// Of what stands on something, the innermost goes first: once the edge stands
	// it hides the middle.
	drawn := map[contracts.BlockPos]bool{}
	for _, d := range all {
		drawn[d.at] = !d.thing()
	}
	inner := func(i int) int {
		deep := 0
		for holds(i) == 0 && !all[i].thing() {
			for _, n := range []contracts.BlockPos{{X: 1}, {X: -1}, {Z: 1}, {Z: -1}} {
				if at := all[i].at; !drawn[contracts.BlockPos{X: at.X + n.X*int64(deep+1), Y: at.Y, Z: at.Z + n.Z*int64(deep+1)}] {
					return deep
				}
			}
			deep++
		}
		return deep
	}
	best := -1
	for i, d := range all {
		if b.Laid[i] != '.' || far(i) < 0 {
			continue
		}
		if best < 0 || cmp.Or(cmp.Compare(d.size[0], all[best].size[0]), cmp.Compare(d.at.Y, all[best].at.Y), cmp.Compare(holds(i), holds(best)), cmp.Compare(inner(best), inner(i)), cmp.Compare(far(i), far(best))) < 0 {
			best = i
		}
	}
	return best
}

// level2 is how many blocks lie between two cells, not counting the height.
func level2(a, b contracts.BlockPos) int64 {
	return max(a.X-b.X, b.X-a.X, a.Z-b.Z, b.Z-a.Z)
}

// wide is how many blocks away it can lay one at all, if it stands high enough.
const wide = 4

// above is how much higher than its feet it can lay a block that is so far away.
func above(here, at contracts.BlockPos) int64 {
	dx, dz := at.X-here.X, at.Z-here.Z
	return min(4, int64(math.Floor(math.Sqrt(float64(max(0, 25-dx*dx-dz*dz)))-0.5)))
}

// placeReach is how far it can set a thing down, in centimetres.
const placeReach = 195

// reaches says whether it could lay a block of the drawing, or set a thing
// down, from where it stands.
func (m *Mind) reaches(o contracts.Observation, site contracts.BlockPos, d block) bool {
	from, here, at := o.Self.Transform.Position, o.Blocks.Cell, plus(site, d.at)
	if !d.thing() {
		own := here.X == at.X && here.Z == at.Z && at.Y >= here.Y-1 && at.Y < here.Y+4
		return !own && at.Y-here.Y <= 4 && distance(from, middle(o, at)) <= digReach
	}
	for x := range d.size[0] {
		for y := range d.size[2] {
			for z := range d.size[1] {
				c := plus(at, contracts.BlockPos{X: x, Y: y, Z: z})
				if distance(from, middle(o, c)) > placeReach || c.X == here.X && c.Z == here.Z {
					return false
				}
			}
		}
	}
	return true
}

// rise puts a block under its feet, so that it reaches higher. It takes one that
// it carries, and gets it back on its way down.
func (m *Mind) rise(o contracts.Observation, seen []thing, s *Step, item string, up int64) (outcome, Result) {
	if held(o, item) <= up { // it wants some left to lay
		for _, i := range o.Self.Inventory.Items {
			if other := string(i.ItemType); strings.HasPrefix(other, "block.") && i.Quantity >= up && slices.Contains(o.Blocks.Placeable, i.ItemType) && held(o, item) <= up {
				item = other
			}
		}
	}
	if held(o, item) < up {
		if len(m.Known.Scaffold) > 0 {
			return m.sink(o, s), ""
		}
		if how, lack := m.obtain(o, seen, s, item, up+2, 1); how != done {
			return how, lack
		}
		return stuck, "nowhere_to_find"
	}
	cell := o.Blocks.Cell
	return m.act(s, Idea{Verb: Rise, Thing: cellName(cell), Kind: item, Why: "It piles up blocks under its feet to reach higher."},
		contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{ItemType: contracts.Slug(item), Cell: cell}}, o), ""
}

// under is the block that it stands on.
func under(o contracts.Observation) contracts.BlockPos {
	return plus(o.Blocks.Cell, contracts.BlockPos{Y: -1})
}

// sink takes away the block it stands on, and comes down with it.
func (m *Mind) sink(o contracts.Observation, s *Step) outcome {
	m.Inner.Project.Building.Down = true
	idea := Idea{Verb: Sink, Thing: cellName(under(o)), Kind: groundGroup + "blocks", Why: "It comes down again, and takes its blocks along."}
	return m.act(s, idea, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: under(o)}}, o)
}

// comesDown takes it off its pile of blocks, before it does anything else.
func (m *Mind) comesDown(o contracts.Observation) bool {
	pile := m.Known.Scaffold
	if len(pile) == 0 {
		return false
	}
	if pile[len(pile)-1] != under(o) {
		m.Known.Scaffold = nil // it is no longer up there
		return false
	}
	if in := &m.Inner; len(in.Steps) > 0 && in.Steps[0].Do == DoBuild && in.Project != nil && in.Project.Building != nil && !night(o) {
		return false
	}
	m.do(Idea{Verb: Sink, Thing: cellName(under(o)), Kind: groundGroup + "blocks", Why: "It comes down from its pile of blocks."}, contracts.ActionParams{DigParams: &contracts.DigParams{Cell: under(o)}}, o)
	return true
}

// furnish sets the next thing of a drawing in its place, once the walls stand.
func (m *Mind) furnish(o contracts.Observation, seen []thing, s *Step, d block, i int, last Verb, came Result) (outcome, Result) {
	b := m.Inner.Project.Building
	at := plus(*b.Site, d.at)
	leave := func() (outcome, Result) { // the rest can stand without it
		b.Laid[i], b.Fails = '-', 0
		return m.build(o, seen, s, "", "")
	}
	if held(o, d.item) == 0 {
		if len(m.Known.Scaffold) > 0 {
			return m.sink(o, s), ""
		}
		if how, _ := m.obtain(o, seen, s, d.item, 1, 1); how == acting {
			return how, ""
		} else if held(o, d.item) == 0 {
			return leave()
		}
	}
	if b.Fails > sides {
		return leave()
	}
	here := o.Blocks.Cell
	if m.reaches(o, *b.Site, d) && (b.Fails == 0 || last == GoTo || last == Rise) {
		return m.act(s, Idea{Verb: SetDown, Thing: cellName(at), Kind: d.item, Why: "It puts the " + plain(d.item) + " where it belongs."},
			contracts.ActionParams{PlaceParams: &contracts.PlaceParams{ItemType: contracts.Slug(d.item), Cell: at, Rotation: d.turn}}, o), ""
	}
	// Right in front of its middle, on one side after the other. A high thing
	// takes a pile of blocks to stand on.
	if up := at.Y + d.size[2] - 4 - here.Y; up > 0 && (last == GoTo && came == Good || last == Rise) && !d.covers(contracts.BlockPos{X: here.X - b.Site.X, Y: d.at.Y, Z: here.Z - b.Site.Z}) {
		return m.rise(o, seen, s, d.item, up)
	}
	if len(m.Known.Scaffold) > 0 {
		b.Fails++
		return m.sink(o, s), ""
	}
	if last == GoTo && came == Good {
		if b.Fails++; b.Fails > sides {
			return leave()
		}
	}
	mid := [2]int64{at.X + (d.size[0]-1)/2, at.Z + (d.size[1]-1)/2}
	stands, open := [][2]int64{{mid[0], at.Z - 1}, {mid[0], at.Z + d.size[1]}, {at.X - 1, mid[1]}, {at.X + d.size[0], mid[1]}}, b.free()
	if stands = slices.DeleteFunc(stands, func(c [2]int64) bool { return !open(c) }); len(stands) == 0 {
		return leave()
	}
	c := stands[b.Fails%len(stands)]
	spot, within := middle(o, contracts.BlockPos{X: c[0], Y: b.Site.Y, Z: c[1]}), 0.1
	spot.Y -= o.Blocks.BlockMeters / 2
	return m.act(s, Idea{Verb: GoTo, Thing: besideCell + cellName(at), Kind: d.item, Why: "It goes to where the " + plain(d.item) + " belongs."},
		contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &spot, ArriveWithinMeters: &within}}, o), ""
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

// unload makes room in a full pack: it sets down a thing that it does not need
// now, or else lays a block aside.
func (m *Mind) unload(o contracts.Observation, s *Step, needed func(string) bool) bool {
	// The bulk of what it is taking apart can block a place that looked
	// free. Leave rejected cells alone and try the side away from it.
	spaces := func(w, d int64) []contracts.BlockPos {
		spots := slices.DeleteFunc(m.spots(o, w, d), func(at contracts.BlockPos) bool {
			return m.Known.Avoid[cellName(at)] > m.Tick
		})
		if p := m.Known.Places[s.Thing]; s.Do == DoFell && p != nil {
			slices.SortStableFunc(spots, func(a, b contracts.BlockPos) int {
				return cmp.Compare(distance(p.At, middle(o, b)), distance(p.At, middle(o, a)))
			})
		}
		return spots
	}
	if o.Workshop != nil {
		for _, obj := range o.Workshop.Objects {
			item := string(obj)
			size, ok := sizes[item]
			if !ok {
				size = [3]int64{1, 1, 2}
			}
			if spots := spaces(size[0], size[1]); !needed(item) && len(spots) > 0 {
				m.act(s, Idea{Verb: SetDown, Thing: cellName(spots[0]), Kind: item, Why: "Its pack is full, so it leaves the " + plain(item) + " here."},
					contracts.ActionParams{PlaceParams: &contracts.PlaceParams{ItemType: obj, Cell: spots[0]}}, o)
				return true
			}
		}
	}
	for _, item := range o.Blocks.Placeable {
		if spots := spaces(1, 1); !needed(string(item)) && len(spots) > 0 {
			m.act(s, Idea{Verb: Build, Thing: cellName(spots[0]), Kind: string(item), Why: "Its pack is full, so it leaves some " + plain(string(item)) + " here."},
				contracts.ActionParams{BuildBlockParams: &contracts.BuildBlockParams{ItemType: item, Cell: spots[0]}}, o)
			return true
		}
	}
	return false
}

// sides is how many places it tries to lay one block from, and mostMisses how
// often in all, counting every height of its pile.
const (
	sides      = 10
	mostMisses = 12
)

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
	tries := []stand{{out, 2}, {other, 2}, {out, -1}, {other, -1}, {out, 1}, {out, -2}}
	if at.Y >= b.Site.Y+4 {
		tries = []stand{{out, 0}, {out, 2}, {other, 2}, {out, -2}, {other, -2}, {out, 1}}
	}
	// Where the drawing has a wall it does not stand, nor in a room that has no
	// way out when it is done.
	free := b.free()
	var stands [][2]int64
	for _, t := range tries {
		if c := [2]int64{at.X + t.way[0]*t.far, at.Z + t.way[1]*t.far}; free(c) {
			stands = append(stands, c)
		}
	}
	// Into the middle of something solid it reaches from right outside.
	x, z := at.X-b.Site.X, at.Z-b.Site.Z
	outside := []struct{ x, z, far int64 }{{-1, z, x + 1}, {across, z, across - x}, {x, -1, z + 1}, {x, deep, deep - z}}
	slices.SortStableFunc(outside, func(a, b struct{ x, z, far int64 }) int { return cmp.Compare(a.far, b.far) })
	for i, out := range outside {
		if c := [2]int64{b.Site.X + out.x, b.Site.Z + out.z}; (out.far <= wide || i == 0) && !slices.Contains(stands, c) {
			stands = append(stands, c)
		}
	}
	c := stands[b.Fails%len(stands)]
	to := contracts.BlockPos{X: c[0], Y: b.Site.Y, Z: c[1]}
	spot, within := middle(o, to), 0.1
	spot.Y -= o.Blocks.BlockMeters / 2
	return m.act(s, Idea{Verb: GoTo, Thing: besideCell + cellName(at), Why: "It goes to the other side of what it builds."}, contracts.ActionParams{MoveToParams: &contracts.MoveToParams{Position: &spot, ArriveWithinMeters: &within}}, o)
}

// free tells of a column of ground whether it can stand there, and walk away
// again once everything is laid as drawn. Through a doorway it can.
func (b *Building) free() func([2]int64) bool {
	across, deep := b.size()
	wall, open := map[[2]int64]bool{}, map[[2]int64]bool{}
	for _, d := range b.drawn() {
		if d.at.Y < 4 && !d.thing() {
			wall[[2]int64{d.at.X, d.at.Z}] = true
		}
	}
	todo := [][2]int64{{-1, -1}}
	for open[todo[0]] = true; len(todo) > 0; todo = todo[1:] {
		for _, n := range [][2]int64{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
			c := [2]int64{todo[0][0] + n[0], todo[0][1] + n[1]}
			if c[0] >= -1 && c[1] >= -1 && c[0] <= across && c[1] <= deep && !wall[c] && !open[c] {
				open[c], todo = true, append(todo, c)
			}
		}
	}
	return func(c [2]int64) bool {
		x, z := c[0]-b.Site.X, c[1]-b.Site.Z
		return x < 0 || z < 0 || x >= across || z >= deep || open[[2]int64{x, z}]
	}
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
