package blocks

import (
	"cmp"
	"fmt"
	"strings"

	"symbios/generated/go/contracts"
)

// ComparePlantKeys compares schema-validated owners. Canonical scenery
// suffixes have the same width until one million, then grow by a digit.
func ComparePlantKeys(a, b contracts.PlantKey) int {
	if strings.HasPrefix(string(a), "scn_") && strings.HasPrefix(string(b), "scn_") && len(a) != len(b) {
		return cmp.Compare(len(a), len(b))
	}
	return cmp.Compare(a, b)
}

// ValidatePlantEdits checks relationships within a schema-validated part.
// The publisher must also check continuity and total staged cardinality.
func ValidatePlantEdits(e contracts.PlantEdits) error {
	if e.Part < 0 || e.Part >= e.Parts || e.Parts > 1024 {
		return fmt.Errorf("blocks: invalid plant part %d of %d", e.Part, e.Parts)
	}
	if n := len(e.Upserts) + len(e.Removed); n < 1 || n > 64 {
		return fmt.Errorf("blocks: invalid plant edit size %d", n)
	}
	if err := validatePublicPlants(e.Upserts); err != nil {
		return err
	}
	j := 0
	for i, k := range e.Removed {
		if i > 0 && ComparePlantKeys(e.Removed[i-1], k) >= 0 {
			return fmt.Errorf("blocks: plant removals out of order at %s", k)
		}
		for j < len(e.Upserts) && ComparePlantKeys(e.Upserts[j].OwnerID, k) < 0 {
			j++
		}
		if j < len(e.Upserts) && e.Upserts[j].OwnerID == k {
			return fmt.Errorf("blocks: plant %s both removed and replaced", k)
		}
	}
	return nil
}

func validatePublicPlants(plants []contracts.PublicPlant) error {
	if len(plants) > 32768 {
		return fmt.Errorf("blocks: too many plants")
	}
	for i, p := range plants {
		if i > 0 && ComparePlantKeys(plants[i-1].OwnerID, p.OwnerID) >= 0 {
			return fmt.Errorf("blocks: plants out of order at %s", p.OwnerID)
		}
		for j := 1; j < len(p.Products); j++ {
			if p.Products[j-1].ItemType >= p.Products[j].ItemType {
				return fmt.Errorf("blocks: products out of order at %s", p.OwnerID)
			}
		}
	}
	return nil
}
