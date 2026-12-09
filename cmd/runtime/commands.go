package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"

	"symbios/generated/go/contracts"
)

// loadCommands validates the complete local script before startup has effects.
// The runtime then runs it as a runtime.CommandScript: each creature's
// commands in file order, each submitted once the previous one is terminal and
// restamped to that tick (observedTick moves to it, expiresAtTick by as much).
// A command that does not complete stops its creature's remaining commands.
// Every command needs its own commandId: the runtime answers a repeated ID
// with the first command's outcome, so a repeat would never run.
func loadCommands(path string) ([]contracts.ActionCommand, error) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var items []jsontext.Value
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, fmt.Errorf("runtime: %s: %w", path, err)
	}
	if items == nil {
		return nil, fmt.Errorf("runtime: %s: expected a JSON array of action commands", path)
	}
	commands := make([]contracts.ActionCommand, len(items))
	first := make(map[contracts.CommandID]int, len(items))
	for i, item := range items {
		cmd, err := contracts.Decode[contracts.ActionCommand](item)
		if err != nil {
			return nil, fmt.Errorf("runtime: %s[%d]: %w", path, i, err)
		}
		if cmd.Issuer != contracts.CommandIssuerTestScript {
			return nil, fmt.Errorf("runtime: %s[%d]: command issuer must be test_script", path, i)
		}
		// Restamping keeps the window's length, which must not be negative.
		if cmd.ExpiresAtTick < cmd.ObservedTick {
			return nil, fmt.Errorf("runtime: %s[%d]: expiresAtTick is before observedTick", path, i)
		}
		if j, ok := first[cmd.CommandID]; ok {
			return nil, fmt.Errorf("runtime: %s[%d]: commandId %s is already used at [%d]", path, i, cmd.CommandID, j)
		}
		first[cmd.CommandID] = i
		commands[i] = cmd
	}
	return commands, nil
}
