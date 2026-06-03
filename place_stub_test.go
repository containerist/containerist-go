package containerist

import "testing"

// These tests document the deferred-but-parsed features: streaming
// dispatcher and fluid composition modes. The parser accepts them so
// spec-conformant places load cleanly; runtime behavior is stubbed.

func TestParsePlace_AcceptsStreamingDispatcher(t *testing.T) {
	src := `CTN: place
dispatcher: streaming
containers:
  - hello
`
	p, err := ParsePlace([]byte(src), nil)
	if err != nil {
		t.Fatalf("streaming dispatcher should parse cleanly: %v", err)
	}
	// dispatcher value is preserved in Raw for future use.
	if d, _ := p.Raw["dispatcher"].(string); d != "streaming" {
		t.Errorf("dispatcher not preserved in Raw: %v", p.Raw["dispatcher"])
	}
}

func TestParsePlace_AcceptsConstrainedFluidMode(t *testing.T) {
	src := `CTN: place
regions:
  tools:
    mode: constrained-fluid
    candidates:
      - hello
      - world
    containers:
      - hello
`
	p, err := ParsePlace([]byte(src), nil)
	if err != nil {
		t.Fatalf("constrained-fluid mode should parse cleanly: %v", err)
	}
	if len(p.Regions) != 1 || p.Regions[0].Mode != "constrained-fluid" {
		t.Errorf("mode not preserved: %+v", p.Regions)
	}
}

func TestParsePlace_AcceptsOpenFluidMode(t *testing.T) {
	src := `CTN: place
regions:
  main:
    mode: open-fluid
    purpose: do whatever the LLM thinks fits
    containers: []
`
	p, err := ParsePlace([]byte(src), nil)
	if err != nil {
		t.Fatalf("open-fluid mode should parse cleanly: %v", err)
	}
	if p.Regions[0].Mode != "open-fluid" {
		t.Errorf("mode not preserved: %q", p.Regions[0].Mode)
	}
}
