package world

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"reflect"

	"symbios/generated/go/contracts"
)

// Check the original JSON before the generated validators materialize an
// untyped tree. The same preflight runs on the writer. Each list has its
// own geometry or schema bound, and all lists in all sections draw from one
// budget for decoded elements, including nested paths and liquid work.
type checkpointJSONBudget struct {
	left  int
	lists [tagFinds + 1]map[string]listLimit
}

type listLimit struct {
	count int
	width int
}

func checkpointList[T any](limit int) listLimit {
	return listLimit{limit, int(reflect.TypeFor[T]().Size())}
}

func newCheckpointJSONBudget(b *Bundle) *checkpointJSONBudget {
	_, height, _ := b.start.Size()
	cells := checkpointCells(b.start)
	return &checkpointJSONBudget{left: maxEnvelopeBytes, lists: [tagFinds + 1]map[string]listLimit{
		tagEntities: {
			"entities":    checkpointList[contracts.Entity](4096),
			"affordances": checkpointList[contracts.ActionKind](12),
			"items":       checkpointList[contracts.ItemStack](maxInventorySlots),
			"picture":     checkpointList[contracts.PaintRow](24),
			"pages":       checkpointList[string](maxPages),
			"shape":       checkpointList[[]contracts.PaintRow](16),
			"notes":       checkpointList[contracts.Note](96),
			"wear":        checkpointList[contracts.ToolWear](16),
			"wants":       checkpointList[contracts.ItemStack](8),
			"gives":       checkpointList[contracts.ItemStack](8),
		},
		tagCommands: {
			"commands":  checkpointList[CommandRecordState](maxEnvelopeBytes),
			"eventSeqs": checkpointList[contracts.EventSeq](16),
			"picture":   checkpointList[contracts.PaintRow](24),
			"pages":     checkpointList[string](maxPages),
			"shape":     checkpointList[[]contracts.PaintRow](16),
			"notes":     checkpointList[contracts.Note](96),
		},
		tagActions: {
			"actions":   checkpointList[activeAction](4096),
			"waypoints": checkpointList[contracts.Vec3](cells + 2),
		},
		tagScenery:   {"scenery": checkpointList[sceneryState](len(b.props))},
		tagResources: {"resourceCarries": checkpointList[resourceCarry](4096)},
		tagBlocks: {
			"chunks":  checkpointList[contracts.BlockChunk](b.start.ChunkCount()),
			"water":   checkpointList[contracts.WaterBody](maxLiquidBodies),
			"falls":   checkpointList[contracts.WaterFall](256),
			"pending": checkpointList[contracts.BlockPos](maxPendingSeeds),
			"holes":   checkpointList[contracts.BlockPos](mostIceHoles),
		},
		tagLiquids: {
			"liquids": checkpointList[savedLiquid](len(b.liquidSpecs)),
			"denied":  checkpointList[contracts.WaterBodyID](maxLiquidBodies),
			"waiting": checkpointList[liquidWait](cells),
			"scans":   checkpointList[liquidScan](height * maxLiquidBodies),
			"lips":    checkpointList[savedLips](maxLiquidBodies),
			"ice":     checkpointList[bodyIce](maxLiquidBodies),
			"holes":   checkpointList[iceHole](maxLiquidBodies * mostIceHoles),
			"splits":  checkpointList[splitState](maxLiquidBodies),
			"groups":  checkpointList[splitGroup](maxPendingSeeds),
			"dirty":   checkpointList[int64](cells),
			"cells":   checkpointList[int64](cells),
			"queue":   checkpointList[int64](cells),
			"visited": checkpointList[[2]int64](cells),
		},
		tagInputs:  {"inputs": checkpointList[LiquidInput](maxLiquidInputs)},
		tagAnimals: {"animals": checkpointList[animalMind](4096), "path": checkpointList[contracts.Vec3](cells + 2)},
		tagMinds:   {"links": checkpointList[mindLink](4096)},
		tagLetters: {"letters": checkpointList[contracts.Letter](maxLetters)},
		tagFinds:   {"finds": checkpointList[*findState](1), "lying": checkpointList[lyingFind](64), "maps": checkpointList[int](32), "strays": checkpointList[dueStray](8), "wants": checkpointList[contracts.ItemStack](8), "done": checkpointList[int](32), "kept": checkpointList[keptOrder](32)},
	}}
}

func (b *checkpointJSONBudget) check(tag byte, data []byte) error {
	if b.lists[tag] == nil {
		return nil // Fixed-size scalar, clock and weather sections have their own byte ceilings.
	}
	d := jsontext.NewDecoder(bytes.NewReader(data))
	return b.value(d, b.lists[tag], sectionNames[tag], 0)
}

// Every object in these closed records has fewer than 32 members and all
// legal paths fit within 12 levels. Also bound invalid input as we scan it,
// including unknown objects that would otherwise reach schema validation.
func (b *checkpointJSONBudget) value(d *jsontext.Decoder, lists map[string]listLimit, name string, depth int) error {
	if depth > 12 {
		return fmt.Errorf("checkpoint JSON too deeply nested")
	}
	start := d.InputOffset()
	kind := d.PeekKind()
	switch kind {
	case '{':
		if _, err := d.ReadToken(); err != nil {
			return err
		}
		// Every field in both movement records is required, even when
		// the route is still empty. The decoder rejects duplicate and
		// unknown keys and validates each Vec3 from its original bytes.
		var required int
		switch name {
		case "move":
			required = reflect.TypeFor[activeMove]().NumField()
		case "target":
			required = reflect.TypeFor[walkTarget]().NumField()
		}
		// A missing acceptedAt would otherwise decode like an admission at
		// tick zero. The other required cursor fields cannot be zero.
		haveAdmission := false
		count := 0
		for d.PeekKind() != '}' {
			if count >= 32 {
				return fmt.Errorf("too many checkpoint object members")
			}
			count++
			key, err := d.ReadToken()
			if err != nil {
				return err
			}
			field := key.String()
			if field == "acceptedAt" {
				haveAdmission = true
			}
			if (required > 0 || name == "actions" || name == "harvest") && d.PeekKind() == 'n' {
				return fmt.Errorf("null checkpoint %s.%s", name, field)
			}
			if _, isList := lists[field]; isList && d.PeekKind() != '[' {
				return fmt.Errorf("expected checkpoint list for %s", field)
			}
			if err := b.value(d, lists, field, depth+1); err != nil {
				return err
			}
		}
		if name == "actions" && !haveAdmission {
			return fmt.Errorf("missing checkpoint action acceptedAt")
		}
		if required > 0 && count != required {
			return fmt.Errorf("incomplete checkpoint %s record (%d fields, want %d)", name, count, required)
		}
	case '[':
		rule, ok := lists[name]
		if !ok {
			return fmt.Errorf("unexpected checkpoint list %q", name)
		}
		if _, err := d.ReadToken(); err != nil {
			return err
		}
		for i := 0; d.PeekKind() != ']'; i++ {
			if i >= rule.count {
				return fmt.Errorf("checkpoint %s list count exceeds %d", name, rule.count)
			}
			if rule.width > b.left {
				return fmt.Errorf("checkpoint %s exceeds shared list budget", name)
			}
			b.left -= rule.width
			if d.PeekKind() == 'n' {
				return fmt.Errorf("null checkpoint list entry in %s", name)
			}
			// The only array-valued elements are the pairs of indices
			// in a split's visited ranges. Their cost was charged above.
			if name == "visited" {
				if err := checkpointRange(d); err != nil {
					return err
				}
			} else if d.PeekKind() == '[' && name != "shape" { // the layers of a shape are lists of rows
				return fmt.Errorf("unexpected nested list in %s", name)
			} else if err := b.value(d, lists, name, depth+1); err != nil {
				return err
			}
		}
	}
	if _, err := d.ReadToken(); err != nil {
		return err
	}
	// Bound even wrong-typed and misplaced data before it reaches
	// contracts.Decode. The largest records are water bodies with 256
	// falls and 64 seeds and chunks with two run strings. Both fit in
	// 64 KiB. The clock already has a 1 KiB section limit.
	if kind != '[' {
		switch name {
		case "entities", "command", "outcome", "chunks", "water", "waypoints", "position":
			if d.InputOffset()-start > 64<<10 {
				return fmt.Errorf("checkpoint %s contract exceeds 64 KiB", name)
			}
		}
	}
	return nil
}

func checkpointRange(d *jsontext.Decoder) error {
	for _, kind := range [...]jsontext.Kind{'[', '0', '0', ']'} {
		if d.PeekKind() != kind {
			return fmt.Errorf("invalid checkpoint visited range")
		}
		if _, err := d.ReadToken(); err != nil {
			return err
		}
	}
	return nil
}
