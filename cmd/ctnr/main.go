// Command ctnr is a playground binary for the Containerist Go framework.
//
// It wires the demo mods at modules/demo/ to the 5.2 CLI adapter:
//
//	./build                       # regenerate wire.go + go build
//	./ctnr hello name=world
//	./ctnr now
//	./ctnr compose name=Konstantin
//	./ctnr                        # prints usage + registered mods
//
// Not a production entry point. A real site builds its own main.go
// against its own modules/ packages; this binary exists to exercise
// the framework's Core/Stacker boundary with generic demo mods.
//
// The wire() function lives in wire.go (sibling file), generated from
// modules/**/*.go by cmd/wire-gen. Run `go generate ./...` to refresh
// it, or hand-edit wire.go directly — either way it is the single
// source of truth for this binary's dispatch surface.
package main

import (
	"fmt"
	"os"

	"containerist"
	"containerist/adapters/cli"
)

func main() {
	c := containerist.New()
	wire(c) // defined in wire.go
	if err := containerist.LoadContainersFromDir(c, "containers"); err != nil {
		fmt.Fprintf(os.Stderr, "containers: %v\n", err)
	}
	os.Exit(cli.Dispatch(c, os.Args[1:], os.Stdout, os.Stderr))
}
