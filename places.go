package containerist

import (
	"fmt"
	"math/bits"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// PlaceExistsFunc reports whether a candidate place pattern has a file.
//
// The resolver is parameterized over this predicate so the wildcard
// algorithm is unit-testable without disk I/O.
type PlaceExistsFunc func(pattern string) bool

// FilePlaceExists returns a PlaceExistsFunc backed by a directory.
// Each candidate pattern is tested against <dir>/<pattern>.place.
func FilePlaceExists(dir string) PlaceExistsFunc {
	return func(pattern string) bool {
		_, err := os.Stat(filepath.Join(dir, pattern+".place"))
		return err == nil
	}
}

// ResolvePlace runs priority-sorted wildcard matching for the URL
// parts. Returns the first existing pattern, or "" if none match.
//
// Algorithm (PLACE-SPEC §6, lifted from STACK-SPEC §4.3):
//
//   - Enumerate all 2^n candidates (n = len(parts)). Bit i set in the
//     mask means part i is replaced by '*'.
//   - Sort by:
//     1) fewer wildcards first (more-specific beats more-generic);
//     2) on tie, prefer wildcards pushed rightward — so "foo--*" beats
//     "*--bar". (Higher mask wins on tie, because bit i=1 means
//     "wildcard at position i" and higher i is rightward.)
//   - Test each candidate via exists; return the first hit.
//
// Empty parts synthesize ["index"], per spec.
func ResolvePlace(parts []string, exists PlaceExistsFunc) string {
	if len(parts) == 0 {
		parts = []string{"index"}
	}
	n := len(parts)

	type candidate struct {
		mask int
		pop  int
	}
	cands := make([]candidate, 1<<n)
	for mask := 0; mask < (1 << n); mask++ {
		cands[mask] = candidate{mask, bits.OnesCount(uint(mask))}
	}
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].pop != cands[j].pop {
			return cands[i].pop < cands[j].pop
		}
		return cands[i].mask > cands[j].mask
	})

	for _, c := range cands {
		if pat := placePatternFor(parts, c.mask); exists(pat) {
			return pat
		}
	}
	return ""
}

func placePatternFor(parts []string, mask int) string {
	out := make([]string, len(parts))
	for i, p := range parts {
		if mask&(1<<i) != 0 {
			out[i] = "*"
		} else {
			out[i] = p
		}
	}
	return strings.Join(out, "--")
}

// LoadPlace reads <dir>/<pattern>.place and parses it.
// parts drives {{N}} substitution in the place text at parse time.
func LoadPlace(dir, pattern string, parts []string) (Place, error) {
	path := filepath.Join(dir, pattern+".place")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Place{}, fmt.Errorf("place: read %s: %w", path, err)
	}
	p, err := ParsePlace(raw, parts)
	if err != nil {
		return Place{}, err
	}
	p.Name = pattern
	return p, nil
}

// IsHeadless reports whether dir indicates a headless deployment: no
// places/ directory, or one with zero .place files.
//
// At the web adapter layer, headless means: no place renderer resolves;
// every place URL is a 404. Only single-container / raw endpoints answer.
func IsHeadless(dir string) bool {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return true
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".place") {
			return false
		}
	}
	return true
}

// SplitPath decomposes a URL path into parts and a trailing suffix,
// per PLACE-SPEC §6.1.
//
// Examples:
//
//	"/"                  → parts:nil,                  suffix:""
//	"/foo"               → parts:["foo"],              suffix:""
//	"/foo/bar.htmx"      → parts:["foo","bar"],        suffix:"htmx"
//	"/foo/bar"           → parts:["foo","bar"],        suffix:""
func SplitPath(path string) (parts []string, suffix string) {
	path = strings.Trim(path, "/")
	if path == "" {
		return nil, ""
	}
	parts = strings.Split(path, "/")
	last := parts[len(parts)-1]
	if dot := strings.LastIndex(last, "."); dot >= 0 {
		suffix = last[dot+1:]
		parts[len(parts)-1] = last[:dot]
	}
	return parts, suffix
}
