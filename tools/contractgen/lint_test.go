package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const lintCommon = `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://symbios.invalid/contracts/v1/common.schema.json",
  "title": "Common",
  "$defs": {
    "Slug": { "title": "Slug", "type": "string", "pattern": "^[a-z]{1,8}$" }
  }
}`

// lintDoc wraps a single object type "Thing" whose properties are given.
func lintDoc(props string, extra string) string {
	return `{
  "$schema": "https://json-schema.org/draft/2020-12/schema",
  "$id": "https://symbios.invalid/contracts/v1/thing.schema.json",
  "title": "Thing",
  "type": "object",
  "additionalProperties": false` + extra + `,
  "required": [],
  "properties": {` + props + `}
}`
}

func loadLint(t *testing.T, doc string) error {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "VERSION"), []byte("1.0.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "common.schema.json"), []byte(lintCommon), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "thing.schema.json"), []byte(doc), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := loadModel(dir)
	return err
}

func TestLintAcceptsTheSubset(t *testing.T) {
	doc := lintDoc(`
    "name": { "type": "string", "maxLength": 10 },
    "kind": { "$ref": "common.schema.json#/$defs/Slug" },
    "count": { "type": "integer", "minimum": 0, "maximum": 5 },
    "tags": { "type": "array", "maxItems": 3, "items": { "type": "string", "maxLength": 4 } }`, "")
	if err := loadLint(t, doc); err != nil {
		t.Fatalf("valid subset rejected: %v", err)
	}
}

func TestLintRejectsOutsideTheSubset(t *testing.T) {
	cases := map[string]string{
		"open object": strings.Replace(lintDoc(`"a": { "type": "string", "maxLength": 1 }`, ""),
			`"additionalProperties": false`, `"additionalProperties": true`, 1),
		"unbounded number":          lintDoc(`"a": { "type": "number" }`, ""),
		"unbounded integer":         lintDoc(`"a": { "type": "integer", "minimum": 0 }`, ""),
		"unsafe integer":            lintDoc(`"a": { "type": "integer", "minimum": 0, "maximum": 9007199254740993 }`, ""),
		"unbounded string":          lintDoc(`"a": { "type": "string" }`, ""),
		"unanchored pattern":        lintDoc(`"a": { "type": "string", "pattern": "[a-z]+" }`, ""),
		"unbounded array":           lintDoc(`"a": { "type": "array", "items": { "type": "string", "maxLength": 1 } }`, ""),
		"inline object":             lintDoc(`"a": { "type": "object", "additionalProperties": false, "properties": {} }`, ""),
		"inline enum":               lintDoc(`"a": { "type": "string", "enum": ["x"] }`, ""),
		"map":                       lintDoc(`"a": { "type": "object", "additionalProperties": { "type": "string", "maxLength": 1 } }`, ""),
		"null outside strict files": lintDoc(`"a": { "type": ["string", "null"], "maxLength": 1 }`, ""),
		"unknown keyword":           lintDoc(`"a": { "type": "string", "maxLength": 1, "format": "email" }`, ""),
		"required unknown property": strings.Replace(lintDoc(`"a": { "type": "string", "maxLength": 1 }`, ""),
			`"required": []`, `"required": ["b"]`, 1),
		"dangling ref": lintDoc(`"a": { "$ref": "common.schema.json#/$defs/Nope" }`, ""),
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			err := loadLint(t, doc)
			if err == nil {
				t.Fatalf("lint accepted a schema outside the subset")
			}
			t.Log(err)
		})
	}
}

func TestDiskSchemaResolvesRelativeRefsOnlyInItsOwnNamespace(t *testing.T) {
	wire, disk := t.TempDir(), t.TempDir()
	for name, contents := range map[string]string{"VERSION": "1.0.0", "common.schema.json": lintCommon} {
		if err := os.WriteFile(filepath.Join(wire, name), []byte(contents), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const diskURI = "https://symbios.invalid/contracts/synthetic-disk/v1/"
	path := filepath.Join(disk, "thing.schema.json")
	doc := strings.Replace(lintDoc(`"slug": {"$ref":"common.schema.json#/$defs/Slug"}`, ""), baseURI, diskURI, 1)
	if err := os.WriteFile(path, []byte(doc), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadModel(wire, schemaSource{disk, diskURI}); err == nil || !strings.Contains(err.Error(), "unresolvable") {
		t.Fatalf("disk schema resolved an unqualified reference to a wire schema: %v", err)
	}
}

func TestLintScalarConditions(t *testing.T) {
	const doc = `{
      "$schema":"https://json-schema.org/draft/2020-12/schema",
      "$id":"https://symbios.invalid/contracts/v1/thing.schema.json",
      "title":"Thing","type":"object","additionalProperties":false,
      "required":["metric","value"],
      "properties":{"metric":{"$ref":"#/$defs/Metric"},"value":{"type":"number","minimum":-100,"maximum":100}},
      "$defs":{"Metric":{"type":"string","title":"Metric","enum":["fraction"]}},
      "allOf":[{"if":{"properties":{"metric":{"const":"fraction"}}},"then":{"properties":{"value":{"type":"number","minimum":0,"maximum":1}}}}]
    }`
	if err := loadLint(t, doc); err != nil {
		t.Fatal(err)
	}
	for name, pair := range map[string][2]string{
		"unreachable guard":    {`"const":"fraction"`, `"const":"typo"`},
		"optional guard":       {`"required":["metric","value"]`, `"required":["value"]`},
		"unbounded refinement": {`"minimum":0,"maximum":1`, `"minimum":0`},
		"undeclared target":    {`"then":{"properties":{"value"`, `"then":{"properties":{"other"`},
		"additional keyword":   {`"then":{"properties"`, `"then":{"not":{},"properties"`},
	} {
		t.Run(name, func(t *testing.T) {
			if err := loadLint(t, strings.Replace(doc, pair[0], pair[1], 1)); err == nil {
				t.Fatal("accepted invalid condition")
			}
		})
	}
}

func TestLintUnionVariantWithoutProperties(t *testing.T) {
	doc := `{
	  "$schema": "https://json-schema.org/draft/2020-12/schema",
	  "$id": "https://symbios.invalid/contracts/v1/thing.schema.json",
	  "title": "Thing",
	  "oneOf": [{"$ref":"#/$defs/Branch"}],
	  "$defs": {"Branch":{"title":"Branch","type":"object","additionalProperties":false}}
	}`
	if err := loadLint(t, doc); err == nil || !strings.Contains(err.Error(), "properties") {
		t.Fatalf("expected diagnostic for the incomplete branch: %v", err)
	}
}

func TestStrictArrayNullability(t *testing.T) {
	m := &model{}
	plain := typeRef{prim: "boolean"}
	nullable := typeRef{prim: "boolean", nullable: true}
	for _, tc := range []struct {
		field          field
		goType, tsType string
	}{
		{field{required: true, t: typeRef{array: &plain}}, "[]bool", "boolean[]"},
		{field{required: true, t: typeRef{array: &plain, nullable: true}}, "*[]bool", "boolean[] | null"},
		{field{required: true, t: typeRef{array: &nullable}}, "[]*bool", "(boolean | null)[]"},
	} {
		if got := m.goFieldType(tc.field); got != tc.goType || tsType(tc.field.t) != tc.tsType {
			t.Errorf("got %s and %s, want %s and %s", got, tsType(tc.field.t), tc.goType, tc.tsType)
		}
	}
}
