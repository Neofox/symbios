package world

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	c "symbios/generated/go/contracts"
)

func putIn(id c.EntityID, item c.Slug, n int64) c.ActionParams {
	return c.ActionParams{PutInParams: &c.PutInParams{TargetEntityID: id, ItemType: item, Quantity: n}}
}

func takeOut(id c.EntityID, item c.Slug, n int64) c.ActionParams {
	return c.ActionParams{TakeOutParams: &c.TakeOutParams{TargetEntityID: id, ItemType: item, Quantity: n}}
}

func seen(t *testing.T, s *State, id c.EntityID) c.ObservedEntity {
	t.Helper()
	o := mustObserve(t, s, pickUpActor)
	i := slices.IndexFunc(o.VisibleEntities, func(e c.ObservedEntity) bool { return e.EntityID == id })
	if i < 0 {
		t.Fatalf("it does not see %s", id)
	}
	return o.VisibleEntities[i]
}

// put places a carried object beside the creature and returns its ID.
func put(t *testing.T, s *State, item c.Slug) c.EntityID {
	t.Helper()
	giveItem(t, s, pickUpActor, item, 1)
	e := s.Entity(pickUpActor)
	feet, _ := s.feetOf(e)
	for r := 2; r <= 4; r++ {
		for _, d := range [][2]int{{r, 0}, {-r, 0}, {0, r}, {0, -r}, {r, 1}, {-r, 1}, {1, r}, {1, -r}, {-r, -1}, {r, -1}, {-1, r}, {-1, -r}, {r, r}, {-r, -r}} {
			p := c.PlaceParams{ItemType: item, Cell: c.BlockPos{X: int64(feet.X + d[0]), Y: int64(feet.Y), Z: int64(feet.Z + d[1])}}
			if _, why := s.planPlacement(e, p); why == "" {
				before := slices.Clone(s.order)
				if o, _ := act(t, s, fmt.Sprintf("cmd_put%06d", len(s.order)), c.ActionParams{PlaceParams: &p}); o.Status != c.ActionStatusCompleted {
					t.Fatalf("placing %s: %+v", item, o)
				}
				for _, id := range s.order {
					if !slices.Contains(before, id) {
						return id
					}
				}
			}
		}
	}
	t.Fatalf("no place for %s", item)
	return ""
}

// A chest takes what one puts in and gives it back, shows what is in it from
// close by, is not carried off while it holds something, and survives a restart.
func TestAChestHoldsThings(t *testing.T) {
	s := islandState(t)
	chest := put(t, s, "furniture.chest")
	stool := put(t, s, "furniture.stool")
	giveItem(t, s, pickUpActor, "block.stone", 5)
	if e := seen(t, s, chest); e.Holds == nil || len(e.Holds) != 0 || e.FreeSlots == nil || *e.FreeSlots != 24 {
		t.Fatalf("an empty chest shows %+v", e)
	}
	if e := seen(t, s, stool); e.Holds != nil || e.FreeSlots != nil {
		t.Errorf("a stool shows contents: %+v", e)
	}
	refused(t, s, "cmd_stool0001", putIn(stool, "block.stone", 1), c.ActionReasonCodeNotAContainer)
	refused(t, s, "cmd_toomuch01", putIn(chest, "block.stone", 6), c.ActionReasonCodeInsufficientResources)
	refused(t, s, "cmd_nothing01", takeOut(chest, "block.stone", 1), c.ActionReasonCodeInsufficientResources)
	refused(t, s, "cmd_nowhere01", putIn("ent_999999", "block.stone", 1), c.ActionReasonCodeUnknownTarget)
	o, events := act(t, s, "cmd_store0001", putIn(chest, "block.stone", 3))
	if o.Status != c.ActionStatusCompleted || itemCount(s.Entity(pickUpActor).Inventory, "block.stone") != 2 || itemCount(s.Entity(chest).Inventory, "block.stone") != 3 {
		t.Fatalf("putting stones in: %+v, the pack %v, the chest %v", o, items(s, pickUpActor), items(s, chest))
	}
	moved := map[c.EntityID]int64{}
	for _, d := range events {
		if e := d.Payload.InventoryChangedEvent; e != nil {
			moved[e.EntityID] += e.Delta
		}
	}
	if moved[pickUpActor] != -3 || moved[chest] != 3 {
		t.Errorf("the events moved %v", moved)
	}
	if e := seen(t, s, chest); len(e.Holds) != 1 || e.Holds[0].Quantity != 3 || *e.FreeSlots != 23 {
		t.Errorf("the chest shows %+v", e)
	}
	refused(t, s, "cmd_carryit01", pickUpAction(chest), c.ActionReasonCodeNotEmpty)
	r := requireRestores(t, s, "a chest with stones")
	if itemCount(r.Entity(chest).Inventory, "block.stone") != 3 {
		t.Error("the restart emptied the chest")
	}
	if o, _ := act(t, s, "cmd_take00001", takeOut(chest, "block.stone", 3)); o.Status != c.ActionStatusCompleted || itemCount(s.Entity(pickUpActor).Inventory, "block.stone") != 5 {
		t.Errorf("taking them out: %+v, the pack %v", o, items(s, pickUpActor))
	}
	if o, _ := act(t, s, "cmd_carryit02", pickUpAction(chest)); o.Status != c.ActionStatusCompleted {
		t.Errorf("an empty chest: %+v", o)
	}
}

// It has twenty-four slots whatever is in it, takes no raw water, and leaves
// the rules of the pack alone.
func TestAChestIsFullAtSomePoint(t *testing.T) {
	s := islandState(t)
	chest := put(t, s, "furniture.chest")
	var kinds []c.Slug
	for _, r := range s.bundle.manifest.Workshop.Items {
		if r.ItemType != waterItem {
			kinds = append(kinds, r.ItemType)
		}
	}
	full := false
	for i, item := range kinds[:25] {
		giveItem(t, s, pickUpActor, item, 1)
		cmd := putIn(chest, item, 1)
		if i == 24 {
			refused(t, s, "cmd_full00001", cmd, c.ActionReasonCodeInventoryFull)
			full = true
			break
		}
		if o, _ := act(t, s, fmt.Sprintf("cmd_fill%05d", i), cmd); o.Status != c.ActionStatusCompleted {
			t.Fatalf("%s: %+v", item, o)
		}
	}
	if !full || len(s.Entity(chest).Inventory.Items) != 24 || s.Entity(chest).Inventory.Capacity != 24 {
		t.Errorf("the chest holds %d stacks", len(s.Entity(chest).Inventory.Items))
	}
	requireRestores(t, s, "a full chest")
}

// A book grows page by page, keeps its title until it gets another one, and is
// full after twelve.
func TestABookGrowsPageByPage(t *testing.T) {
	s := islandState(t)
	book := put(t, s, "furniture.book")
	write := func(i int, w c.Work) c.ActionParams {
		return c.ActionParams{InscribeParams: &c.InscribeParams{TargetEntityID: book, Work: w}}
	}
	refused(t, s, "cmd_words0001", write(0, c.Work{Words: new("No page")}), c.ActionReasonCodeNotASurface)
	for i := range 12 {
		w := c.Work{Pages: []string{fmt.Sprintf("Page %d.", i+1)}}
		if i == 0 {
			w.Title = new("The Curl of Smoke")
		}
		if o, _ := act(t, s, fmt.Sprintf("cmd_page%05d", i), write(i, w)); o.Status != c.ActionStatusCompleted {
			t.Fatalf("page %d: %+v", i+1, o)
		}
	}
	w := s.Entity(book).Work
	if len(w.Pages) != 12 || w.Pages[11] != "Page 12." || *w.Title != "The Curl of Smoke" {
		t.Errorf("the book: %q, %v", *w.Title, w.Pages)
	}
	if e := seen(t, s, book); e.WorkTitle == nil || *e.WorkTitle != "The Curl of Smoke" {
		t.Errorf("from afar it is %v", e.WorkTitle)
	}
	refused(t, s, "cmd_page00013", write(13, c.Work{Pages: []string{"One too many."}}), c.ActionReasonCodePreconditionFailed)
	refused(t, s, "cmd_empty0001", write(14, c.Work{Pages: []string{"  "}}), c.ActionReasonCodeInvalidParams)
	requireRestores(t, s, "a full book")
}

// Things turn up where nobody is, on the ground that belongs to them, no more
// than the rules say, and are gone after some days. Two islands find the same.
func TestThingsTurnUp(t *testing.T) {
	a, b := islandState(t), islandState(t)
	rules := a.bundle.manifest.Finds
	step := func(s *State) (made, gone []c.EntityID) {
		out := &StepOutput{}
		s.Tick += c.Tick(FindSystem{}.Cadence(s))
		(FindSystem{}).Step(s, out)
		for _, d := range out.Events {
			if e := d.Payload.EntityCreatedEvent; e != nil && e.Kind != c.EntityKindAnimal && e.AssetID != rules.Trade.AssetID { // dog and boat have separate tests
				made = append(made, e.EntityID)
			}
			if e := d.Payload.EntityRemovedEvent; e != nil && e.Reason != c.EntityRemovalReasonSailedAway {
				if e.Reason != c.EntityRemovalReasonWashedAway {
					t.Errorf("%s went because of %s", e.EntityID, e.Reason)
				}
				gone = append(gone, e.EntityID)
			}
		}
		return made, gone
	}
	kinds, words, all, lost := map[c.Slug]int{}, map[string]bool{}, 0, 0
	minutes := 6 * 720 // six island days
	for minute := range minutes {
		made, gone := step(a)
		if minute < 1500 {
			also, _ := step(b)
			if !slices.Equal(made, also) {
				t.Fatalf("minute %d: %v here and %v there", minute, made, also)
			}
		}
		lost += len(gone)
		if int64(len(a.finds.Lying)) > rules.Most {
			t.Fatalf("%d lie about", len(a.finds.Lying))
		}
		for _, id := range made {
			all++
			e := a.Entity(id)
			kinds[*e.PlacedItemType]++
			i := slices.IndexFunc(rules.Kinds, func(k c.FindKind) bool { return k.ItemType == *e.PlacedItemType })
			if i < 0 {
				if !slices.ContainsFunc(rules.Buried, func(b c.BuriedThing) bool { return b.ItemType == *e.PlacedItemType }) {
					t.Errorf("nobody expects a %s", *e.PlacedItemType)
				}
				continue // what a map leads to lies where the map says
			}
			ground := a.volume.Materials()[a.volume.At(int(e.Construction.Anchor.X), int(e.Construction.Anchor.Y)-1, int(e.Construction.Anchor.Z))]
			if !slices.Contains(rules.Kinds[i].Where, ground) {
				t.Errorf("a %s lies on %s", *e.PlacedItemType, ground)
			}
			if a.creatureWithin(e.Transform.Position, findsUnseen) {
				t.Errorf("%s turned up before its eyes", id)
			}
			if k := rules.Kinds[i]; (e.Work != nil) != (len(k.Words) > 0 || k.Maps != nil && *k.Maps) {
				t.Errorf("a %s with the work %+v", *e.PlacedItemType, e.Work)
			} else if e.Work != nil {
				words[*e.Work.Words] = true
			}
		}
	}
	t.Logf("%d finds in six days, %d gone again: %v; %d different letters", all, lost, kinds, len(words))
	if perDay := all / 6; perDay < 4 || perDay > 14 || len(kinds) < 7 || len(words) < 2 || lost == 0 {
		t.Errorf("%d a day, %d kinds, %d letters, %d gone", perDay, len(kinds), len(words), lost)
	}
	r := requireRestores(t, a, "finds lie about")
	if len(r.finds.Lying) != len(a.finds.Lying) {
		t.Error("the restart lost some")
	}
}

// The kernel accepts all that the finds do, bottles too.
func TestTheKernelTakesFinds(t *testing.T) {
	s := islandState(t)
	b := *s.bundle
	f := *b.manifest.Finds
	f.EveryMillis = 60_000
	f.Kinds = slices.DeleteFunc(slices.Clone(f.Kinds), func(k c.FindKind) bool { return k.ItemType != "curio.bottle" })
	b.manifest.Finds, s.bundle = &f, &b
	k, err := NewKernel(s, []System{FindSystem{}})
	if err != nil {
		t.Fatal(err)
	}
	for s.Tick < 6000 {
		if _, err := k.Step(s); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.finds.Lying) == 0 {
		t.Error("no bottle in ten minutes")
	}
}

// What it finds it picks up, and what it puts down again nobody takes away.
func TestAFindIsPickedUpLikeAnything(t *testing.T) {
	s := islandState(t)
	for len(s.finds.Lying) == 0 {
		s.Tick += c.Tick(FindSystem{}.Cadence(s))
		(FindSystem{}).Step(s, &StepOutput{})
	}
	id := s.finds.Lying[0].ID
	at := s.Entity(id).Construction.Anchor
	item := *s.Entity(id).PlacedItemType
	placed := false
	for _, d := range [][2]int{{2, 0}, {-2, 0}, {0, 2}, {0, -2}, {2, 2}, {-2, -2}} {
		feet := Cell{int(at.X) + d[0], int(at.Y), int(at.Z) + d[1]}
		if standable(t, s, feet) {
			placeCreature(t, s, pickUpActor, feet)
			placed = true
			break
		}
	}
	if !placed {
		t.Skip("no place to stand beside the first find")
	}
	if o, _ := act(t, s, "cmd_pickit001", pickUpAction(id)); o.Status != c.ActionStatusCompleted || itemCount(s.Entity(pickUpActor).Inventory, item) != 1 {
		t.Fatalf("picking up a %s: %+v", item, o)
	}
	s.Tick += c.Tick(FindSystem{}.Cadence(s)) - s.Tick%c.Tick(FindSystem{}.Cadence(s))
	(FindSystem{}).Step(s, &StepOutput{})
	if slices.ContainsFunc(s.finds.Lying, func(l lyingFind) bool { return l.ID == id }) {
		t.Error("it still counts among what lies about")
	}
}

// What the sky shows follows from the weather and the sun, and the same night
// shows the same everywhere.
func TestWhatTheSkyShows(t *testing.T) {
	s := islandState(t)
	names := func(r regionalWeather, sun int) string {
		var out []string
		for _, p := range s.phenomena(r, CelestialSample{SunElevationMilliDegrees: sun}) {
			out = append(out, string(p))
		}
		return strings.Join(out, " ")
	}
	storm := regionalWeather{TemperatureDeciC: 120, HumidityPermille: 900, CloudPermille: 900, WindDeciMPS: 60}
	still := regionalWeather{TemperatureDeciC: 60, HumidityPermille: 800, CloudPermille: 500, WindDeciMPS: 15}
	shower := regionalWeather{TemperatureDeciC: 120, HumidityPermille: 770, CloudPermille: 700, WindDeciMPS: 40}
	after := regionalWeather{TemperatureDeciC: 120, HumidityPermille: 700, CloudPermille: 500, WindDeciMPS: 40, PreviousRainMmPerHour: 4}
	for _, tc := range []struct {
		name string
		r    regionalWeather
		sun  int
		want string
	}{
		{"a downpour on a mild day", storm, 30_000, "thunder"},
		{"the same in the cold", func() regionalWeather { r := storm; r.TemperatureDeciC = 20; return r }(), 30_000, ""},
		{"a still damp dawn", still, 2_000, "fog"},
		{"the same at noon", still, 45_000, ""},
		{"a light shower under a low sun", shower, 20_000, "rainbow"},
		{"the sun after the rain", after, 20_000, "rainbow"},
		{"a shower at night", shower, -20_000, ""},
	} {
		if got := names(tc.r, tc.sun); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.name, got, tc.want)
		}
	}
	// One clear freezing night in a hundred after another.
	clear := regionalWeather{TemperatureDeciC: -40, HumidityPermille: 300, CloudPermille: 100, WindDeciMPS: 20}
	stars, lights, day := 0, 0, s.Clock.DayLengthMillis/s.StepMillis
	for night := range int64(200) {
		s.Tick = c.Tick(night*day + day*3/4) // it begins at six in the morning: this is midnight
		got := names(clear, -30_000)
		s.Tick += c.Tick(day / 12)
		if later := names(clear, -30_000); later != got {
			t.Fatalf("night %d shows %q and two hours later %q", night, got, later)
		}
		if strings.Contains(got, "shooting_stars") {
			stars++
		}
		if strings.Contains(got, "northern_lights") {
			lights++
		}
	}
	if stars < 40 || stars > 80 || lights < 75 || lights > 125 {
		t.Errorf("in 200 clear freezing nights %d with shooting stars and %d with northern lights", stars, lights)
	}
}
