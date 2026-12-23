// Package mind holds the creature's mind (ADR 0028).
package mind

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// A mind knows its creature through the door alone. No file of it, or of its
// program, may reach into the world, the runtime or the world's store.
func TestTheMindKnowsOnlyTheContracts(t *testing.T) {
	files := 0
	for _, root := range []string{".", "../../cmd/mind"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			// The tests let a mind live in a real world, so they know both.
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
			if err != nil {
				return err
			}
			files++
			for _, imp := range f.Imports {
				p, _ := strconv.Unquote(imp.Path.Value)
				// pg only opens a database and knows nothing of what is in it.
				if strings.HasPrefix(p, "symbios/") && p != "symbios/generated/go/contracts" && p != "symbios/internal/pg" && !strings.HasPrefix(p, "symbios/internal/mind") {
					t.Errorf("%s imports %s", path, p)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if files < 8 {
		t.Fatalf("read only %d files", files)
	}
}
