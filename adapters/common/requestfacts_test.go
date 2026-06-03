package common

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRequestFacts_QueryAndPOSTBody(t *testing.T) {
	// POST body should win over query on collision; reserved keys dropped.
	body := strings.NewReader("x=from-body&name=alice&q=ignored&trace=ignored")
	r := httptest.NewRequest("POST", "/?x=from-query&page=2", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	facts := RequestFacts(r)
	if facts["x"] != "from-body" {
		t.Errorf("POST body should win over query: got %v", facts["x"])
	}
	if facts["name"] != "alice" {
		t.Errorf("name = %v", facts["name"])
	}
	if facts["page"] != "2" {
		t.Errorf("query-only fact missing: %v", facts["page"])
	}
	if _, has := facts["q"]; has {
		t.Errorf("reserved key q must be dropped")
	}
	if _, has := facts["trace"]; has {
		t.Errorf("reserved key trace must be dropped")
	}
}

func TestRequestFacts_GETIgnoresBody(t *testing.T) {
	r := httptest.NewRequest("GET", "/?a=1", nil)
	facts := RequestFacts(r)
	if facts["a"] != "1" {
		t.Errorf("a = %v", facts["a"])
	}
}
