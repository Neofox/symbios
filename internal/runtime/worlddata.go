package runtime

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"

	"symbios/generated/go/contracts"
)

// LoadWorld reads worlds/<name>/manifest.json and entities.json, validating
// both against the contracts and the protocol version.
func LoadWorld(dir string) (contracts.WorldManifest, []contracts.Entity, error) {
	raw, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		return contracts.WorldManifest{}, nil, err
	}
	m, err := contracts.Decode[contracts.WorldManifest](raw)
	if err != nil {
		return m, nil, fmt.Errorf("runtime: %s/manifest.json: %w", dir, err)
	}
	if m.ProtocolVersion != contracts.CurrentProtocolVersion {
		return m, nil, fmt.Errorf("runtime: manifest protocol %s, runtime speaks %s", m.ProtocolVersion, contracts.CurrentProtocolVersion)
	}
	raw, err = os.ReadFile(filepath.Join(dir, "entities.json"))
	if err != nil {
		return m, nil, err
	}
	var doc struct {
		Entities []jsontext.Value `json:"entities"`
	}
	if err := json.Unmarshal(raw, &doc, json.RejectUnknownMembers(true)); err != nil {
		return m, nil, fmt.Errorf("runtime: %s/entities.json: %w", dir, err)
	}
	ents := make([]contracts.Entity, 0, len(doc.Entities))
	for i, e := range doc.Entities {
		ent, err := contracts.Decode[contracts.Entity](e)
		if err != nil {
			return m, nil, fmt.Errorf("runtime: entities[%d]: %w", i, err)
		}
		ents = append(ents, ent)
	}
	return m, ents, nil
}
