package cli

import (
	"bytes"
	"strings"
	"testing"

	"containerist"
)

func TestDispatch_Mod(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("hello", func(_ *containerist.Core, args map[string]any) string {
		name, _ := args["name"].(string)
		if name == "" {
			name = "world"
		}
		return "CTN: standard\n---\nHello, " + name + "\n"
	})

	var out, errBuf bytes.Buffer
	rc := Dispatch(c, []string{"hello", "name=alice"}, &out, &errBuf)
	if rc != 0 {
		t.Errorf("rc = %d, want 0", rc)
	}
	if !strings.Contains(out.String(), "Hello, alice") {
		t.Errorf("stdout: %q", out.String())
	}
}

func TestDispatch_StaticContainer_5xNamespaceFlat(t *testing.T) {
	// 5.1: Ctn unifies mod + static container lookup. The CLI now sees
	// both. Static containers are dispatchable from CLI (unlike 4.x).
	c := containerist.New()
	c.RegisterContainer("footer", func() (string, error) {
		return "CTN: standard\n---\n(footer)\n", nil
	})

	var out, errBuf bytes.Buffer
	rc := Dispatch(c, []string{"footer"}, &out, &errBuf)
	if rc != 0 {
		t.Errorf("rc = %d, want 0", rc)
	}
	if !strings.Contains(out.String(), "(footer)") {
		t.Errorf("stdout: %q", out.String())
	}
}

func TestDispatch_Unknown_ExitCode1(t *testing.T) {
	c := containerist.New()
	var out, errBuf bytes.Buffer
	rc := Dispatch(c, []string{"nope"}, &out, &errBuf)
	if rc != 1 {
		t.Errorf("rc = %d, want 1", rc)
	}
	if !strings.Contains(out.String(), "CTN: error") {
		t.Errorf("expected CTN: error on stdout; got %q", out.String())
	}
}

func TestDispatch_NoArgs_ExitCode2(t *testing.T) {
	c := containerist.New()
	var out, errBuf bytes.Buffer
	rc := Dispatch(c, nil, &out, &errBuf)
	if rc != 2 {
		t.Errorf("rc = %d, want 2", rc)
	}
	if !strings.Contains(errBuf.String(), "usage:") {
		t.Errorf("stderr should show usage; got %q", errBuf.String())
	}
}

func TestDispatch_ErrorBlockMidStream_StillExitCode1(t *testing.T) {
	c := containerist.New()
	c.RegisterMod("explode", func(_ *containerist.Core, _ map[string]any) string {
		return "CTN: error\ncode: 500\nmessage: boom\n---\n"
	})
	var out, errBuf bytes.Buffer
	rc := Dispatch(c, []string{"explode"}, &out, &errBuf)
	if rc != 1 {
		t.Errorf("rc = %d, want 1 (CTN starts with error)", rc)
	}
}
