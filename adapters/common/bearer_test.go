package common

import (
	"net/http/httptest"
	"testing"
)

func TestParseAuthorizationBearer(t *testing.T) {
	cases := []struct {
		header  string
		wantTok string
		wantOK  bool
	}{
		{"Bearer abc.def.ghi", "abc.def.ghi", true},
		{"bearer xyz", "xyz", true},     // case-insensitive scheme
		{"Bearer   tok  ", "tok", true}, // surrounding whitespace trimmed
		{"", "", false},                 // absent
		{"Basic abc", "", false},        // non-Bearer scheme
		{"Bearer", "", false},           // no token, no space
		{"Bearer ", "", false},          // empty token
	}
	for _, tc := range cases {
		r := httptest.NewRequest("GET", "/", nil)
		if tc.header != "" {
			r.Header.Set("Authorization", tc.header)
		}
		tok, ok := ParseAuthorizationBearer(r)
		if ok != tc.wantOK || tok != tc.wantTok {
			t.Errorf("ParseAuthorizationBearer(%q) = (%q,%v), want (%q,%v)",
				tc.header, tok, ok, tc.wantTok, tc.wantOK)
		}
	}
}
