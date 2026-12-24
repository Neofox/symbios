package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
	"symbios/internal/api"
	"symbios/internal/runtime"
	"symbios/internal/store/filelog"
	"symbios/internal/world/ckpttest"
)

func TestStartupRequiresConfiguredBlockExport(t *testing.T) {
	assetDir := t.TempDir()
	catalog, err := os.ReadFile("../../assets/runtime/manifest.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(assetDir, "manifest.json"), catalog, 0644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SYMBIOS_ASSET_DIR", assetDir)
	t.Setenv("SYMBIOS_COMMAND_FILE", "")
	t.Setenv("SYMBIOS_WORLD_DIR", "../../worlds/island")
	t.Setenv("SYMBIOS_ADDR", "127.0.0.1:0")
	t.Setenv("SYMBIOS_TIME_SCALE", "1")
	t.Setenv("SYMBIOS_ADMIN_TOKEN", "")
	t.Setenv("SYMBIOS_DATABASE_URL", "")
	t.Setenv("SYMBIOS_CHECKPOINT_EVERY_TICKS", "")
	// Stop before listening even if block validation regresses: no store opens
	// in a file.
	t.Setenv("SYMBIOS_STORE", "file")
	t.Setenv("SYMBIOS_STORE_DIR", filepath.Join(assetDir, "manifest.json"))
	err = run(slog.Default())
	var pathErr *fs.PathError
	if !errors.As(err, &pathErr) || pathErr.Path != filepath.Join(assetDir, "world", "island.blocks.json.gz") || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("startup against an missing block export returned %v", err)
	}
}

// storeEnv pins every variable loadConfig reads that an operator's shell
// could otherwise leak into a test.
func storeEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{"SYMBIOS_STORE", "SYMBIOS_STORE_DIR", "SYMBIOS_DATABASE_URL", "SYMBIOS_CHECKPOINT_EVERY_TICKS", "SYMBIOS_ADMIN_TOKEN", "SYMBIOS_COMMAND_FILE"} {
		t.Setenv(k, "")
	}
	t.Setenv("SYMBIOS_ADDR", "127.0.0.1:0")
	t.Setenv("SYMBIOS_TIME_SCALE", "1")
	t.Setenv("SYMBIOS_WORLD_DIR", "../../worlds/island")
	t.Setenv("SYMBIOS_ASSET_DIR", "../../assets/runtime")
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestTimeScaleRejectsNaN(t *testing.T) {
	storeEnv(t, map[string]string{"SYMBIOS_TIME_SCALE": "NaN"})
	if _, err := loadConfig(); err == nil {
		t.Fatal("accepted a non-finite simulation rate")
	}
}

// TestLoadConfigStore (J1): SYMBIOS_STORE picks the world's store; empty
// means postgres when a database URL is set and memory otherwise. The file
// store needs a directory, postgres a URL, and the checkpoint period is in
// [1, 600] ticks.
func TestLoadConfigStore(t *testing.T) {
	const url = "postgres://user:secret@127.0.0.1:5432/symbios?sslmode=disable"
	for _, tc := range []struct {
		name      string
		env       map[string]string
		store     string
		dir       string
		every     int
		refusedBy string // a word the error must contain; "" means accepted
	}{
		{name: "default is memory", env: nil, store: "memory", every: runtime.DefaultCheckpointEveryTicks},
		{name: "default with a URL is postgres", env: map[string]string{"SYMBIOS_DATABASE_URL": url}, store: "postgres", every: runtime.DefaultCheckpointEveryTicks},
		{name: "explicit memory with a URL", env: map[string]string{"SYMBIOS_STORE": "memory", "SYMBIOS_DATABASE_URL": url}, store: "memory", every: runtime.DefaultCheckpointEveryTicks},
		{name: "file with a directory", env: map[string]string{"SYMBIOS_STORE": "file", "SYMBIOS_STORE_DIR": "/var/symbios"}, store: "file", dir: "/var/symbios", every: runtime.DefaultCheckpointEveryTicks},
		{name: "file with a directory and a URL", env: map[string]string{"SYMBIOS_STORE": "file", "SYMBIOS_STORE_DIR": "/var/symbios", "SYMBIOS_DATABASE_URL": url}, store: "file", dir: "/var/symbios", every: runtime.DefaultCheckpointEveryTicks},
		{name: "postgres with a URL", env: map[string]string{"SYMBIOS_STORE": "postgres", "SYMBIOS_DATABASE_URL": url}, store: "postgres", every: runtime.DefaultCheckpointEveryTicks},
		{name: "file without a directory", env: map[string]string{"SYMBIOS_STORE": "file"}, refusedBy: "SYMBIOS_STORE_DIR"},
		{name: "postgres without a URL", env: map[string]string{"SYMBIOS_STORE": "postgres"}, refusedBy: "SYMBIOS_DATABASE_URL"},
		{name: "an unknown store", env: map[string]string{"SYMBIOS_STORE": "sqlite"}, refusedBy: "SYMBIOS_STORE"},
		{name: "checkpoint period 0", env: map[string]string{"SYMBIOS_CHECKPOINT_EVERY_TICKS": "0"}, refusedBy: "SYMBIOS_CHECKPOINT_EVERY_TICKS"},
		{name: "checkpoint period 601", env: map[string]string{"SYMBIOS_CHECKPOINT_EVERY_TICKS": "601"}, refusedBy: "SYMBIOS_CHECKPOINT_EVERY_TICKS"},
		{name: "checkpoint period x", env: map[string]string{"SYMBIOS_CHECKPOINT_EVERY_TICKS": "x"}, refusedBy: "SYMBIOS_CHECKPOINT_EVERY_TICKS"},
		{name: "checkpoint period 10", env: map[string]string{"SYMBIOS_CHECKPOINT_EVERY_TICKS": "10"}, store: "memory", every: 10},
		{name: "checkpoint period 600", env: map[string]string{"SYMBIOS_CHECKPOINT_EVERY_TICKS": "600"}, store: "memory", every: 600},
	} {
		t.Run(tc.name, func(t *testing.T) {
			storeEnv(t, tc.env)
			c, err := loadConfig()
			if tc.refusedBy != "" {
				if err == nil || !strings.Contains(err.Error(), tc.refusedBy) {
					t.Fatalf("loadConfig() = %+v, %v; want an error naming %s", c.store, err, tc.refusedBy)
				}
				if strings.Contains(err.Error(), "secret") {
					t.Fatalf("the error echoes the database URL: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.store != tc.store || c.storeDir != tc.dir || c.checkpointEvery != tc.every {
				t.Fatalf("store %q dir %q every %d; want %q %q %d", c.store, c.storeDir, c.checkpointEvery, tc.store, tc.dir, tc.every)
			}
		})
	}
}

// TestRuntimeRestartsFromAFileStore (J1, D1): a runtime on a file store runs
// 30 ticks of dig-and-build.json and is abandoned (D4: shutdown and a crash
// take the same path). Reopened through openLog, the same startup restores
// the log: the world resumes at or after the last durable tick in a new
// epoch, and /events shows the cold start at seq 1 and the restart later.
func TestRuntimeRestartsFromAFileStore(t *testing.T) {
	storeEnv(t, map[string]string{"SYMBIOS_STORE": "file", "SYMBIOS_STORE_DIR": t.TempDir()})
	cfg, err := loadConfig()
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	data, err := runtime.LoadWorld(cfg.worldDir, cfg.assetDir)
	if err != nil {
		t.Fatal(err)
	}
	cmds, err := loadCommands(digAndBuildScript)
	if err != nil {
		t.Fatal(err)
	}
	worldID := data.Manifest.WorldID
	ctx := t.Context()

	first, release, err := openLog(ctx, cfg, worldID)
	if err != nil {
		t.Fatal(err)
	}
	r, err := startWorld(ctx, cfg, logger, data, first)
	if err != nil {
		release()
		t.Fatal(err)
	}
	if _, _, err := openLog(ctx, cfg, worldID); !errors.Is(err, filelog.ErrLocked) {
		release()
		t.Fatalf("a second open of a held store returned %v, want filelog.ErrLocked", err)
	}
	script := runtime.NewCommandScript(cmds)
	if err := script.Pump(ctx, r); err != nil {
		release()
		t.Fatal(err)
	}
	for range 30 {
		if err := r.Tick(ctx); err != nil {
			release()
			t.Fatal(err)
		}
		if err := script.Pump(ctx, r); err != nil {
			release()
			t.Fatal(err)
		}
	}
	firstEpoch := r.Epoch()
	release() // abandon: write nothing else

	second, release, err := openLog(ctx, cfg, worldID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(release)
	cursor := second.Cursor(worldID)
	logged, _, err := second.After(ctx, worldID, 0, int(cursor))
	if err != nil || len(logged) == 0 {
		t.Fatal(len(logged), err)
	}
	cp, ok, err := second.LatestCheckpoint(ctx, worldID)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	durable := max(cp.Tick, logged[len(logged)-1].Tick)
	if durable < 30 {
		t.Fatalf("the reopened store's last durable tick is %d, want at least 30", durable)
	}

	r2, err := startWorld(ctx, cfg, logger, data, second)
	if err != nil {
		t.Fatal(err)
	}
	if snap := r2.Snapshot(); snap.Tick < durable || snap.Epoch != r2.Epoch() {
		t.Fatalf("restarted snapshot at tick %d epoch %s; want tick >= %d, epoch %s", snap.Tick, snap.Epoch, durable, r2.Epoch())
	}
	if r2.Epoch() == firstEpoch {
		t.Fatalf("the restarted runtime kept epoch %s", firstEpoch)
	}
	// The script resumes through dedupe, and the world keeps stepping.
	if err := runtime.NewCommandScript(cmds).Pump(ctx, r2); err != nil {
		t.Fatal(err)
	}
	if err := r2.Tick(ctx); err != nil {
		t.Fatal(err)
	}

	srv := httptest.NewServer((&api.Server{Runtime: r2, Events: second, Logger: logger}).Handler())
	defer srv.Close()
	res, err := http.Get(srv.URL + "/v1/worlds/" + string(worldID) + "/events?after=0&limit=500")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if err != nil || res.StatusCode != http.StatusOK {
		t.Fatal(res.StatusCode, err)
	}
	page, err := contracts.Decode[contracts.EventPage](body)
	if err != nil {
		t.Fatal(err)
	}
	var starts []contracts.WorldEvent
	for i, e := range page.Events {
		if e.Seq != contracts.EventSeq(i+1) {
			t.Fatalf("event %d has seq %d", i, e.Seq)
		}
		if e.Payload.WorldStartedEvent != nil {
			starts = append(starts, e)
		}
	}
	if len(starts) != 2 {
		t.Fatalf("%d world_started events, want 2", len(starts))
	}
	cold, restored := starts[0], starts[1]
	if cold.Seq != 1 || cold.Payload.WorldStartedEvent.Mode != contracts.WorldStartModeColdStart || cold.Payload.WorldStartedEvent.Epoch != firstEpoch {
		t.Fatalf("first world_started: %+v", cold)
	}
	w := restored.Payload.WorldStartedEvent
	if restored.Seq <= cold.Seq || w.Mode != contracts.WorldStartModeRestored || w.Epoch != r2.Epoch() || w.RestoredFromTick == nil || *w.RestoredFromTick != durable {
		t.Fatalf("restored world_started: seq %d %+v (from %v), want epoch %s from tick %d", restored.Seq, w, w.RestoredFromTick, r2.Epoch(), durable)
	}
}

func TestW4ScheduleRefusesIncompatibleSavesBeforeWriting(t *testing.T) {
	data, err := runtime.LoadWorld("../../worlds/island", "../../assets/runtime")
	if err != nil {
		t.Fatal(err)
	}
	data.Entities = slices.DeleteFunc(data.Entities, func(e contracts.Entity) bool { return e.Kind == contracts.EntityKindCreature })
	cfg := config{checkpointEvery: 600}
	logger := slog.New(slog.DiscardHandler)
	log := runtime.NewMemoryEventLog()
	r, err := startWorld(t.Context(), cfg, logger, data, log)
	if err != nil {
		t.Fatal(err)
	}
	worldID := data.Manifest.WorldID
	events, _, err := log.After(t.Context(), worldID, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	cp, ok, err := log.LatestCheckpoint(t.Context(), worldID)
	if !ok || err != nil || cp.Format != 23 {
		t.Fatalf("opening checkpoint format %d, found %t, error %v, want format 23", cp.Format, ok, err)
	}
	for range 3000 {
		if err := r.Tick(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	env := r.Snapshot().Environment
	if env.Region == nil || *env.Region != contracts.WeatherRegionSoutheast || env.Variables[1].UpdatedTick != 3000 {
		t.Fatal(env)
	}
	alter := func(key, replacement string) []byte {
		t.Helper()
		record := ckpttest.Read(t, cp.State)
		if replacement == "" {
			delete(record, key)
		} else {
			record[key] = jsontext.Value(replacement)
		}
		return record.Frame(t)
	}
	alterSchedule := func(name, key, original, replacement string) []byte {
		t.Helper()
		var schedule []map[string]jsontext.Value
		if err := json.Unmarshal(ckpttest.Read(t, cp.State)["schedule"], &schedule); err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(schedule, func(entry map[string]jsontext.Value) bool {
			return string(entry["name"]) == `"`+name+`"`
		})
		if i < 0 || string(schedule[i][key]) != original {
			t.Fatalf("expected %s.%s = %s in saved schedule", name, key, original)
		}
		if replacement == "" {
			delete(schedule[i], key)
		} else {
			schedule[i][key] = jsontext.Value(replacement)
		}
		raw, err := json.Marshal(schedule)
		if err != nil {
			t.Fatal(err)
		}
		return alter("schedule", string(raw))
	}
	for _, tc := range []struct {
		name   string
		format int
		state  []byte
		want   string
	}{
		{"W1 state", cp.Format, alter("version", "8"), "version 8"},
		{"W1 row", 8, cp.State, "row format 8"},
		{"W2 state", cp.Format, alter("version", "9"), "version 9"},
		{"W2 row", 9, cp.State, "row format 9"},
		{"W3 state", cp.Format, alter("version", "10"), "version 10"},
		{"W3 row", 10, cp.State, "row format 10"},
		{"W4 state", cp.Format, alter("version", "11"), "version 11"},
		{"W4 row", 11, cp.State, "row format 11"},
		{"W4.1 state", cp.Format, alter("version", "13"), "version 13"},
		{"W4.1 row", 13, cp.State, "row format 13"},
		{"W5 row", 14, cp.State, "row format 14"},
		{"W5 state", cp.Format, alter("version", "14"), "version 14"},
		{"pre-W6 row", 15, []byte("SYMB\x0f"), "row format 15"},
		{"pre-W6 state", cp.Format, alter("version", "15"), "version 15"},
		{"pre-W6 prefix", cp.Format, []byte("SYMB\x0f"), "version 15"},
		{"W6 row", 16, []byte("SYMB\x10"), "row format 16"},
		{"W6 state", cp.Format, alter("version", "16"), "version 16"},
		{"W6 prefix", cp.Format, []byte("SYMB\x10"), "version 16"},
		{"post-W6 row", 17, []byte("SYMB\x11"), "row format 17"},
		{"post-W6 state", cp.Format, alter("version", "17"), "version 17"},
		{"post-W6 prefix", cp.Format, []byte("SYMB\x11"), "version 17"},
		{"W2.1 row", 18, []byte("SYMB\x12"), "row format 18"},
		{"W2.1 state", cp.Format, alter("version", "18"), "version 18"},
		{"W2.1 prefix", cp.Format, []byte("SYMB\x12"), "version 18"},
		{"plan 6 row", 19, []byte("SYMB\x13"), "row format 19"},
		{"plan 6 state", cp.Format, alter("version", "19"), "version 19"},
		{"plan 6 prefix", cp.Format, []byte("SYMB\x13"), "version 19"},
		{"animals row", 20, []byte("SYMB\x14"), "row format 20"},
		{"animals state", cp.Format, alter("version", "20"), "version 20"},
		{"animals prefix", cp.Format, []byte("SYMB\x14"), "version 20"},
		{"dozing row", 21, []byte("SYMB\x15"), "row format 21"},
		{"dozing state", cp.Format, alter("version", "21"), "version 21"},
		{"dozing prefix", cp.Format, []byte("SYMB\x15"), "version 21"},
		{"prior rain law", cp.Format, alterSchedule("rain", "version", "3", "2"), "rain"},
		{"legacy JSON", cp.Format, []byte(`{"version":14}`), "magic"},
		{"resource law", cp.Format, alterSchedule("resources", "version", "1", "2"), "resources"},
		{"resource cadence", cp.Format, alterSchedule("resources", "cadence", "1", "2"), "resources"},
		{"workshop law", cp.Format, alterSchedule("workshop", "version", "1", "2"), "workshop"},
		{"workshop cadence", cp.Format, alterSchedule("workshop", "cadence", "1", "2"), "workshop"},
		{"missing carries", cp.Format, alter("resourceCarries", ""), "resource"},
		{"prior action law", cp.Format, alterSchedule("actions", "version", "17", "16"), "actions"},
		{"other needs law", cp.Format, alterSchedule("needs", "version", "1", "2"), "needs"},
		{"animal law", cp.Format, alterSchedule("animals", "version", "1", "2"), "animals"},
		{"missing animals", cp.Format, alter("animals", ""), "animals"},
		{"mind law", cp.Format, alterSchedule("minds", "version", "1", "2"), "minds"},
		{"missing minds", cp.Format, alter("minds", ""), "minds"},
		{"missing letters", cp.Format, alter("letters", ""), "letters"},
		{"missing plants", cp.Format, alter("plants", ""), "plant"},
		{"W3 protocol", cp.Format, alter("protocol", `"4.2.0"`), "protocol"},
		{"missing weather", cp.Format, alter("weather", ""), "weather"},
		{"null weather", cp.Format, alter("weather", "null"), "weather"},
		{"missing fields", cp.Format, alter("fields", ""), "fields"},
		{"null fields", cp.Format, alter("fields", "null"), "fields"},
		{"missing schedule", cp.Format, alter("schedule", ""), "schedule"},
		{"null schedule", cp.Format, alter("schedule", "null"), "schedule"},
		{"empty schedule", cp.Format, alter("schedule", "[]"), "schedule"},
		{"wrong name", cp.Format, alterSchedule("vegetation", "name", `"vegetation"`, `"regrowth"`), "vegetation"},
		{"prior soil law", cp.Format, alterSchedule("soil", "version", "6", "5"), "soil"},
		{"prior vegetation law", cp.Format, alterSchedule("vegetation", "version", "5", "4"), "vegetation"},
		{"wrong cadence", cp.Format, alterSchedule("vegetation", "cadence", "3000", "3001"), "vegetation"},
		{"wrong phase", cp.Format, alterSchedule("vegetation", "phase", "0", "1"), "vegetation"},
		{"wrong bundle", cp.Format, alter("bundle", `"`+strings.Repeat("a", 64)+`"`), "original bundle"},
		{"missing phase", cp.Format, alterSchedule("weather", "phase", "0", ""), "schedule"},
		{"null phase", cp.Format, alterSchedule("weather", "phase", "0", "null"), "schedule"},
		{"prior liquid law", cp.Format, alterSchedule("liquids", "version", "10", "9"), "liquids"},
		{"missing inputs", cp.Format, alter("inputs", ""), "inputs"},
		{"null inputs", cp.Format, alter("inputs", "null"), "inputs"},
		{"missing rate", cp.Format, alter("inputs", `[{"id":"a","material":"water","area":{"x0":0,"z0":0,"x1":0,"z1":0}}]`), "input"},
		{"null coordinate", cp.Format, alter("inputs", `[{"id":"a","material":"water","area":{"x0":null,"z0":0,"x1":0,"z1":0},"mmPerStep":4}]`), "input"},
		{"unsafe rate", cp.Format, alter("inputs", `[{"id":"a","material":"water","area":{"x0":0,"z0":0,"x1":7,"z1":0},"mmPerStep":9223372036854775807}]`), "input"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := runtime.NewMemoryEventLog()
			old := cp
			old.Format, old.State = tc.format, tc.state
			if err := store.Commit(t.Context(), runtime.Commit{WorldID: worldID, Events: events, Checkpoint: &old}); err != nil {
				t.Fatal(err)
			}
			_, err := startWorld(t.Context(), cfg, logger, data, store)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("restore: %v, want %s", err, tc.want)
			}
			if (tc.format != cp.Format || strings.Contains(tc.want, "version")) && !strings.Contains(err.Error(), "23") {
				t.Fatalf("restore: %v, want current format 23", err)
			}
			kept, ok, err := store.LatestCheckpoint(t.Context(), worldID)
			if !ok || err != nil || !slices.Equal(kept.State, old.State) || kept.Format != old.Format ||
				kept.Tick != old.Tick || kept.EventCursor != old.EventCursor || store.Cursor(worldID) != cp.EventCursor {
				t.Fatalf("refused restore modified the checkpoint or cursor, err %v", err)
			}
		})
	}
}
