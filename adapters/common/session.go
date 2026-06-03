// Package common holds HTTP-adapter machinery shared by the web (HTML)
// and spa (CTN-over-HTTP) adapters: session-cookie crypto, Bearer header
// parsing, multipart extraction, and urlencoded POST-body / query facts.
//
// Both adapters/web and adapters/spa import from here. Adapter-specific
// concerns (HTML page-wrap, auto-PRG, skin serving for web; .spec / .ctn
// dispatch for spa) stay in their own packages.
package common

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"sync"
	"time"
)

// SessionPayload is the decrypted contents of the session cookie.
// Free-form map matching the TS port's shape; reserved key "_flash"
// holds one-shot cross-request messages (drained on read).
type SessionPayload map[string]any

const (
	// SessionCookieName is the cookie that carries the encrypted payload.
	SessionCookieName = "containerist_session"

	// SessionEnvSecret is the env var holding the 32-byte base64 key.
	SessionEnvSecret = "CONTAINERIST_SESSION_SECRET"

	// maxPayloadBytes caps the plaintext payload to leave room for
	// cookie attributes inside the browser's ~4 KB cookie limit.
	maxPayloadBytes = 3584

	ivBytes  = 12 // AES-GCM standard nonce
	tagBytes = 16 // AES-GCM standard auth tag
)

var (
	secretOnce sync.Once
	secret     []byte
	devWarn    sync.Once
)

// getSessionSecret returns the 32-byte AES-256 key.
//
// Precedence:
//   - CONTAINERIST_SESSION_SECRET (32 bytes, base64) — used if present.
//   - In production (no env var, no SESSION_SECRET): panic.
//   - In dev (no env var, default mode): stable derived dev key with a
//     one-time stderr warning. Sessions survive dev-server restarts.
//
// "Production" is determined by env var GO_ENV=production. Anything
// else is dev.
func getSessionSecret() []byte {
	secretOnce.Do(func() {
		raw := os.Getenv(SessionEnvSecret)
		if raw != "" {
			buf, err := base64.StdEncoding.DecodeString(raw)
			if err != nil || len(buf) != 32 {
				panic(fmt.Sprintf("%s must decode to 32 bytes (got %d, err=%v)",
					SessionEnvSecret, len(buf), err))
			}
			secret = buf
			return
		}
		if os.Getenv("GO_ENV") == "production" {
			panic(SessionEnvSecret + " is required in production. " +
				"Generate one: head -c 32 /dev/urandom | base64")
		}
		// Stable dev default.
		devWarn.Do(func() {
			fmt.Fprintln(os.Stderr, "[containerist] using insecure dev session secret. "+
				"Set "+SessionEnvSecret+" in production.")
		})
		h := sha256.Sum256([]byte("containerist-dev-insecure-do-not-use-in-production"))
		secret = h[:]
	})
	return secret
}

// EncryptSession serializes payload to JSON, AES-256-GCM encrypts it,
// and returns a base64-encoded string suitable for a cookie value.
//
// Layout: base64( iv || ciphertext || tag ).
//
// Returns an error if the JSON plaintext exceeds maxPayloadBytes.
func EncryptSession(payload SessionPayload) (string, error) {
	plain, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	if len(plain) > maxPayloadBytes {
		return "", fmt.Errorf("session payload too large: %d bytes (max %d)", len(plain), maxPayloadBytes)
	}

	block, err := aes.NewCipher(getSessionSecret())
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	iv := make([]byte, ivBytes)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", err
	}

	// gcm.Seal appends ciphertext || tag to its prefix arg (here: iv).
	packed := gcm.Seal(iv, iv, plain, nil)
	return base64.RawURLEncoding.EncodeToString(packed), nil
}

// DecryptSession reverses EncryptSession. On any failure (decoding,
// short input, tag mismatch, JSON parse) it returns an empty payload
// and a nil error — a tampered or expired cookie is indistinguishable
// from no cookie at this layer; both yield an unauthenticated request.
//
// This matches the TS port's behavior and avoids leaking validity
// signals (no "valid encryption but bad JSON" vs "tampered" distinction).
func DecryptSession(cookieValue string) SessionPayload {
	if cookieValue == "" {
		return SessionPayload{}
	}
	packed, err := base64.RawURLEncoding.DecodeString(cookieValue)
	if err != nil {
		// Be lenient: accept StdEncoding too (different platforms may set it).
		packed, err = base64.StdEncoding.DecodeString(cookieValue)
		if err != nil {
			return SessionPayload{}
		}
	}
	if len(packed) < ivBytes+tagBytes {
		return SessionPayload{}
	}

	block, err := aes.NewCipher(getSessionSecret())
	if err != nil {
		return SessionPayload{}
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return SessionPayload{}
	}

	iv := packed[:ivBytes]
	ciphertextAndTag := packed[ivBytes:]
	plain, err := gcm.Open(nil, iv, ciphertextAndTag, nil)
	if err != nil {
		return SessionPayload{}
	}

	var payload SessionPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return SessionPayload{}
	}
	if payload == nil {
		payload = SessionPayload{}
	}
	return payload
}

// DrainFlash removes and returns the _flash slot from the payload.
// One-shot semantics per ACTS-SPEC §6.6 (flash act): a flash message
// is delivered exactly once, then disappears.
func DrainFlash(payload SessionPayload) (SessionPayload, map[string]any) {
	drained := map[string]any{}
	raw, ok := payload["_flash"]
	if ok {
		if m, isMap := raw.(map[string]any); isMap {
			drained = m
		}
		delete(payload, "_flash")
	}
	return payload, drained
}

// ComposeSessionFacts builds the arg-lifecycle step-4 facts from the
// drained session + flash entries.
//
//   - "user" key — conventional auth fact (ACTS-SPEC §6). Sourced from
//     payload["user_id"] when present; otherwise nil.
//   - Each flash entry becomes its own arg under its key.
//   - Any non-reserved top-level payload keys override the conventional
//     derivation (e.g. a richer payload["user"] wins).
//
// Reserved keys (not exported as facts): "_flash", "user_id".
func ComposeSessionFacts(payload SessionPayload, drainedFlash map[string]any) map[string]any {
	facts := map[string]any{}
	if uid, ok := payload["user_id"]; ok {
		facts["user"] = uid
	} else {
		facts["user"] = nil
	}
	for k, v := range payload {
		if k == "_flash" || k == "user_id" {
			continue
		}
		facts[k] = v
	}
	for k, v := range drainedFlash {
		facts[k] = v
	}
	return facts
}

// ReadSessionCookie extracts the session payload from the incoming
// request. Always returns a non-nil payload; decryption failures
// silently produce empty.
func ReadSessionCookie(r *http.Request) SessionPayload {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return SessionPayload{}
	}
	return DecryptSession(c.Value)
}

// WriteSessionCookie sets the encrypted session cookie on the response.
//
// Cookie attributes:
//   - HttpOnly (no JS access)
//   - SameSite=Lax (works with redirect-after-POST)
//   - Path=/
//   - Secure: opt-in via the `secure` arg
//   - Max-Age: when ttl > 0, the cookie persists for that duration
//     (sliding window — written on every request that has a session, so
//     active users stay logged in). ttl == 0 → session cookie (until
//     browser close, no Max-Age attribute).
func WriteSessionCookie(w http.ResponseWriter, payload SessionPayload, secure bool, ttl time.Duration) error {
	value, err := EncryptSession(payload)
	if err != nil {
		return err
	}
	cookie := &http.Cookie{
		Name:     SessionCookieName,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
	}
	if ttl > 0 {
		cookie.MaxAge = int(ttl.Seconds())
		cookie.Expires = time.Now().Add(ttl)
	}
	http.SetCookie(w, cookie)
	return nil
}

// ApplySessionMutations merges queued mutations from the renderer
// Response into the working payload.
//
//   - For each key in respSession: nil values mean "clear", anything
//     else means "set".
//   - For each entry in respFlash: append (or set) under payload._flash.
//
// Returns true if any mutation happened (so the adapter knows to
// re-encrypt the cookie).
func ApplySessionMutations(
	payload SessionPayload,
	respSession map[string]any,
	respFlash []FlashEntry,
	drainedFlash map[string]any,
) (SessionPayload, bool) {
	mutated := false

	// drainedFlash was removed from payload on read. If we are NOT
	// adding any new flash entries this request, the drain itself IS
	// a mutation (we must persist the cleared state). So mark mutated
	// when there was a drain to clear.
	if len(drainedFlash) > 0 {
		mutated = true
	}

	for k, v := range respSession {
		if v == nil {
			if _, present := payload[k]; present {
				delete(payload, k)
				mutated = true
			}
			continue
		}
		payload[k] = v
		mutated = true
	}

	if len(respFlash) > 0 {
		mutated = true
		next := map[string]any{}
		if existing, ok := payload["_flash"].(map[string]any); ok {
			for k, v := range existing {
				next[k] = v
			}
		}
		for _, fe := range respFlash {
			next[fe.Key] = fe.Msg
		}
		payload["_flash"] = next
	}

	return payload, mutated
}

// FlashEntry mirrors a renderer's flash entry without importing any
// renderer package (avoids a cycle). Adapters convert their renderer's
// flash slice into []FlashEntry before calling ApplySessionMutations.
type FlashEntry struct {
	Key string
	Msg string
}

// errSessionTooLarge is returned by WriteSessionCookie when the
// encrypted payload would exceed the cookie limit.
var errSessionTooLarge = errors.New("session payload too large")
