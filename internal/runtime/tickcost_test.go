package runtime

import (
	"fmt"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/world"
)

// keptRuntime is the staged island with liquids, its book holding kept
// rejected commands, as a long run keeps them for a simulated day. Its
// checkpoint period is every ticks.
func keptRuntime(t testing.TB, kept, every int) *Runtime {
	t.Helper()
	cfg := stagedConfig()
	cfg.CheckpointEveryTicks = every
	r, err := New(cfg, stagedIsland(t), []world.System{world.LiquidSystem{}}, NewMemoryEventLog())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	for i := range kept {
		r.state.Commands.Submit(keptCommand(i), r.state.WorldID, r.state.Tick, nil)
	}
	return r
}

// keptCommand is a command another world's ID makes this world reject.
func keptCommand(i int) contracts.ActionCommand {
	return contracts.ActionCommand{CommandID: contracts.CommandID(fmt.Sprintf("cmd_kept%08d", i)), WorldID: "wld_other", CreatureID: "ent_000001",
		Issuer: contracts.CommandIssuerTestScript, IssuedAtUnixMillis: stagedWallMilli, Action: contracts.ActionParams{DigParams: &contracts.DigParams{Cell: stagedDig}}}
}

// noCheckpoint is a period no benchmark reaches.
const noCheckpoint = 1 << 30

// Task 4 fix round 1 (review Important 1): the per-tick clone shares the
// command book, so an idle tick allocates the same with 10,000 kept commands
// as with none.
func TestIdleTickCostIsFlatInTheCommandBook(t *testing.T) {
	allocs := func(kept int) float64 {
		r := keptRuntime(t, kept, noCheckpoint)
		return testing.AllocsPerRun(20, func() {
			if err := r.Tick(t.Context()); err != nil {
				t.Fatal(err)
			}
		})
	}
	empty, full := allocs(0), allocs(10_000)
	if full > empty+50 {
		t.Fatalf("an idle tick allocates %.0f times with 10,000 kept commands, %.0f with none", full, empty)
	}
}

// BenchmarkIdleTick: one idle tick (clone, kernel step, commit) with 10,000
// kept commands. Gate: under 1 ms on the M1 Max (not established on the M2).
func BenchmarkIdleTick(b *testing.B) {
	for _, kept := range []int{0, 10_000} {
		for _, every := range []int{noCheckpoint, DefaultCheckpointEveryTicks} {
			name := fmt.Sprintf("kept=%d/checkpoint=%s", kept, map[bool]string{true: "never", false: "every10"}[every == noCheckpoint])
			b.Run(name, func(b *testing.B) {
				r := keptRuntime(b, kept, every)
				b.ReportAllocs()
				for b.Loop() {
					if err := r.Tick(b.Context()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

// BenchmarkAdmission: a new command's admission (clone, submit, a commit with
// its event and row), and a duplicate's, with 10,000 kept commands.
func BenchmarkAdmission(b *testing.B) {
	b.Run("new", func(b *testing.B) {
		r := keptRuntime(b, 10_000, noCheckpoint)
		b.ReportAllocs()
		i := 10_000
		for b.Loop() {
			if _, err := r.SubmitAction(b.Context(), keptCommand(i)); err != nil {
				b.Fatal(err)
			}
			i++
		}
	})
	b.Run("duplicate", func(b *testing.B) {
		r := keptRuntime(b, 10_000, noCheckpoint)
		b.ReportAllocs()
		for b.Loop() {
			if _, err := r.SubmitAction(b.Context(), keptCommand(5_000)); err != nil {
				b.Fatal(err)
			}
		}
	})
}
