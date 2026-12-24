package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	baseURI      = "https://symbios.invalid/contracts/v1/"
	draft202012  = "https://json-schema.org/draft/2020-12/schema"
	maxSafeInt   = 9007199254740991
	schemaSuffix = ".schema.json"
	commonFile   = "common.schema.json"
)

// strictOutputFiles are schemas sent to OpenAI Structured Outputs (strict
// mode). They may use nullable types and must list every property in
// "required". All other contracts express optionality by omission only.
var strictOutputFiles = map[string]bool{
	"desk-draft.schema.json":    true,
	"thought-draft.schema.json": true,
}

type typeKind int

const (
	kindStruct typeKind = iota
	kindEnum
	kindUnion
	kindAlias
)

type schemaFile struct {
	source schemaSource
	name   string // file name, e.g. action-command.schema.json
	stem   string // e.g. action-command
	raw    []byte
	root   *node
	types  []*namedType // in declaration order: root first, then $defs
}

type namedType struct {
	name    string // schema title (TypeScript name)
	kind    typeKind
	file    *schemaFile
	pointer string // "" for the root, "/$defs/<name>" otherwise
	n       *node
	doc     string

	fields     []field    // kindStruct
	exactlyOne [][]string // kindStruct: validation-only "exactly one of" groups
	values     []string   // kindEnum
	discrim    string     // kindUnion: discriminator property
	variants   []variant  // kindUnion
	prim       string     // kindAlias: string | integer | number | boolean
}

type field struct {
	json     string
	doc      string
	required bool
	t        typeRef
}

type typeRef struct {
	prim     string   // primitive JSON type, when not named
	named    string   // named type (schema title)
	array    *typeRef // element type for arrays
	nullable bool
	constVal string
	isConst  bool
	isTrue   bool // boolean const true: a flag that is present only when set
}

type variant struct {
	value    string
	typeName string
}

func (t *namedType) location() string {
	if t.pointer == "" {
		return t.file.source.uri + t.file.name
	}
	return t.file.source.uri + t.file.name + "#" + t.pointer
}

type model struct {
	files   []*schemaFile
	byName  map[string]*namedType
	byLoc   map[string]*namedType // file + "#" + pointer
	version string
	errs    []string
}

func (m *model) errorf(f *schemaFile, ptr, format string, args ...any) {
	m.errs = append(m.errs, fmt.Sprintf("%s#%s: %s", f.name, ptr, fmt.Sprintf(format, args...)))
}

// Each source has an independent $id namespace. The generated package and
// its embedded schema directory share one set of type names and filenames.
type schemaSource struct {
	dir string
	uri string
}

func loadModel(dir string, additional ...schemaSource) (*model, error) {
	m := &model{byName: map[string]*namedType{}, byLoc: map[string]*namedType{}}
	v, err := os.ReadFile(filepath.Join(dir, "VERSION"))
	if err != nil {
		return nil, err
	}
	m.version = strings.TrimSpace(string(v))
	if !regexp.MustCompile(`^(0|[1-9][0-9]*)\.[0-9]+\.[0-9]+(-[0-9a-z.]+)?$`).MatchString(m.version) {
		return nil, fmt.Errorf("VERSION %q is not a semantic version", m.version)
	}
	usedNames := make(map[string]bool)
	for _, source := range append([]schemaSource{{dir, baseURI}}, additional...) {
		paths, err := filepath.Glob(filepath.Join(source.dir, "*"+schemaSuffix))
		if err != nil {
			return nil, err
		}
		if len(paths) == 0 {
			return nil, fmt.Errorf("no schemas in %s", source.dir)
		}
		for _, p := range paths {
			name := filepath.Base(p)
			if usedNames[name] {
				return nil, fmt.Errorf("duplicate schema filename %s", name)
			}
			usedNames[name] = true
			raw, err := os.ReadFile(p)
			if err != nil {
				return nil, err
			}
			root, err := parseNode(raw)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", p, err)
			}
			m.files = append(m.files, &schemaFile{source: source, name: name, stem: strings.TrimSuffix(name, schemaSuffix), raw: raw, root: root})
		}
	}
	for _, f := range m.files {
		m.register(f)
	}
	for _, f := range m.files {
		for _, t := range f.types {
			m.build(t)
		}
	}
	if len(m.errs) > 0 {
		return nil, fmt.Errorf("schema lint failed:\n  %s", strings.Join(m.errs, "\n  "))
	}
	return m, nil
}

var fileNameRE = regexp.MustCompile(`^[a-z][a-z0-9-]*\.schema\.json$`)
var titleRE = regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`)

func (m *model) register(f *schemaFile) {
	r := f.root
	if r.kind != '{' {
		m.errorf(f, "", "root must be an object")
		return
	}
	if !fileNameRE.MatchString(f.name) {
		m.errorf(f, "", "file name must be kebab-case *.schema.json")
	}
	if r.getString("$schema") != draft202012 {
		m.errorf(f, "", "$schema must be %s", draft202012)
	}
	if r.getString("$id") != f.source.uri+f.name {
		m.errorf(f, "", "$id must be %s", f.source.uri+f.name)
	}
	title := r.getString("title")
	if !titleRE.MatchString(title) {
		m.errorf(f, "", "root title must be PascalCase")
	}
	if r.has("type") || r.has("oneOf") {
		if pascal(f.stem) != title {
			m.errorf(f, "", "root title %q must match file stem (%q)", title, pascal(f.stem))
		}
		m.add(f, title, "", r)
	}
	if defs := r.get("$defs"); defs != nil {
		for _, k := range defs.keys {
			d := defs.obj[k]
			if d.getString("title") != k {
				m.errorf(f, "/$defs/"+k, "title must equal the $defs key")
			}
			m.add(f, k, "/$defs/"+k, d)
		}
	}
}

func (m *model) add(f *schemaFile, name, ptr string, n *node) {
	if prev, dup := m.byName[name]; dup {
		m.errorf(f, ptr, "type %q already declared in %s", name, prev.file.name)
		return
	}
	t := &namedType{name: name, file: f, pointer: ptr, n: n, doc: n.getString("description")}
	m.byName[name] = t
	m.byLoc[f.source.uri+f.name+"#"+ptr] = t
	f.types = append(f.types, t)
}

var (
	typeKeys   = []string{"$schema", "$id", "$defs", "$comment", "title", "description", "type", "properties", "required", "additionalProperties", "oneOf", "enum"}
	scalarKeys = []string{"$schema", "$id", "$defs", "$comment", "title", "description", "type", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "minLength", "maxLength", "pattern"}
	propKeys   = []string{"description", "$comment", "$ref", "type", "const", "items", "anyOf", "minimum", "maximum", "exclusiveMinimum", "exclusiveMaximum", "minLength", "maxLength", "pattern", "minItems", "maxItems", "uniqueItems", "deprecated"}
	enumValRE  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	propNameRE = regexp.MustCompile(`^[a-z][A-Za-z0-9]*$`)
)

func (m *model) checkKeys(f *schemaFile, ptr string, n *node, allowed []string) {
	for _, k := range n.keys {
		if !slices.Contains(allowed, k) {
			m.errorf(f, ptr, "keyword %q is outside the contract subset (see contracts/README.md)", k)
		}
	}
}

func (m *model) build(t *namedType) {
	f, n, ptr := t.file, t.n, t.pointer
	switch {
	case n.has("oneOf") && !n.has("type"):
		t.kind = kindUnion
		m.checkKeys(f, ptr, n, typeKeys)
		m.buildUnion(t)
	case n.getString("type") == "object":
		t.kind = kindStruct
		m.checkKeys(f, ptr, n, append(slices.Clone(typeKeys), "allOf"))
		m.buildStruct(t)
	case n.has("enum"):
		t.kind = kindEnum
		m.checkKeys(f, ptr, n, typeKeys)
		if n.getString("type") != "string" {
			m.errorf(f, ptr, "enums must be string enums")
		}
		for _, v := range n.get("enum").arr {
			if v.kind != '"' || !enumValRE.MatchString(v.str) {
				m.errorf(f, ptr, "enum value %q must be lower_snake_case", v.str)
			}
			t.values = append(t.values, v.str)
		}
	default:
		t.kind = kindAlias
		m.checkKeys(f, ptr, n, scalarKeys)
		t.prim = n.getString("type")
		if !slices.Contains([]string{"string", "integer", "number", "boolean"}, t.prim) {
			m.errorf(f, ptr, "named type must be an object, string enum, discriminated union or scalar")
		}
		m.checkScalar(f, ptr, n, t.prim)
	}
}

func (m *model) buildStruct(t *namedType) {
	f, n, ptr := t.file, t.n, t.pointer
	if ap := n.get("additionalProperties"); ap == nil || ap.kind != 'f' {
		m.errorf(f, ptr, "objects must set additionalProperties: false")
	}
	props := n.get("properties")
	if props == nil || props.kind != '{' {
		m.errorf(f, ptr, "objects must declare properties")
		return
	}
	required := n.get("required").strings()
	for _, r := range required {
		if !props.has(r) {
			m.errorf(f, ptr, "required property %q is not declared", r)
		}
	}
	strict := strictOutputFiles[f.name]
	for _, k := range props.keys {
		p := props.obj[k]
		pp := ptr + "/properties/" + k
		if !propNameRE.MatchString(k) {
			m.errorf(f, pp, "property names must be lowerCamelCase")
		}
		fl := field{json: k, doc: p.getString("description"), required: slices.Contains(required, k)}
		fl.t = m.propType(f, pp, p)
		if strict && !fl.required {
			m.errorf(f, pp, "strict-output schemas must list every property in required (use a nullable type instead)")
		}
		if fl.t.isConst && !fl.required {
			m.errorf(f, pp, "const properties must be required")
		}
		t.fields = append(t.fields, fl)
	}
	if cases := n.get("allOf"); cases != nil {
		m.checkScalarConditions(t, cases)
	}
	if one := n.get("oneOf"); one != nil {
		if strict {
			m.errorf(f, ptr, "strict-output schemas cannot use oneOf")
		}
		for i, b := range one.arr {
			req := b.get("required").strings()
			if b.kind != '{' || len(b.keys) != 1 || len(req) == 0 {
				m.errorf(f, fmt.Sprintf("%s/oneOf/%d", ptr, i), "object-level oneOf branches may only contain required")
				continue
			}
			for _, r := range req {
				if !props.has(r) || slices.Contains(required, r) {
					m.errorf(f, ptr, "oneOf group member %q must be a declared optional property", r)
				}
			}
			t.exactlyOne = append(t.exactlyOne, req)
		}
	}
}

// Scalar conditions only refine existing required fields at validation time.
// The two wire validators evaluate the source JSON Schema; no DTO shape changes.
func (m *model) checkScalarConditions(t *namedType, cases *node) {
	f, ptr := t.file, t.pointer+"/allOf"
	if strictOutputFiles[f.name] || cases.kind != '[' || len(cases.arr) == 0 {
		m.errorf(f, ptr, "allOf requires a nonempty list of scalar conditions in a canonical contract")
		return
	}
	declared, required := t.n.get("properties"), t.n.get("required").strings()
	for i, c := range cases.arr {
		loc := fmt.Sprintf("%s/%d", ptr, i)
		guard, result := c.get("if"), c.get("then")
		when, then := guard.get("properties"), result.get("properties")
		if len(c.keys) != 2 || when == nil || len(when.keys) != 1 || len(guard.keys) != 1 ||
			then == nil || len(then.keys) == 0 || len(result.keys) != 1 {
			m.errorf(f, loc, "expected if/then with a single enum guard and scalar property constraints")
			continue
		}
		key := when.keys[0]
		if !slices.Contains(required, key) || !m.enumConstraint(f, loc, declared.get(key), when.get(key)) {
			m.errorf(f, loc, "if must select a member of a required enum field")
		}
		for _, key := range then.keys {
			base, constraint := declared.get(key), then.get(key)
			if !slices.Contains(required, key) {
				m.errorf(f, loc, "then may refine only required fields")
				continue
			}
			if constraint.getString("type") == "number" && base.getString("type") == "number" {
				m.checkKeys(f, loc, constraint, []string{"type", "minimum", "maximum"})
				m.checkScalar(f, loc, constraint, "number")
			} else if !m.enumConstraint(f, loc, base, constraint) {
				m.errorf(f, loc, "then must bound a number or select an enum member")
			}
		}
	}
}

func (m *model) enumConstraint(f *schemaFile, ptr string, base, constraint *node) bool {
	if !base.has("$ref") || len(constraint.keys) != 1 || !constraint.has("const") {
		return false
	}
	enum := m.resolveRef(f, ptr, base.getString("$ref"))
	return enum != nil && slices.Contains(enum.n.get("enum").strings(), constraint.getString("const"))
}

func (m *model) buildUnion(t *namedType) {
	f, ptr := t.file, t.pointer
	if strictOutputFiles[f.name] {
		m.errorf(f, ptr, "strict-output schemas cannot declare unions")
	}
	for i, b := range t.n.get("oneOf").arr {
		bp := fmt.Sprintf("%s/oneOf/%d", ptr, i)
		if b.kind != '{' || len(b.keys) != 1 || !b.has("$ref") {
			m.errorf(f, bp, "union branches must be a bare $ref")
			continue
		}
		vt := m.resolveRef(f, bp, b.getString("$ref"))
		if vt == nil {
			continue
		}
		if vt.n.getString("type") != "object" {
			m.errorf(f, bp, "union variant %s must be an object", vt.name)
			continue
		}
		// Discriminator: the required const property shared by every variant.
		var dKey, dVal string
		props := vt.n.get("properties")
		if props == nil || props.kind != '{' {
			m.errorf(f, bp, "union variant %s must declare properties", vt.name)
			continue
		}
		for _, k := range props.keys {
			if c := props.obj[k].get("const"); c != nil {
				if dKey != "" {
					m.errorf(f, bp, "variant %s has more than one const property", vt.name)
				}
				dKey, dVal = k, c.str
			}
		}
		if dKey == "" {
			m.errorf(f, bp, "variant %s needs a const discriminator property", vt.name)
			continue
		}
		if t.discrim == "" {
			t.discrim = dKey
		} else if t.discrim != dKey {
			m.errorf(f, bp, "variant %s uses discriminator %q, expected %q", vt.name, dKey, t.discrim)
		}
		for _, v := range t.variants {
			if v.value == dVal {
				m.errorf(f, bp, "duplicate discriminator value %q", dVal)
			}
		}
		t.variants = append(t.variants, variant{value: dVal, typeName: vt.name})
	}
}

func (m *model) propType(f *schemaFile, ptr string, p *node) typeRef {
	if p.kind != '{' {
		m.errorf(f, ptr, "property schema must be an object")
		return typeRef{prim: "string"}
	}
	m.checkKeys(f, ptr, p, propKeys)
	strict := strictOutputFiles[f.name]
	switch {
	case p.has("$ref"):
		if t := m.resolveRef(f, ptr, p.getString("$ref")); t != nil {
			return typeRef{named: t.name}
		}
	case p.has("anyOf"):
		a := p.get("anyOf").arr
		if !strict || len(a) != 2 || !a[0].has("$ref") || a[1].getString("type") != "null" || len(a[0].keys) != 1 || len(a[1].keys) != 1 {
			m.errorf(f, ptr, "anyOf is only allowed as [{$ref}, {type: null}] in strict-output schemas")
			return typeRef{prim: "string"}
		}
		if t := m.resolveRef(f, ptr, a[0].getString("$ref")); t != nil {
			return typeRef{named: t.name, nullable: true}
		}
	case p.has("const"):
		c := p.get("const")
		if c.kind == 't' {
			return typeRef{prim: "boolean", isTrue: true}
		}
		if c.kind != '"' {
			m.errorf(f, ptr, "const must be a string or true")
		}
		return typeRef{prim: "string", isConst: true, constVal: c.str}
	default:
		ty := p.get("type")
		nullable := false
		var prim string
		switch {
		case ty == nil:
			m.errorf(f, ptr, "property needs $ref, const or type")
			return typeRef{prim: "string"}
		case ty.kind == '"':
			prim = ty.str
		case ty.kind == '[' && len(ty.arr) == 2 && ty.arr[1].str == "null" && strict:
			prim, nullable = ty.arr[0].str, true
		default:
			m.errorf(f, ptr, "type must be a single JSON type (nullable only in strict-output schemas)")
			return typeRef{prim: "string"}
		}
		switch prim {
		case "object":
			m.errorf(f, ptr, "inline objects are not allowed; declare a named $defs type")
		case "array":
			if !p.has("maxItems") {
				m.errorf(f, ptr, "arrays must declare maxItems")
			}
			items := p.get("items")
			if items == nil {
				m.errorf(f, ptr, "arrays must declare items")
				return typeRef{prim: "string"}
			}
			el := m.propType(f, ptr+"/items", items)
			return typeRef{array: &el, nullable: nullable}
		case "string", "integer", "number", "boolean":
			m.checkScalar(f, ptr, p, prim)
			return typeRef{prim: prim, nullable: nullable}
		default:
			m.errorf(f, ptr, "unsupported type %q", prim)
		}
	}
	return typeRef{prim: "string"}
}

// checkScalar enforces bounded messages: every number has a finite range,
// integers stay within JavaScript's safe range, strings are bounded.
func (m *model) checkScalar(f *schemaFile, ptr string, n *node, prim string) {
	switch prim {
	case "integer", "number":
		lo, hi := n.get("minimum"), n.get("maximum")
		if lo == nil {
			lo = n.get("exclusiveMinimum")
		}
		if hi == nil {
			hi = n.get("exclusiveMaximum")
		}
		if lo == nil || hi == nil {
			m.errorf(f, ptr, "numbers must declare a finite minimum and maximum")
			return
		}
		if prim == "integer" {
			for _, b := range []*node{lo, hi} {
				v, err := strconv.ParseFloat(b.str, 64)
				if err != nil || math.Abs(v) > maxSafeInt || v != math.Trunc(v) {
					m.errorf(f, ptr, "integer bounds must be integers within +/-%d", maxSafeInt)
				}
			}
		}
	case "string":
		if strictOutputFiles[f.name] {
			// OpenAI strict mode rejects minLength/maxLength; output size is
			// bounded by max_output_tokens and re-checked by the canonical
			// contract after mapping.
			if n.has("minLength") || n.has("maxLength") {
				m.errorf(f, ptr, "strict-output schemas cannot use minLength/maxLength")
			}
		} else if !n.has("maxLength") && !n.has("pattern") {
			m.errorf(f, ptr, "strings must declare maxLength or an anchored pattern")
		}
		if p := n.getString("pattern"); p != "" {
			if !strings.HasPrefix(p, "^") || !strings.HasSuffix(p, "$") {
				m.errorf(f, ptr, "patterns must be anchored with ^ and $")
			}
			if _, err := regexp.Compile(p); err != nil {
				m.errorf(f, ptr, "pattern does not compile as RE2: %v", err)
			}
		}
	}
}

func (m *model) resolveRef(f *schemaFile, ptr, ref string) *namedType {
	file, frag, _ := strings.Cut(ref, "#")
	if file == "" {
		file = f.name
	}
	if strictOutputFiles[f.name] && file != f.name {
		m.errorf(f, ptr, "strict-output schemas must be self-contained (local $defs only)")
	}
	t := m.byLoc[f.source.uri+file+"#"+frag]
	if t == nil {
		m.errorf(f, ptr, "unresolvable $ref %q (refs must target a file root or /$defs/<Name>)", ref)
	}
	return t
}

// pascal converts kebab-case or snake_case to PascalCase.
func pascal(s string) string {
	var b strings.Builder
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' || r == '.' }) {
		b.WriteString(strings.ToUpper(part[:1]) + part[1:])
	}
	return b.String()
}
