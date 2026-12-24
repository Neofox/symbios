package runtime

import (
	"testing"

	c "symbios/generated/go/contracts"
)

// A body notices its own doing, not that another one names it.
func TestABodyNoticesItsOwnDoing(t *testing.T) {
	me, other := c.EntityID("ent_000001"), c.EntityID("ent_000002")
	step := c.WorldEventPayload{ActionStatusChangedEvent: &c.ActionStatusChangedEvent{}}
	for _, tc := range []struct {
		name string
		e    c.WorldEvent
		want bool
	}{
		{"its own action", c.WorldEvent{ActorID: &me, SubjectIDs: []c.EntityID{me}, Payload: step}, true},
		{"what hung on its line", c.WorldEvent{ActorID: &me, SubjectIDs: []c.EntityID{me}, Payload: c.WorldEventPayload{FishedEvent: &c.FishedEvent{}}}, true},
		{"another's line", c.WorldEvent{ActorID: &other, SubjectIDs: []c.EntityID{other}, Payload: c.WorldEventPayload{FishedEvent: &c.FishedEvent{}}}, false},
		{"another walks to it", c.WorldEvent{ActorID: &other, SubjectIDs: []c.EntityID{other, me}, Payload: step}, false},
		{"its own pack", c.WorldEvent{Payload: c.WorldEventPayload{InventoryChangedEvent: &c.InventoryChangedEvent{EntityID: me}}}, true},
		{"another's pack", c.WorldEvent{ActorID: &me, Payload: c.WorldEventPayload{InventoryChangedEvent: &c.InventoryChangedEvent{EntityID: other}}}, false},
		{"the world stopped and went on", c.WorldEvent{Payload: c.WorldEventPayload{WorldStartedEvent: &c.WorldStartedEvent{}}}, true},
		{"it dozes", c.WorldEvent{Payload: c.WorldEventPayload{DozeChangedEvent: &c.DozeChangedEvent{CreatureID: me}}}, true},
		{"another dozes", c.WorldEvent{Payload: c.WorldEventPayload{DozeChangedEvent: &c.DozeChangedEvent{CreatureID: other}}}, false},
		{"its kiln is done, far away", c.WorldEvent{ActorID: &me, SubjectIDs: []c.EntityID{me}, Payload: c.WorldEventPayload{StationJobChangedEvent: &c.StationJobChangedEvent{}}}, false},
		{"a dog barks somewhere", c.WorldEvent{Payload: c.WorldEventPayload{AnimalDeedEvent: &c.AnimalDeedEvent{Deed: c.AnimalDeedBarked}}}, true},
		{"a dog comes to it", c.WorldEvent{Payload: c.WorldEventPayload{AnimalDeedEvent: &c.AnimalDeedEvent{Deed: c.AnimalDeedCame, CreatureID: &me}}}, true},
		{"a dog comes to another", c.WorldEvent{Payload: c.WorldEventPayload{AnimalDeedEvent: &c.AnimalDeedEvent{Deed: c.AnimalDeedCame, CreatureID: &other}}}, false},
		{"a dog comes ashore", c.WorldEvent{Payload: c.WorldEventPayload{AnimalDeedEvent: &c.AnimalDeedEvent{Deed: c.AnimalDeedCameAshore}}}, false},
		{"a tree's exact crop", c.WorldEvent{ActorID: &me, Payload: c.WorldEventPayload{ResourceChangedEvent: &c.ResourceChangedEvent{}}}, false},
		{"the blocks it dug", c.WorldEvent{ActorID: &me, SubjectIDs: []c.EntityID{me}, Payload: c.WorldEventPayload{BlocksChangedEvent: &c.BlocksChangedEvent{}}}, false},
	} {
		if got := noticed(tc.e, me); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}
