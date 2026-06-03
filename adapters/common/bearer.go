package common

import "net/http"

// ParseAuthorizationBearer extracts the token from an
// "Authorization: Bearer <token>" request header per RFC 6750 / ACTS-SPEC §6.1.
//
// Returns ("", false) if the header is absent, malformed, or uses a
// non-Bearer scheme. Trims trailing whitespace from the token but does
// not validate the token format itself (mods do that).
func ParseAuthorizationBearer(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	if h == "" {
		return "", false
	}
	const prefix = "Bearer "
	if len(h) <= len(prefix) || !equalFold(h[:len(prefix)], prefix) {
		return "", false
	}
	tok := h[len(prefix):]
	// Strip surrounding whitespace; reject empty.
	for len(tok) > 0 && (tok[0] == ' ' || tok[0] == '\t') {
		tok = tok[1:]
	}
	for len(tok) > 0 && (tok[len(tok)-1] == ' ' || tok[len(tok)-1] == '\t') {
		tok = tok[:len(tok)-1]
	}
	if tok == "" {
		return "", false
	}
	return tok, true
}

// equalFold compares two equal-length ASCII strings case-insensitively.
// Cheaper than strings.EqualFold for the short fixed prefix we use here.
func equalFold(a, b string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		x, y := a[i], b[i]
		if x == y {
			continue
		}
		if 'A' <= x && x <= 'Z' {
			x += 32
		}
		if 'A' <= y && y <= 'Z' {
			y += 32
		}
		if x != y {
			return false
		}
	}
	return true
}
