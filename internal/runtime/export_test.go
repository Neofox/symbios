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

// MemoryCheckpoints is every checkpoint log keeps for worldID, oldest first.
func MemoryCheckpoints(log *MemoryEventLog, worldID contracts.WorldID) []Checkpoint {
	log.mu.Lock()
	defer log.mu.Unlock()
	return append([]Checkpoint(nil), log.checkpoints[worldID]...)
}

// StateHash is the hash of r's committed state.
func StateHash(t testing.TB, r *Runtime) string {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	h, err := r.state.Hash()
	if err != nil {
		t.Fatal(err)
	}
	return h
}
