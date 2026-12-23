// Package contracts_test checks the canonical fixtures in contracts/v1/fixtures
// against the generated Go bindings. The TypeScript side runs the same
// fixtures in packages/contracts/test.
package contracts_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"symbios/generated/go/contracts"
)

const fixtureRoot = "../../contracts/v1/fixtures"

// requiredContracts covers the architecture (section 3) and isolated lab roots.
// Each needs at least one valid and one invalid fixture.
var requiredContracts = []string{
	"BlockWorld", "WorldManifest", "Entity", "CreatureBody", "Observation", "ActionDefinition",
	"ActionCommand", "ActionOutcome", "WorldEvent", "WorldSnapshot", "EntityDelta",
	"MindRequest", "MindReply", "BudgetStatus", "ThoughtDraft", "MindPanel", "CreaturePanel",
	"SensorReading", "DeviceStatus", "EnvironmentMapping", "CapabilityDefinition",
	"LabStart", "LabRequest", "LabFrame", "LabReport",
	"LabRun", "LabComparison", "LabSuite", "LabHistoryPage", "LabLayerPage",
}

type invalidFixture struct {
	Description string         `json:"description"`
	ExpectPath  string         `json:"expectPath"`
	Data        jsontext.Value `json:"data"`
}

func fixtureFiles(t *testing.T, kind string) map[string][]string {
	t.Helper()
	out := map[string][]string{}
	dirs, err := os.ReadDir(filepath.Join(fixtureRoot, kind))
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(fixtureRoot, kind, d.Name(), "*.json"))
		slices.Sort(files)
		out[d.Name()] = files
	}
	return out
}

func TestRequiredContractsHaveFixtures(t *testing.T) {
	valid, invalid := fixtureFiles(t, "valid"), fixtureFiles(t, "invalid")
	names := contracts.Names()
	for _, name := range requiredContracts {
		if !slices.Contains(names, name) {
			t.Errorf("required contract %s has no schema", name)
		}
		if len(valid[name]) == 0 {
			t.Errorf("required contract %s has no valid fixture", name)
		}
		if len(invalid[name]) == 0 {
			t.Errorf("required contract %s has no invalid fixture", name)
		}
	}
}

func TestValidFixturesRoundTrip(t *testing.T) {
	for name, files := range fixtureFiles(t, "valid") {
		for _, path := range files {
			t.Run(name+"/"+filepath.Base(path), func(t *testing.T) {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err := contracts.Validate(name, raw); err != nil {
					t.Fatalf("schema rejected valid fixture: %v", err)
				}
				v, ok := contracts.New(name)
				if !ok {
					return // scalar or enum contract; schema validation is the check
				}
				if err := contracts.DecodeInto(raw, v); err != nil {
					t.Fatalf("strict decode: %v", err)
				}
				again, err := contracts.Encode(v)
				if err != nil {
					t.Fatalf("re-encode failed schema validation: %v", err)
				}
				var want, got any
				_ = json.Unmarshal(raw, &want)
				_ = json.Unmarshal(again, &got)
				if !reflect.DeepEqual(want, got) {
					t.Fatalf("round trip changed the document\nwant %s\ngot  %s", raw, again)
				}
			})
		}
	}
}

func TestInvalidFixturesRejected(t *testing.T) {
	for name, files := range fixtureFiles(t, "invalid") {
		for _, path := range files {
			t.Run(name+"/"+filepath.Base(path), func(t *testing.T) {
				raw, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				var fx invalidFixture
				if err := json.Unmarshal(raw, &fx, json.RejectUnknownMembers(true)); err != nil {
					t.Fatalf("invalid fixture wrapper: %v", err)
				}
				if fx.Description == "" || len(fx.Data) == 0 {
					t.Fatal("invalid fixtures need description and data")
				}
				err = contracts.Validate(name, fx.Data)
				if err == nil {
					t.Fatalf("schema accepted invalid fixture (%s)", fx.Description)
				}
				if fx.ExpectPath != "" {
					var ve *jsonschema.ValidationError
					if !errors.As(err, &ve) {
						t.Fatalf("expected a validation error, got %v", err)
					}
					paths := errorPaths(ve)
					if !slices.Contains(paths, fx.ExpectPath) {
						t.Fatalf("no error at %s; got %v", fx.ExpectPath, paths)
					}
				}
			})
		}
	}
}

func errorPaths(ve *jsonschema.ValidationError) []string {
	var out []string
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		p := ""
		for _, seg := range e.InstanceLocation {
			p += "/" + strings.ReplaceAll(strings.ReplaceAll(seg, "~", "~0"), "/", "~1")
		}
		out = append(out, p)
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	return out
}
