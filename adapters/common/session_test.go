package common

import (
	"reflect"
	"testing"
)

func TestEncryptDecrypt_RoundTrip(t *testing.T) {
	in := SessionPayload{
		"user_id": "alice",
		"_flash":  map[string]any{"notice": "saved"},
	}
	encoded, err := EncryptSession(in)
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	out := DecryptSession(encoded)
	if out["user_id"] != "alice" {
		t.Errorf("user_id = %v", out["user_id"])
	}
	flash, _ := out["_flash"].(map[string]any)
	if flash["notice"] != "saved" {
		t.Errorf("flash = %v", flash)
	}
}

func TestDecrypt_TamperedReturnsEmpty(t *testing.T) {
	encoded, _ := EncryptSession(SessionPayload{"x": "y"})
	tampered := encoded[:len(encoded)-2] + "AA"
	out := DecryptSession(tampered)
	if len(out) != 0 {
		t.Errorf("tampered cookie should yield empty payload, got %v", out)
	}
}

func TestDecrypt_EmptyAndGarbage(t *testing.T) {
	for _, v := range []string{"", "not-base64!@#", "AAAA"} {
		out := DecryptSession(v)
		if len(out) != 0 {
			t.Errorf("decrypt(%q) = %v, want empty", v, out)
		}
	}
}

func TestDrainFlash_RemovesAndReturns(t *testing.T) {
	payload := SessionPayload{
		"user_id": "alice",
		"_flash":  map[string]any{"notice": "hi", "error": "oh"},
	}
	remaining, drained := DrainFlash(payload)
	if _, has := remaining["_flash"]; has {
		t.Errorf("_flash should be removed from payload")
	}
	if drained["notice"] != "hi" || drained["error"] != "oh" {
		t.Errorf("drained = %v", drained)
	}
	if remaining["user_id"] != "alice" {
		t.Errorf("non-flash keys must remain: %v", remaining)
	}
}

func TestComposeSessionFacts_UserAndFlash(t *testing.T) {
	payload := SessionPayload{"user_id": "alice", "theme": "dark"}
	drained := map[string]any{"notice": "saved"}
	facts := ComposeSessionFacts(payload, drained)
	if facts["user"] != "alice" {
		t.Errorf("user = %v", facts["user"])
	}
	if facts["notice"] != "saved" {
		t.Errorf("notice = %v", facts["notice"])
	}
	if facts["theme"] != "dark" {
		t.Errorf("non-reserved keys should pass through: %v", facts)
	}
	if _, has := facts["user_id"]; has {
		t.Errorf("reserved user_id must not leak: %v", facts)
	}
}

// Confirm ApplySessionMutations behavior at the unit level.
func TestApplySessionMutations(t *testing.T) {
	payload := SessionPayload{"user_id": "alice"}
	resp := map[string]any{"theme": "dark", "user_id": nil}
	flashes := []FlashEntry{{Key: "notice", Msg: "saved"}}
	out, mutated := ApplySessionMutations(payload, resp, flashes, nil)
	if !mutated {
		t.Errorf("expected mutated=true")
	}
	if out["theme"] != "dark" {
		t.Errorf("set not applied: %v", out)
	}
	if _, has := out["user_id"]; has {
		t.Errorf("nil-value should clear key: %v", out)
	}
	flash, _ := out["_flash"].(map[string]any)
	if !reflect.DeepEqual(flash, map[string]any{"notice": "saved"}) {
		t.Errorf("flash not queued: %v", flash)
	}
}
