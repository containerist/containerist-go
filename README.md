# containerist-go

The **Go reference implementation** of [Containerist](https://github.com/containerist/containerist) — a small, portable framework for building websites as stacks of autonomous, federatable containers. Peer to [`containerist-php`](https://github.com/containerist/containerist-php) (the reference the others follow) and [`containerist-ts`](https://github.com/containerist/containerist-ts).

New to Containerist? Start with the **[project hub and specs](https://github.com/containerist/containerist)** — `mission.md` (why it exists) and `docs/containerist.md` (how it's built).

## Quick start

```sh
./build              # go generate + go build → ./ctnr and ./ctnrd

./ctnr hello                # → "hello, world"
./ctnr hello name=alice     # → "hello, alice"  (@args binding)
./ctnr compose name=world   # → two composed blocks

./ctnrd                     # HTTP daemon → http://localhost:8080/
```

Requires Go 1.21+.

## What this is

A minimal, runnable, framework-only Containerist in Go. Seven demo mods exercise every framework mechanism the spec names: default-arg mod, required-arg mod, redirect control-flow, error control-flow, content-type control-flow, custom-CTN-type + skin pair, mod composition via sub-dispatch, and a namespace-flat static container.

No site content. No production mods, no editor, no auth. Instances carry those themselves.

## Authority flow

**The reference leads.** Every framework change — Core, Stackers, infra code, and the wire-gen tool — lands here first, then propagates to instances.

**Instances follow.** Every Go Containerist site carries its own copy of the framework. Instances must not modify framework code. All framework changes come from this reference.

**Propagation is manual.** No `go get`, no package registry, no module versioning for now. Instances are sovereign copies; the reference is the design authority.

## Layout

| Path | Role |
| --- | --- |
| `core.go`, `block.go`, `doc.go` | Core package (realm-free) |
| `stackers/web/`, `stackers/cli/` | Realm adapters |
| `cmd/ctnr/` | CLI binary (main + wire.go) |
| `cmd/ctnrd/` | HTTP daemon (main + wire.go) |
| `cmd/wire-gen/` | Code generator that produces `wire.go` files by scanning `modules/**/*.go` |
| `modules/demo/` | Seven demo mods: hello, echo, redirect-to, not-found, now, feed, compose |
| `skin/` | Framework skins only (standard, error, stack, now, htmx-placeholder, htmx.min.js) |
| `stacks/` | Demo stacks: index, hello--*, bounce, missing, now, feed, compose |
| `build` | Wrapper: `go generate ./...` + `go build ./cmd/...` |
| `block_test.go`, `conformance_test.go` | Tests — Core API + spec-level fixtures |

## Demo mods

Unified across `containerist-php`, `containerist-ts`, and `containerist-go`. All three references register the same seven mods with semantically equivalent output (language-idiom differences only).

| Mod | Demonstrates |
| --- | --- |
| `hello` | Simplest mod; optional `name` (default "world") |
| `echo` | Generic arg round-trip |
| `redirect-to` | `CTN: redirect` control-flow; args `to` + `status` |
| `not-found` | `CTN: error` control-flow; arg `resource` |
| `now` | Custom CTN type; requires `skin/now.{html,css}` pair |
| `feed` | `CTN: content-type` control-flow; raw RSS body, no skinning |
| `compose` | Sub-dispatch via `c.Mod()`; two sibling flat blocks (pillar 3) |

## Running the reference

### Build

```sh
./build
```

Runs `go generate ./...` (regenerates `cmd/ctnr/wire.go` and `cmd/ctnrd/wire.go` by scanning `modules/**/*.go`), then compiles both binaries to `./ctnr` and `./ctnrd`.

### CLI

```sh
./ctnr hello
./ctnr hello name=alice
./ctnr echo text=hello loud=true
./ctnr redirect-to to=/ status=302
./ctnr not-found resource=post
./ctnr now
./ctnr feed
./ctnr compose name=world
```

### HTTP

```sh
./ctnrd        # serves on :8080 by default
```

URL patterns mirror the other references:

```
http://localhost:8080/            → hello
http://localhost:8080/hello/alice → hello with @args-bound name
http://localhost:8080/now         → now (rendered via skin/now.html)
http://localhost:8080/feed        → RSS, Content-Type: application/rss+xml
http://localhost:8080/missing     → 404 via skin/error.html
http://localhost:8080/bounce      → 302 redirect to /
http://localhost:8080/compose     → two blocks: hello + now
```

URL suffix dispatch works: `/hello.ctn`, `/hello.stackctn`, `/hello.htmx`, `/hello.trace`.

### Tests

```sh
go test ./...
```

Runs Core API tests (`block_test.go`) and spec-level conformance tests (`conformance_test.go`).

## Wire generation

`cmd/ctnr/wire.go` and `cmd/ctnrd/wire.go` are generated from `modules/**/*.go` by `cmd/wire-gen`. Convention: a file `modules/<ns>/<stem>.go` is a mod if it exports a top-level function named `PascalCase(<stem>)` with signature `func(*containerist.Core, map[string]any) string`.

`go generate ./...` regenerates both. `go generate -check` (or `./build -check`) reports drift without writing — useful in CI.

Hand-editing wire.go is permitted when necessary; the next `go generate` overwrites.

## Sync discipline (instance ← reference)

When the reference changes, propagate to instances manually:

1. `diff -r containerist-go/core.go containerist-go/block.go containerist-go/stackers containerist-go/cmd/wire-gen containerist-go/build <instance>/`
2. Copy deltas into the instance.
3. Run the instance's `go test ./...` and `./build -check` to verify.

No tooling automates this step. Instance ops keep the framework-sync decision conscious.

## Companion docs

In this repo under `docs/`:

- `containerist.md` — canonical operator briefing (pillars, vocabulary, dispatch map, bans).
- `CTN-SPEC.md`, `IN-SPEC.md`, `STACK-SPEC.md` — wire-format authority.
- `CTN-in-Go.md`, `IN-in-Go.md`, `STACK-in-Go.md` — Go implementation notes.

The canonical specs, the operator briefing (`docs/containerist.md`), the mission, the design rationale, and the language-agnostic conformance fixtures live in the **[Containerist meta repository](https://github.com/containerist/containerist)**.

## Related references

Two sibling reference implementations exist:

- **[containerist-php](https://github.com/containerist/containerist-php)** — PHP implementation (the reference).
- **[containerist-ts](https://github.com/containerist/containerist-ts)** — TypeScript / Next.js implementation.

## What not to do

This is a framework reference, not a site. Do not add:

- Site content (articles, CMS entries, user data)
- Auth, sessions, user management
- Domain mods (blog engine, comment system, editor, etc.)
- Site-specific skins beyond the framework's default block types
- Third-party libs beyond what the framework requires
- Build tools, bundlers, asset pipelines

All of those belong in instances. The reference stays small and framework-focused.

## License

Licensed under the **GNU Affero General Public License v3.0** (AGPL-3.0). See [`LICENSE`](LICENSE).

Because containers and modules are built against and loaded into the framework, works that extend Containerist and are served to users over a network are covered by the same copyleft. If you build on Containerist and put it in front of users, that work is meant to be open source too.

Part of the [Containerist](https://github.com/containerist/containerist) project. Copyright © 2026 Konstantin Weiss.
