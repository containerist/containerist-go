package containerist

import (
	"reflect"
	"testing"
)

func TestResolveIn_Filtering(t *testing.T) {
	schema := InSchema{
		"name": {Required: true},
		"age":  {Default: 30},
	}
	args := map[string]any{
		"name":  "alice",
		"age":   25,
		"extra": "ignored",
	}
	got, err := ResolveIn(args, schema)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := map[string]any{"name": "alice", "age": 25}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestResolveIn_DefaultsAppliedOnAbsent(t *testing.T) {
	schema := InSchema{"limit": {Default: 10}}
	got, _ := ResolveIn(map[string]any{}, schema)
	if got["limit"] != 10 {
		t.Errorf("default not applied: %v", got)
	}
}

func TestResolveIn_DefaultsAppliedOnEmpty(t *testing.T) {
	// IN-SPEC §5.3: nil and "" are empty; 0 and false are not.
	schema := InSchema{"name": {Default: "world"}}
	for _, in := range []map[string]any{{"name": nil}, {"name": ""}} {
		got, _ := ResolveIn(in, schema)
		if got["name"] != "world" {
			t.Errorf("default not applied for %v: got %v", in, got)
		}
	}
	got, _ := ResolveIn(map[string]any{"name": 0}, schema)
	if got["name"] != 0 {
		t.Errorf("0 should NOT be treated as empty; got %v", got)
	}
}

func TestResolveIn_RequiredMissing(t *testing.T) {
	schema := InSchema{"id": {Required: true}}
	_, err := ResolveIn(map[string]any{}, schema)
	if err == nil {
		t.Fatal("expected MissingInputError")
	}
	if _, ok := err.(MissingInputError); !ok {
		t.Errorf("expected MissingInputError, got %T", err)
	}
}

func TestResolveIn_OptionalWithoutDefault_Omitted(t *testing.T) {
	schema := InSchema{"hint": {}}
	got, _ := ResolveIn(map[string]any{}, schema)
	if _, ok := got["hint"]; ok {
		t.Errorf("optional with no default should be omitted: %v", got)
	}
}

func TestCore_Ctn_AppliesSchema_MissingRequiredEmitsErrorBlock(t *testing.T) {
	c := New()
	c.RegisterModWithSchema("greet",
		func(_ *Core, args map[string]any) string {
			return "CTN: greeting\n---\nhi, " + args["name"].(string)
		},
		InSchema{"name": {Required: true}},
	)
	out := c.Ctn("greet", nil)
	if !IsErrorCTN(out) {
		t.Fatalf("missing required should be CTN: error; got %q", out)
	}
}

func TestCore_Ctn_AppliesSchema_DefaultPropagatesToMod(t *testing.T) {
	c := New()
	c.RegisterModWithSchema("greet",
		func(_ *Core, args map[string]any) string {
			return "CTN: standard\n---\n" + args["name"].(string)
		},
		InSchema{"name": {Default: "world"}},
	)
	out := c.Ctn("greet", nil)
	if out != "CTN: standard\n---\nworld" {
		t.Fatalf("default not applied; got %q", out)
	}
}

func TestCore_Ctn_AppliesSchema_FiltersUnknown(t *testing.T) {
	c := New()
	c.RegisterModWithSchema("greet",
		func(_ *Core, args map[string]any) string {
			if _, leaked := args["extra"]; leaked {
				t.Errorf("unknown key leaked into mod scope: %v", args)
			}
			return "CTN: standard\n---\nok"
		},
		InSchema{"name": {Required: true}},
	)
	c.Ctn("greet", map[string]any{"name": "x", "extra": "leak?"})
}
