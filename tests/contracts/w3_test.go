package contracts_test

import (
	"encoding/json/v2"
	"slices"
	"testing"

	"symbios/generated/go/contracts"
)

func TestW3Boundary(t *testing.T) {
	if got := contracts.CurrentProtocolVersion; got != "4.2.0" {
		t.Errorf("protocol = %s, want 4.2.0", got)
	}
	t.Run("legacy shapes", func(t *testing.T) {
		m, err := contracts.Decode[contracts.WorldManifest](readFixture(t, "valid", "WorldManifest/without-climate.json"))
		if err != nil {
			t.Fatal(err)
		}
		if m.ProtocolVersion != "4.2.0" || m.Climate != nil || m.Soil != nil {
			t.Errorf("legacy manifest protocol %q, climate %+v, soil %+v", m.ProtocolVersion, m.Climate, m.Soil)
		}
		if _, err := contracts.Decode[contracts.Observation](readFixture(t, "valid", "Observation/near-pond.json")); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("visible bands only", func(t *testing.T) {
		raw := readFixture(t, "valid", "Observation/local-conditions.json")
		if _, err := contracts.Decode[contracts.Observation](raw); err != nil {
			t.Fatal(err)
		}
		var doc map[string]any
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		doc["groundwaterMl"] = 30
		privateProbe, err := json.Marshal(doc)
		if err != nil {
			t.Fatal(err)
		}
		if contracts.Validate("Observation", privateProbe) == nil {
			t.Error("accepted private groundwater")
		}
	})
	for _, tc := range []struct{ name, file string }{
		{"LabStart", "plot"}, {"LabRequest", "probe"}, {"LabFrame", "dry-bank"}, {"LabReport", "rain-pulse"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := readFixture(t, "valid", tc.name+"/"+tc.file+".json")
			if err := contracts.Validate(tc.name, raw); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("private frame limits", func(t *testing.T) {
		raw := readFixture(t, "valid", "LabFrame/dry-bank.json")
		frame, err := contracts.Decode[contracts.LabFrame](raw)
		if err != nil {
			t.Fatal(err)
		}
		if contracts.Validate("StreamMessage", raw) == nil {
			t.Error("private frame accepted on the live stream")
		}
		if len(frame.Tiles) != 1 || len(frame.Plants) != 1 {
			t.Fatal("need one surface and one plant in the sample")
		}
		frame.Tiles = slices.Repeat(frame.Tiles, 256)
		frame.Plants = slices.Repeat(frame.Plants, 64)
		if _, err := contracts.Encode(frame); err != nil {
			t.Fatalf("at both limits: %v", err)
		}
		oversized := frame
		oversized.Tiles = append(frame.Tiles, frame.Tiles[0])
		if _, err := contracts.Encode(oversized); err == nil {
			t.Error("accepted 257 tiles")
		}
		oversized = frame
		oversized.Plants = append(frame.Plants, frame.Plants[0])
		if _, err := contracts.Encode(oversized); err == nil {
			t.Error("accepted 65 plants")
		}
	})
}
