// Command ctnrd is a playground HTTP daemon for the Containerist Go
// framework. It wires the demo mods at modules/demo/ to the 5.2 web
// adapter, serves ./places/ for routing, ./skin/ for rendering, and
// listens on :8080 (override with -addr).
//
//	./build                          # regenerate wire + build ctnrd
//	./ctnrd                          # serve :8080
//	curl http://localhost:8080/
//
// Not a production entry point. A real site builds its own main.go
// against its own modules/, places/, and skin/.
//
// wire() is defined in the sibling generated file wire.go; run
// `go generate ./...` (or `./build`) to refresh it from
// modules/**/*.go.
package main

import (
	"flag"
	"log"
	"net/http"

	"containerist"
	"containerist/adapters/web"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP listen address")
	placesDir := flag.String("places", "places", "places directory")
	skinDir := flag.String("skin", "skin", "skin directory")
	trace := flag.Bool("trace", true, "enable the .trace suffix and ?trace=1 flag (dev only)")
	flag.Parse()

	c := containerist.New()
	wire(c)
	if err := containerist.LoadContainersFromDir(c, "containers"); err != nil {
		log.Printf("containers: %v", err)
	}

	a := web.New(c, *placesDir, *skinDir)
	a.Title = "Containerist — demo"
	a.TraceEnabled = *trace

	log.Printf("ctnrd listening on %s  (places=%s skin=%s)", *addr, *placesDir, *skinDir)
	log.Fatal(http.ListenAndServe(*addr, a))
}
