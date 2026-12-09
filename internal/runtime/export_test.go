package runtime

import (
	"testing"

	"symbios/generated/go/contracts"
)

// Test-only exports of the staged island scenario (staged_test.go) for the
// external runtime_test package.

func StagedIsland(t testing.TB) WorldData       { return stagedIsland(t) }
func StagedCommands() []contracts.ActionCommand { return stagedCommands() }
func StagedConfig() Config                      { return stagedConfig() }
func StagedDigID() contracts.CommandID          { return stagedDigID }
