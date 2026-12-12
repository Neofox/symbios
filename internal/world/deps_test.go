package world

import (
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestImportBoundary enforces the package rules in doc.go: world code may use
// only pure stdlib packages and the generated contracts and internal/blocks.
func TestImportBoundary(t *testing.T) {
	forbidden := []string{"net", "database", "os", "time", "math/rand", "crypto/rand", "syscall", "unsafe", "runtime", "log", "sync"}
	allowedModule := map[string]bool{"symbios/generated/go/contracts": true, "symbios/internal/blocks": true}

	files, _ := filepath.Glob("*.go")
	fset := token.NewFileSet()
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		af, err := parser.ParseFile(fset, f, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range af.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: invalid import %s: %v", f, imp.Path.Value, err)
			}
			if strings.Contains(strings.Split(p, "/")[0], ".") || strings.HasPrefix(p, "symbios/") {
				if !allowedModule[p] {
					t.Errorf("%s imports %s; world may only import stdlib, generated contracts and internal/blocks", f, p)
				}
				continue
			}
			if f == "rand.go" && p == "math/rand/v2" {
				continue // Only the checkpointed Rand wrapper needs the PCG implementation.
			}
			for _, bad := range forbidden {
				if p == bad || strings.HasPrefix(p, bad+"/") {
					t.Errorf("%s imports forbidden package %s", f, p)
				}
			}
		}
	}

	// Transitive check: nothing reachable from world may open sockets or run processes.
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Skipf("go list unavailable: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, bad := range []string{"net/http", "database/sql", "os/exec", "github.com/jackc/pgx", "github.com/coder/websocket"} {
			if dep == bad || strings.HasPrefix(dep, bad+"/") {
				t.Errorf("world transitively depends on %s", dep)
			}
		}
	}
}
