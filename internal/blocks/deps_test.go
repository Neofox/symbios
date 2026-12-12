package blocks

import (
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestImportBoundary enforces the same purity rule as internal/world: block
// code may use only pure stdlib packages and the generated contracts.
func TestImportBoundary(t *testing.T) {
	forbidden := []string{"net", "database", "os", "time", "math/rand", "crypto/rand", "syscall", "unsafe", "runtime", "log", "sync"}
	allowedModule := map[string]bool{"symbios/generated/go/contracts": true}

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
					t.Errorf("%s imports %s; blocks may only import stdlib and generated contracts", f, p)
				}
				continue
			}
			for _, bad := range forbidden {
				if p == bad || strings.HasPrefix(p, bad+"/") {
					t.Errorf("%s imports forbidden package %s", f, p)
				}
			}
		}
	}

	out, err := exec.Command("go", "list", "-deps", ".").Output()
	if err != nil {
		t.Skipf("go list unavailable: %v", err)
	}
	for _, dep := range strings.Fields(string(out)) {
		for _, bad := range []string{"net/http", "database/sql", "os/exec", "github.com/jackc/pgx", "github.com/coder/websocket"} {
			if dep == bad || strings.HasPrefix(dep, bad+"/") {
				t.Errorf("blocks transitively depends on %s", dep)
			}
		}
	}
}
