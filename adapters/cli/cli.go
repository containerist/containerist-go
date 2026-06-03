// Package cli is the CLI adapter for Containerist 5.2.
//
// Pipeline (matching PHP CliAdapter):
//
//	argv → name + key=value pairs → Core.Ctn → raw renderer →
//	stdout + exit code.
//
// The CLI adapter always uses the raw renderer (CTN passthrough); no
// suffixes, no acts dispatch, no page wrap. It is the simplest possible
// realm adapter — the reference implementation of the Core/adapter
// boundary, mirroring ACTS-SPEC §7.2:
//
//   - Exit code 0 when Core.Ctn returns a non-error CTN.
//   - Exit code 1 when the returned CTN begins with "CTN: error".
//   - Exit code 2 on usage error (no args, malformed invocation).
package cli

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"containerist"
)

// Dispatch runs one mod invocation.
//
// args is typically os.Args[1:]:
//
//	args[0]   = mod name
//	args[1:]  = key=value pairs
//
// Returns the exit code:
//
//	0  success
//	1  Core returned CTN: error
//	2  usage error (no args)
func Dispatch(c *containerist.Core, args []string, out, errw io.Writer) int {
	if len(args) == 0 {
		usage(c, errw)
		return 2
	}

	name := args[0]
	modArgs := parseArgs(args[1:])

	result := c.Ctn(name, modArgs)

	fmt.Fprint(out, result)
	// Trailing newline so the shell prompt doesn't land mid-line.
	if !strings.HasSuffix(result, "\n") {
		fmt.Fprintln(out)
	}

	if containerist.IsErrorCTN(result) {
		return 1
	}
	return 0
}

// parseArgs turns ["name=world", "tone=warm"] into a map. Args without
// '=' are silently skipped (the typed args-struct convention will
// eventually fill in positional / JSON / stdin forms).
func parseArgs(pairs []string) map[string]any {
	out := make(map[string]any)
	for _, p := range pairs {
		if i := strings.IndexByte(p, '='); i > 0 {
			out[p[:i]] = p[i+1:]
		}
	}
	return out
}

// usage writes a brief usage line and lists registered mods (Pillar 4:
// every dispatch path is enumerable from the wiring).
func usage(c *containerist.Core, w io.Writer) {
	fmt.Fprintln(w, "usage: ctnr <name> [key=value ...]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "name may be a registered mod or a static container (namespace-flat per 5.1).")
	if c == nil {
		return
	}
	mods := c.ModNames()
	sort.Strings(mods)
	if len(mods) > 0 {
		fmt.Fprintln(w, "\nregistered mods:")
		for _, m := range mods {
			fmt.Fprintf(w, "  %s\n", m)
		}
	}
	containers := c.ContainerIDs()
	sort.Strings(containers)
	if len(containers) > 0 {
		fmt.Fprintln(w, "\nregistered containers:")
		for _, id := range containers {
			fmt.Fprintf(w, "  %s\n", id)
		}
	}
}
