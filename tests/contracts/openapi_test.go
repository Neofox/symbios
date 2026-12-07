package contracts_test

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"symbios/generated/go/contracts"
)

// TestOpenAPIRefsResolve checks that every $ref in the OpenAPI documents
// points at an existing schema file and, when it has a fragment, at an
// existing node inside it.
func TestOpenAPIRefsResolve(t *testing.T) {
	docs, err := filepath.Glob("../../contracts/v1/openapi/*.openapi.json")
	if err != nil || len(docs) < 2 {
		t.Fatalf("expected observer and mind OpenAPI documents, got %v (%v)", docs, err)
	}
	for _, doc := range docs {
		var root any
		raw, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, &root); err != nil {
			t.Fatalf("%s: %v", doc, err)
		}
		if version, _ := pointer(root, "/info/version"); version != string(contracts.CurrentProtocolVersion) {
			t.Errorf("%s: info.version is %v, want %s", doc, version, contracts.CurrentProtocolVersion)
		}
		refs := 0
		walkRefs(root, func(ref string) {
			refs++
			file, frag, _ := strings.Cut(ref, "#")
			target := root
			if file != "" {
				p := filepath.Join(filepath.Dir(doc), file)
				b, err := os.ReadFile(p)
				if err != nil {
					t.Errorf("%s: $ref %q: %v", filepath.Base(doc), ref, err)
					return
				}
				if err := json.Unmarshal(b, &target); err != nil {
					t.Errorf("%s: $ref %q: %v", filepath.Base(doc), ref, err)
					return
				}
			}
			if _, ok := pointer(target, frag); !ok {
				t.Errorf("%s: $ref %q: fragment does not resolve", filepath.Base(doc), ref)
			}
		})
		if refs == 0 {
			t.Errorf("%s has no $refs", doc)
		}
	}
}

func walkRefs(n any, f func(string)) {
	switch v := n.(type) {
	case map[string]any:
		if r, ok := v["$ref"].(string); ok {
			f(r)
		}
		for _, c := range v {
			walkRefs(c, f)
		}
	case []any:
		for _, c := range v {
			walkRefs(c, f)
		}
	}
}

func pointer(n any, frag string) (any, bool) {
	if frag == "" {
		return n, true
	}
	for _, tok := range strings.Split(strings.TrimPrefix(frag, "/"), "/") {
		tok = strings.ReplaceAll(strings.ReplaceAll(tok, "~1", "/"), "~0", "~")
		switch v := n.(type) {
		case map[string]any:
			c, ok := v[tok]
			if !ok {
				return nil, false
			}
			n = c
		case []any:
			i, err := strconv.Atoi(tok)
			if err != nil || i < 0 || i >= len(v) {
				return nil, false
			}
			n = v[i]
		default:
			return nil, false
		}
	}
	return n, true
}
