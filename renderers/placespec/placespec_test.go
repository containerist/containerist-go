package placespec

import (
	"strings"
	"testing"

	"containerist"
)

// buildPlace constructs a resolved Place the way the loader would, so
// tests don't depend on .place file parsing.
func buildPlace() containerist.Place {
	return containerist.Place{
		Name: "retropie--*",
		Args: map[string]string{"system": "nes"},
		Raw:  map[string]any{"title": "nes games"},
		Regions: []containerist.Region{
			{
				Name: "flash",
				Mode: "fixed",
				Containers: []containerist.ContainerRef{
					{Name: "flash-messages"},
				},
			},
			{
				Name: "games",
				Mode: "fixed",
				Containers: []containerist.ContainerRef{
					{Name: "heading-system", RawArgs: "system={{system}}"},
					{Name: "retropie-games", RawArgs: "system={{system}}&refresh=5s"},
					{Name: "hint-add-game"},
				},
			},
		},
	}
}

// The rendered spec must be a single, well-formed CTN: place block that
// round-trips through the framework's own ParseCTN.
func TestRenderPlace_RoundTrips(t *testing.T) {
	r := New()
	resp := r.RenderPlace(nil, buildPlace(), nil)

	if resp.Status != 200 {
		t.Errorf("status = %d, want 200", resp.Status)
	}
	if !strings.HasPrefix(resp.ContentType, "text/ctn") {
		t.Errorf("content-type = %q, want text/ctn…", resp.ContentType)
	}

	blocks := containerist.ParseCTN(resp.Body)
	if len(blocks) != 1 {
		t.Fatalf("expected exactly 1 block, got %d:\n%s", len(blocks), resp.Body)
	}
	b := blocks[0]
	if b.Type != "place" {
		t.Fatalf("block type = %q, want place", b.Type)
	}

	fields, ok := b.Fields.(map[string]any)
	if !ok {
		t.Fatalf("frontmatter did not parse as a mapping (YAML error?): %#v\n%s", b.Fields, resp.Body)
	}
	if _, bad := fields["_yaml_error"]; bad {
		t.Fatalf("frontmatter is invalid YAML: %v\n%s", fields["_yaml_error"], resp.Body)
	}

	if fields["name"] != "retropie--*" {
		t.Errorf("name = %v", fields["name"])
	}
	if fields["title"] != "nes games" {
		t.Errorf("title = %v", fields["title"])
	}
	atArgs, ok := fields["@args"].(map[string]any)
	if !ok {
		t.Fatalf("@args missing or wrong shape: %#v", fields["@args"])
	}
	if atArgs["system"] != "nes" {
		t.Errorf("@args.system = %v", atArgs["system"])
	}
}

func TestRenderPlace_RegionsAndContainersInOrder(t *testing.T) {
	r := New()
	resp := r.RenderPlace(nil, buildPlace(), nil)
	b := containerist.ParseCTN(resp.Body)[0]
	fields := b.Fields.(map[string]any)

	regions, ok := fields["regions"].([]any)
	if !ok {
		t.Fatalf("regions not a sequence: %#v", fields["regions"])
	}
	if len(regions) != 2 {
		t.Fatalf("expected 2 regions, got %d", len(regions))
	}

	r0 := regions[0].(map[string]any)
	if r0["name"] != "flash" {
		t.Errorf("region[0].name = %v, want flash", r0["name"])
	}
	r1 := regions[1].(map[string]any)
	if r1["name"] != "games" {
		t.Errorf("region[1].name = %v, want games", r1["name"])
	}

	gamesContainers := r1["containers"].([]any)
	if len(gamesContainers) != 3 {
		t.Fatalf("games region: expected 3 containers, got %d", len(gamesContainers))
	}
	first := gamesContainers[0].(map[string]any)
	if first["name"] != "heading-system" {
		t.Errorf("games[0].name = %v", first["name"])
	}
	last := gamesContainers[2].(map[string]any)
	if last["name"] != "hint-add-game" {
		t.Errorf("games[2].name = %v", last["name"])
	}
}

// Per-line args are resolved against @args, and a reserved `refresh`
// arg is lifted out of args into its own field on the container.
func TestRenderPlace_ResolvesArgsAndLiftsRefresh(t *testing.T) {
	r := New()
	resp := r.RenderPlace(nil, buildPlace(), nil)
	b := containerist.ParseCTN(resp.Body)[0]
	fields := b.Fields.(map[string]any)
	regions := fields["regions"].([]any)
	games := regions[1].(map[string]any)["containers"].([]any)

	// heading-system: args resolved, no refresh.
	heading := games[0].(map[string]any)
	hArgs, ok := heading["args"].(map[string]any)
	if !ok || hArgs["system"] != "nes" {
		t.Errorf("heading-system args = %#v, want system=nes", heading["args"])
	}
	if _, has := heading["refresh"]; has {
		t.Errorf("heading-system should have no refresh: %#v", heading)
	}

	// retropie-games: refresh lifted out, NOT present in args.
	rg := games[1].(map[string]any)
	if rg["refresh"] != "5s" {
		t.Errorf("retropie-games refresh = %v, want 5s", rg["refresh"])
	}
	rgArgs, ok := rg["args"].(map[string]any)
	if !ok || rgArgs["system"] != "nes" {
		t.Errorf("retropie-games args = %#v, want system=nes", rg["args"])
	}
	if _, leaked := rgArgs["refresh"]; leaked {
		t.Errorf("refresh must not remain in args (would reach the mod): %#v", rgArgs)
	}

	// hint-add-game: no args at all.
	hint := games[2].(map[string]any)
	if _, has := hint["args"]; has {
		t.Errorf("hint-add-game should have no args: %#v", hint)
	}
}

// A place without a title must omit the field rather than emit empty.
func TestRenderPlace_OmitsAbsentTitle(t *testing.T) {
	p := buildPlace()
	p.Raw = map[string]any{} // no title
	r := New()
	resp := r.RenderPlace(nil, p, nil)
	if strings.Contains(resp.Body, "title:") {
		t.Errorf("title should be omitted when absent:\n%s", resp.Body)
	}
}
