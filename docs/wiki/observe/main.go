// Command observe exports the installed creature's initial perception for the wiki.
// With -facts it prints the installed kernel schedule and save format instead.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
	"symbios/internal/world"
)

func observation() ([]byte, error) {
	data, err := runtime.LoadWorld("worlds/island", "assets/runtime")
	if err != nil {
		return nil, err
	}
	r, err := runtime.New(runtime.Config{}, data, nil, runtime.NewMemoryEventLog())
	if err != nil {
		return nil, err
	}
	for _, e := range data.Entities {
		if e.Kind == contracts.EntityKindCreature {
			obs, err := r.Observe(e.ID)
			if err != nil {
				return nil, err
			}
			return contracts.Encode(obs)
		}
	}
	return nil, fmt.Errorf("no creature in the installed world")
}

// facts reads the schedule the installed island runs, without stepping it.
func facts() ([]byte, error) {
	data, err := runtime.LoadWorld("worlds/island", "assets/runtime")
	if err != nil {
		return nil, err
	}
	plants := map[contracts.Slug]int{}
	water := map[contracts.WaterBodyKind]int{}
	schedule, err := runtime.RunLab(data, 0, time.Now, func(s *world.State, _ []contracts.WorldEvent) error {
		s.LabPlants(func(p contracts.LabPlant, _ int64) { plants[p.Species]++ })
		for _, b := range s.LabWaterBodies() {
			water[b.Kind]++
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var handlers []contracts.ActionKind
	for _, kind := range contracts.ActionKindValues {
		if world.ImplementsAction(kind) {
			handlers = append(handlers, kind)
		}
	}
	return json.Marshal(struct {
		Handlers    []contracts.ActionKind          `json:"handlers"`
		Schedule    []world.ScheduleEntry           `json:"schedule"`
		Plants      map[contracts.Slug]int          `json:"plants"`
		WaterBodies map[contracts.WaterBodyKind]int `json:"waterBodies"`
	}{handlers, schedule, plants, water})
}

func main() {
	export := observation
	if len(os.Args) == 2 && os.Args[1] == "-facts" {
		export = facts
	}
	data, err := export()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}
