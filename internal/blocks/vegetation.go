package blocks

import (
	"cmp"
	"encoding/binary"
	"encoding/hex"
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
		if len(p.Products) > 8 {
			return fmt.Errorf("blocks: too many products at %s", p.OwnerID)
		}
		for j := 1; j < len(p.Products); j++ {
			if p.Products[j-1].ItemType >= p.Products[j].ItemType {
				return fmt.Errorf("blocks: products out of order at %s", p.OwnerID)
			}
		}
	}
	return nil
}

// validateProjection checks cross-record constraints after schema decoding.
// A plant can adopt a prop, so the two owner lists are independent.
func validateProjection(props []contracts.StaticProp, plants []contracts.PublicPlant) error {
	if len(props) > 8192 {
		return fmt.Errorf("blocks: too many props")
	}
	for i, p := range props {
		if i > 0 && ComparePlantKeys(contracts.PlantKey(props[i-1].ID), contracts.PlantKey(p.ID)) >= 0 {
			return fmt.Errorf("blocks: scenery ids out of order at %s", p.ID)
		}
	}
	return validatePublicPlants(plants)
}

// WorldFingerprint hashes schema-validated records using ADR 0015. Like
// ChunkFingerprint it panics on invalid input. Use VerifyFingerprints at
// untrusted boundaries to report order and fingerprint errors instead.
func WorldFingerprint(chunks []string, bodies []contracts.WaterBody, props []contracts.StaticProp, plants []contracts.PublicPlant, snow []contracts.SnowColumn) string {
	if err := validateProjection(props, plants); err != nil {
		panic(err)
	}
	if err := validateSnow(snow, -1, -1); err != nil {
		panic(err)
	}
	return publicDigest(terrainDigest(chunks, bodies), props, plants, snow)
}

// validateSnow checks the snow patches of a format 3 download: each corner is
// a multiple of 4, inside a volume of width by depth columns (a negative width
// or depth skips that bound), and the list is strictly ascending by z then x.
func validateSnow(snow []contracts.SnowColumn, width, depth int64) error {
	for i, p := range snow {
		switch {
		case p.X%4 != 0:
			return fmt.Errorf("blocks: snow[%d]: x %d is not a multiple of 4", i, p.X)
		case p.Z%4 != 0:
			return fmt.Errorf("blocks: snow[%d]: z %d is not a multiple of 4", i, p.Z)
		case width >= 0 && depth >= 0 && (p.X >= width || p.Z >= depth):
			return fmt.Errorf("blocks: snow[%d]: patch (%d, %d) is outside the %dx%d columns of the volume", i, p.X, p.Z, width, depth)
		}
		if i > 0 {
			if q := snow[i-1]; p.Z < q.Z || p.Z == q.Z && p.X <= q.X {
				return fmt.Errorf("blocks: snow[%d]: patch (%d, %d) is not after patch (%d, %d) in z then x order", i, p.X, p.Z, q.X, q.Z)
			}
		}
	}
	return nil
}

// PublicFingerprint reuses the volume's cached terrain digest.
func (v *Volume) PublicFingerprint(props []contracts.StaticProp, plants []contracts.PublicPlant, snow []contracts.SnowColumn) string {
	if err := validateProjection(props, plants); err != nil {
		panic(err)
	}
	if err := validateSnow(snow, -1, -1); err != nil {
		panic(err)
	}
	return publicDigest(v.Fingerprint(), props, plants, snow)
}

func publicDigest(terrain string, props []contracts.StaticProp, plants []contracts.PublicPlant, snow []contracts.SnowColumn) string {
	raw, err := hex.DecodeString(terrain)
	if err != nil || len(raw) != 8 {
		panic("blocks: invalid internal terrain digest")
	}
	b := append([]byte("symbios.w5\x00"), raw...)
	count := func(n int) { b = binary.LittleEndian.AppendUint32(b, uint32(n)) }
	str := func(s string) { count(len(s)); b = append(b, s...) }
	number := func(x int64) { b = binary.LittleEndian.AppendUint64(b, uint64(x)) }
	count(len(props))
	for _, p := range props {
		str(string(p.ID))
		var cleared byte
		if p.Cleared != nil && *p.Cleared {
			cleared = 1
		}
		b = append(b, cleared)
		gathers := int64(-1)
		if p.GathersLeft != nil {
			gathers = *p.GathersLeft
		}
		number(gathers)
	}
	count(len(plants))
	for _, p := range plants {
		str(string(p.OwnerID))
		str(string(p.Species))
		number(p.Support.X)
		number(p.Support.Y)
		number(p.Support.Z)
		str(string(p.AssetID))
		str(string(p.Stage))
		str(string(p.Condition))
		number(p.Width)
		number(p.Depth)
		number(p.Height)
		number(int64(p.Rotation))
		count(len(p.Products))
		for _, item := range p.Products {
			str(string(item.ItemType))
			str(string(item.Fill))
		}
		// Format 3: each plant ends with one byte, 1 when bare and 0 otherwise.
		var bare byte
		if p.Bare != nil && *p.Bare {
			bare = 1
		}
		b = append(b, bare)
	}
	// Format 3: the snow list, as a count and then x, z and level of each.
	count(len(snow))
	for _, p := range snow {
		count(int(p.X))
		count(int(p.Z))
		b = append(b, byte(p.Level))
	}
	return hash8(b)
}
