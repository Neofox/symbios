// Command geology transforms one opening template during asset export.
// Stdin is a sequence: WorldManifest, AssetManifest, BlockWorld, Entity[].
// Stdout contains only the resulting BlockWorld.
package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"

	c "symbios/generated/go/contracts"
	"symbios/internal/world"
)

const maxBytes = 64 << 20

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "geology:", err)
		os.Exit(1)
	}
}

func run(in io.Reader, out io.Writer) error {
	limited := &io.LimitedReader{R: in, N: maxBytes + 1}
	dec := jsontext.NewDecoder(limited)
	var m c.WorldManifest
	var catalog c.AssetManifest
	var template c.BlockWorld
	for _, v := range []c.Contract{&m, &catalog, &template} {
		raw, err := dec.ReadValue()
		if err != nil {
			return err
		}
		if err := c.DecodeInto(raw, v); err != nil {
			return err
		}
	}
	var rawEntities []jsontext.Value
	if err := json.UnmarshalDecode(dec, &rawEntities); err != nil {
		return err
	}
	if rawEntities == nil {
		return fmt.Errorf("expected entity array")
	}
	entities := make([]c.Entity, len(rawEntities))
	for i, raw := range rawEntities {
		if err := c.DecodeInto(raw, &entities[i]); err != nil {
			return fmt.Errorf("entity %d: %w", i, err)
		}
	}
	if _, err := dec.ReadValue(); err != io.EOF || limited.N == 0 {
		return fmt.Errorf("trailing or oversized input")
	}
	result, err := world.GenerateGeology(m, catalog, template, entities)
	if err != nil {
		return err
	}
	data, err := c.Encode(result)
	if err != nil {
		return err
	}
	if len(data) > maxBytes {
		return fmt.Errorf("oversized output")
	}
	_, err = out.Write(data)
	return err
}
