# containerist-go — briefing

Read this first. It describes the code as it is today (branch `refactor-1`).
Planned changes carry a "(refactor phase N, planned)" mark; the plan is the
spec `flasher-on-ctn/docs/superpowers/specs/2026-12-02-ctn-refactor-design.md`
in the flasher repo (`~/sites/rook/flasher`; git-ignored and local to K's
machine).

## 1. What this is / isn't

- **The Go port of Containerist**: a realm-free Core (mods + static
  containers + `Ctn`), CTN/place/`@in` parsing, realm **adapters** (spa, web,
  cli) and **renderers** (html, raw, source, placespec, fb).
- **The canon is not here.** It lives in the meta repo `~/sites/containerist`:
  - `docs/containerist.md` (pillars, bans);
  - `spec/` (CTN, IN, PLACE, WIRE, ACTS specs; Go realization notes in `spec/implementations/*-in-Go.md`; current line is 5.x).
- `docs/*.md` here are **STALE 4.2.1 copies** (each has a header saying so).
  Do not read them as canon.
- Consumed by the instances through `replace containerist => ../../../containerist-go`:
  `~/sites/rook/carter/carter-on-ctn` (carter, called flasher until 2026-12-04;
  the old `~/sites/rook/flasher` repo points here too) and `~/sites/rook/nest/nest-server`.
  A change here is live in both. Do not break their builds.
- **Isn't:** an application, or home to any instance's logic or names (see 6).
- README layout table is outdated (`stackers/web` etc.); the real dirs are below.

## 2. File map

| Path | What |
|---|---|
| `core.go` | `Core`: `RegisterMod`, `RegisterModWithSchema`, `RegisterContainer`, `Ctn` (mod first, then static container, then stem fallback; always returns CTN, mod panics become `CTN: error`), `ErrorBlock`, `IsErrorCTN` |
| `block.go` | `Block{Type, Fields any, Body}`, `ParseCTN` (CTN-SPEC §4) |
| `in.go` | `InDecl`, `InSchema`, `ResolveIn` (IN-SPEC §5: required, defaults, unknown keys dropped) |
| `place.go`, `places.go` | `Place` parse (PLACE-SPEC), `ResolvePlace`, `LoadPlace`, `SplitPath`, `IsHeadless` |
| `containers.go` | `LoadContainersFromDir` (static containers) |
| `uploaded_file.go` | `UploadedFile`, arrives in args as `__file:<field>`: `Filename`, `ContentType`, `Size`, `Open()` (a reader; never copied into the heap) |
| `adapters/common` | Shared HTTP machinery: session-cookie crypto, Bearer, multipart (every file to a temp file, removed by net/http when the request ends; `MaxUploadBytes` keeps bytes in memory instead), request facts |
| `adapters/spa` | CTN over HTTP (`/{name}.ctn`, `/places{path}.spec`), `APIPrefix`, `SessionTTL`, `MaxUploadBytes`; `composed.go` handles POST + `_return` |
| `adapters/web` | HTML site adapter: page wrap, skins, PRG, `.htmx`, suffix zoo |
| `adapters/cli` | `Dispatch(c, args, out, err)`: argv -> `Ctn` -> stdout; exit 0 / 1 (`CTN: error`) / 2 (usage) |
| `renderers/html` | Place -> HTML via acts (`act_*.go`) and Mustache skins (`skin_loader.go`) |
| `renderers/raw` | CTN passthrough as `text/plain` (re-labelled `text/ctn` by spa) |
| `renderers/source` | `.place` file text verbatim |
| `renderers/placespec` | A resolved place as a `CTN: place` structure block |
| `renderers/fb` | CTN -> PNG. `fb.go` generic renderer + per-type dispatch; `screen.go` the `screen-systems` drawing (**instance-specific**, see 6); `testdata/*.sha256` pixel hashes |
| `cmd/ctnr`, `cmd/ctnrd` | Demo CLI and HTTP daemon; `wire.go` in each is **generated** |
| `cmd/wire-gen` | Generates `cmd/*/wire.go` from `modules/**` (`go generate ./...`, or `./build`) |
| `modules/demo`, `modules/pages` | Demo mods (hello, compose, feed, now, redirect, ...) |
| `places/`, `skin/`, `containers/` | Demo content for `ctnr`/`ctnrd` |
| `*_test.go`, `conformance_test.go` | Unit tests; conformance = CTN-SPEC §6 edge cases |
| `docs/` | STALE 4.2.1 canon copies |

## 3. Request / data lifecycle

```
HTTP  ─▶ adapter (spa | web) ─▶ common: session + request facts + multipart ─▶ args map
CLI   ─▶ adapter (cli) ─▶ key=value args
                                   │
                         Core.Ctn(id, args)
                           ├─ mod?  ResolveIn (only if registered with a schema) ─▶ mod(c, args) ─▶ CTN
                           └─ else static container, else stem fallback, else CTN: error
                                   │
                         renderer: raw (verbatim) | html (acts + skins) | placespec | fb (PNG) | source
```

- `Core` has no HTTP, files, or sessions; adapters own those. Mods may call
  `c.Ctn` (sub-dispatch).
- `fb.Renderer.RenderPlace(c, place, parts, args)`: for each region container
  it calls `c.Ctn`, parses the blocks, and routes each by `Block.Type` in
  `dispatchBlock` to a drawing function.
  (refactor phase 2, planned: per-type skins registered by the instance, `fb` keeps only the generic fallback.)

## 4. Conventions

- **`RegisterMod` vs `RegisterModWithSchema`** (WIRE-in-Go §7, in
  `~/sites/containerist/spec/implementations/WIRE-in-Go.md`):
  - `RegisterModWithSchema` filters args through `ResolveIn` (required ->
    `CTN: error code:400`, defaults applied, **unknown keys dropped**).
  - `RegisterMod` passes the **full merged map unfiltered**: session facts,
    `bearer`, query, POST and `__file:*` included. So: mutation endpoints and
    anything reading adapter-injected facts register with a schema; bare
    registration is for arg-less display mods.
  - A later registration of a name overwrites the earlier one and clears its schema.
- `Ctn` never returns a Go error; failure is a `CTN: error` block.
- Registration is explicit. No `init()` side effects, no directory scans for
  mods. (`wire-gen` generates the explicit list for the demo binaries.)
- Reserved request names dropped by `common.RequestFacts`: `q`, `trace`; the
  wire reserves `refresh` and `_return`.
- Block fields are `any`; readers type-assert. In `fb`, use `readStringField`
  / `readIntField` (`fb.go`) and `fieldSet` (`screen.go`).
- Go version in `go.mod` is 1.25; dependencies: mustache, go-qrcode, goldmark,
  x/image, yaml.v3. Add no others without asking.

## 5. Block schemas

The framework defines no block types of its own beyond `CTN: error`,
`CTN: place` and the act blocks (`redirect`, `flash`, `title`, `session`,
`content-type`; ACTS-SPEC). Instance block schemas live with their producer mod.

The one exception today: `screen-systems` (producer
`carter-on-ctn/modules/carter/screen-systems.go`) is documented in the
comment at the top of `renderers/fb/screen.go`. It is a **contract with the
carter instance**; keep the two in sync (a mismatch fails silently: the field
reads empty).
(refactor phase 2, planned: the schema comment moves next to the producer; a test asserts every emitted field is documented.)

## 6. Must not

From the spec (every phase):

- No logic in adapters. Parse -> `Core.Ctn` -> emit.
- **No instance names in containerist-go** (types, field names, floor ids,
  labels such as `screen-systems`, `os:nest`, `CARTRIDGE`).
- No new package-level mutable vars in mod packages.
- No visual change without K's approval; refactors are pixel-identical.
- No new dependencies: no DI container, no event bus, no reflection-based registry.
- carter-rich keeps working unchanged: `/screen/state` keys and `/api/*` stay stable.

Known violations, to be removed (not copied):

- `renderers/fb/screen.go` draws carter's `screen-systems` and is full of
  carter names. **Known violation, moving to carter in refactor phase 2.**
- `renderers/fb/fb.go` `dispatchBlock` also names carter block types
  (`cartridge-status`, `flash-message`, `screen-systems`, `wifi-status`,
  `wifi-list`, `retropie-systems`, `retropie-games`, `flash-form`) with their
  draw functions; `drawCartridgeStatus` also switches on carter's
  cartridge states `absent`, `present`, `retropie`, `busy`. And
  `renderers/fb/nest_test.go` tests the nest view. Same fate (phase 2).
- Do not edit `docs/*.md`; they are stale. Fix the canon in `~/sites/containerist`.

## 7. Named exceptions

- `renderers/fb/screen.go`, `fb.go` instance dispatch, `nest_test.go`: the
  violations above, tolerated until phase 2.
- Spec authority: this repo is a reference implementation, but the spec in the
  meta repo leads. Change spec first, then code (skill `ctn-evolve`).

## 8. How to run and test

```sh
go test ./...                      # whole framework (green at refactor-1 start)
go test ./renderers/fb/            # pixel hashes in renderers/fb/testdata/*.sha256
go test ./adapters/spa/ ./renderers/placespec/   # WIRE-SPEC conformance witness
./build                            # go generate (wire-gen) + build ./ctnr ./ctnrd
./ctnr hello name=alice
./ctnrd                            # http://localhost:8080/
```

- The fb tests write sample PNGs to a dir named by the `NEST_PNG` env var
  (see `renderers/fb/nest_test.go`); unset = no files.
- The binaries `/ctnr` and `/ctnrd` are git-ignored.
- Instances' tests are the other half of the guard: run `go test ./...` in
  `carter-on-ctn` and `nest-server` after any change here.
