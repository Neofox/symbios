package world

import (
	"encoding/json/v2"
	"reflect"
	"testing"

	"symbios/generated/go/contracts"
)

// fillAll sets every field reachable from v: pointers are allocated, slices get
// one element, and scalars a non-zero value. Two calls give equal values.
func fillAll(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		fillAll(v.Elem())
	case reflect.Struct:
		union := v.Type() == reflect.TypeFor[contracts.ActionParams]()
		for i := range v.NumField() {
			// Fill only the selected variant of a union.
			if !union || !v.Field(i).IsNil() {
				fillAll(v.Field(i))
			}
		}
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillAll(v.Index(0))
	case reflect.String:
		if v.String() == "" {
			v.SetString("a")
		}
	case reflect.Int, reflect.Int64, reflect.Int32:
		v.SetInt(1)
	case reflect.Float64:
		v.SetFloat(1)
	case reflect.Bool:
		v.SetBool(true)
	}
}

// mutateAll changes every scalar reachable from v through pointers and slices.
func mutateAll(v reflect.Value) {
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			mutateAll(v.Elem())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			mutateAll(v.Field(i))
		}
	case reflect.Slice:
		for i := range v.Len() {
			mutateAll(v.Index(i))
		}
	case reflect.String:
		v.SetString(v.String() + "x")
	case reflect.Int, reflect.Int64, reflect.Int32:
		v.SetInt(v.Int() + 1)
	case reflect.Float64:
		v.SetFloat(v.Float() + 1)
	case reflect.Bool:
		v.SetBool(!v.Bool())
	}
}

// filledCommand returns a command whose params are the variant for kind with
// every field set: Cell, SceneryID, TargetEntityID and the rest.
func filledCommand(t *testing.T, kind contracts.ActionKind) contracts.ActionCommand {
	t.Helper()
	var cmd contracts.ActionCommand
	// Decoding selects the variant even when its required fields are missing.
	_ = json.Unmarshal([]byte(`{"kind":"`+string(kind)+`"}`), &cmd.Action)
	if cmd.Action.Kind() != string(kind) {
		t.Fatalf("no ActionParams variant for %s", kind)
	}
	fillAll(reflect.ValueOf(&cmd).Elem())
	return cmd
}

// TestCopyCommandOwnsEveryParamsVariant: a command copied into the world shares
// no memory with the caller's, for every action kind.
func TestCopyCommandOwnsEveryParamsVariant(t *testing.T) {
	for _, kind := range contracts.ActionKindValues {
		t.Run(string(kind), func(t *testing.T) {
			original, pristine := filledCommand(t, kind), filledCommand(t, kind)
			if !reflect.DeepEqual(original, pristine) {
				t.Fatal("filledCommand is not deterministic")
			}
			c, sibling := copyCommand(original), copyCommand(original)
			if !reflect.DeepEqual(c, pristine) || !reflect.DeepEqual(sibling, pristine) {
				t.Fatal("copy changed the command")
			}
			mutateAll(reflect.ValueOf(&c).Elem())
			if reflect.DeepEqual(c, pristine) {
				t.Fatal("mutateAll changed nothing")
			}
			if !reflect.DeepEqual(original, pristine) {
				t.Errorf("mutating the copy of a %s command changed the original", kind)
			}
			mutateAll(reflect.ValueOf(&original).Elem())
			if !reflect.DeepEqual(sibling, pristine) {
				t.Errorf("mutating the caller and one copy changed a second %s command", kind)
			}
		})
	}
}

func TestCopyEntityOwnsEveryComponent(t *testing.T) {
	var original, pristine contracts.Entity
	fillAll(reflect.ValueOf(&original).Elem())
	fillAll(reflect.ValueOf(&pristine).Elem())
	first, second := copyEntity(original), copyEntity(original)
	if !reflect.DeepEqual(first, pristine) || !reflect.DeepEqual(second, pristine) {
		t.Fatal("copy changed the entity")
	}
	mutateAll(reflect.ValueOf(&first).Elem())
	if !reflect.DeepEqual(original, pristine) {
		t.Error("mutating a copied component changed the original entity")
	}
	mutateAll(reflect.ValueOf(&original).Elem())
	if !reflect.DeepEqual(second, pristine) {
		t.Error("mutating the original and one copy changed a second entity")
	}
}
