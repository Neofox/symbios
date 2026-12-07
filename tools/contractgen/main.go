// Command contractgen generates Go and TypeScript bindings, schema copies and
// typed fixtures from the protocol and on-disk JSON Schemas.
//
// Usage (from the repository root):
//
//	go run ./tools/contractgen          # write generated files
//	go run ./tools/contractgen -check   # fail if generated files drifted
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	schemaDir  = "contracts/v1"
	fixtureDir = "contracts/v1/fixtures"
	goOutDir   = "generated/go/contracts"
	tsOutDir   = "packages/contracts/src/generated"
)

func main() {
	check := flag.Bool("check", false, "verify generated files are up to date instead of writing them")
	flag.Parse()
	if err := run(*check); err != nil {
		fmt.Fprintln(os.Stderr, "contractgen:", err)
		os.Exit(1)
	}
}

func run(check bool) error {
	m, err := loadModel(schemaDir, schemaSource{"contracts/terrain/v3", "https://symbios.invalid/contracts/terrain/v3/"})
	if err != nil {
		return err
	}
	out := map[string][]byte{}
	for _, f := range m.files {
		out[filepath.Join(goOutDir, "schemas", f.name)] = f.raw
		if len(f.types) == 0 {
			continue
		}
		src, err := m.genGoFile(f)
		if err != nil {
			return err
		}
		out[filepath.Join(goOutDir, strings.ReplaceAll(f.stem, "-", "_")+".gen.go")] = src
	}
	reg, err := m.genGoRegistry()
	if err != nil {
		return err
	}
	out[filepath.Join(goOutDir, "registry.gen.go")] = reg
	out[filepath.Join(goOutDir, "validate.gen.go")] = []byte(goValidateSrc)
	out[filepath.Join(tsOutDir, "types.ts")] = m.genTSTypes()
	out[filepath.Join(tsOutDir, "registry.ts")] = m.genTSRegistry()
	out[filepath.Join(tsOutDir, "schemas.ts")] = m.genTSSchemas()
	fx, err := m.genTSFixtures(fixtureDir)
	if err != nil {
		return err
	}
	out[filepath.Join(tsOutDir, "fixtures.ts")] = fx

	// Stale files: anything in the output dirs we did not generate.
	var stale []string
	for _, dir := range []string{goOutDir, filepath.Join(goOutDir, "schemas"), tsOutDir} {
		entries, _ := os.ReadDir(dir)
		for _, e := range entries {
			p := filepath.Join(dir, e.Name())
			if e.IsDir() || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			if _, ok := out[p]; !ok {
				stale = append(stale, p)
			}
		}
	}

	paths := make([]string, 0, len(out))
	for p := range out {
		paths = append(paths, p)
	}
	slices.Sort(paths)

	if check {
		var drift []string
		for _, p := range paths {
			cur, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(cur, out[p]) {
				drift = append(drift, p)
			}
		}
		drift = append(drift, stale...)
		if len(drift) > 0 {
			return fmt.Errorf("generated files are out of date; run `make gen`:\n  %s", strings.Join(drift, "\n  "))
		}
		fmt.Printf("contractgen: %d generated files up to date (%d contracts)\n", len(paths), len(m.allTypes()))
		return nil
	}
	for _, p := range stale {
		if err := os.Remove(p); err != nil {
			return err
		}
	}
	for _, p := range paths {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, out[p], 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("contractgen: wrote %d files (%d contracts, removed %d stale)\n", len(paths), len(m.allTypes()), len(stale))
	return nil
}
