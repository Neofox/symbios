package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"

	"symbios/generated/go/contracts"
)

// loadCommands validates the complete local script before startup has effects.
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
	for i, item := range items {
		cmd, err := contracts.Decode[contracts.ActionCommand](item)
		if err != nil {
			return nil, fmt.Errorf("runtime: %s[%d]: %w", path, i, err)
		}
		if cmd.Issuer != contracts.CommandIssuerTestScript {
			return nil, fmt.Errorf("runtime: %s[%d]: command issuer must be test_script", path, i)
		}
		commands[i] = cmd
	}
	return commands, nil
}
