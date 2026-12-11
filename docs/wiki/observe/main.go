// Command observe exports the installed creature's initial perception for the wiki.
package main

import (
	"fmt"
	"os"

	"symbios/generated/go/contracts"
	"symbios/internal/runtime"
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

func main() {
	data, err := observation()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(string(data))
}
