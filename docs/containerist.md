> **STALE copy (4.2.1).** The canon lives in the meta repo `containerist/docs` and `containerist/spec` (5.x). Read those.

# Containerist — Operator briefing

containerist_version: 4.2.1
document_version: 2.1

*Task-time reference for building and maintaining Containerist-based sites. Wire-format specs (`CTN-SPEC.md`, `IN-SPEC.md`, `STACK-SPEC.md`) and per-language implementation notes (`CTN-in-Go.md`, `IN-in-Go.md`, `STACK-in-Go.md`) live in this `docs/` folder. Framework-level docs referenced below — `mission.md`, `briefing-detailed.md`, `FEDERATION-SPEC.md`, `compared-to.md` — live in the [Containerist meta repository](https://github.com/containerist/containerist).*

---

## What it is

Containerist is a modular web framework. Sites are stacks of named containers; mods produce typed CTN blocks; skins render them. No database, no build step, no component trees, no Composer. Pillars 1–4 are language-independent (spec); pillars 5–8 are per-implementation. Current implementations: PHP (mature), TS (peer), Go (in progress).

## File layout

| Path | Contents |
| --- | --- |
| `stacks/*.txt` | Stack files (URL → list of containers) |
| `modules/<ns>/*.<type>.php` | Mods (typed functions emitting CTN/HTML/etc.) |
| `containers/*.txt` | Static containers (plain CTN blocks) |
| `skin/<type>.{html,css}` | Skin pair per CTN type |
| `lib/` | Third-party libs (Parsedown, Spyc, Mustache) |
| `stackers/web/` | Web Stacker (`index.php`, `WebStacker.php`, `Request.php`) |
| `stackers/cli/` | CLI Stacker (`ctnr`, `cli.php`) |

## Pillars (architectural invariants)

Boundaries for task-time work. Full rationale in `briefing-detailed.md`.

**Format (spec-level, language-independent)**

1. **CTN block** — `CTN: type` + YAML frontmatter + `---` + optional body. Plain text without a `CTN:` header is an implicit `standard` block.
2. **Pages = flat stacks** — `stacks/*.txt` lists containers, one per line; no nesting, no conditionals, no computed inclusion. Stack files are data, not code.
3. **Output = flat typed blocks** — each block type renders via its `skin/<type>.{html,css}` pair. No component trees, no recursion, no layout engine.
4. **URL = stack variable scope** — priority-sorted wildcard match; `@args` frontmatter binds URL parts to named inputs.

**Processing (runtime-level, per-implementation)**

5. **Mod = typed modifier** — declared `@in` inputs; filename declares output type (`.ctn.php`, `.html.php`, etc.).
6. **Uniform invocation** — same mod runs from HTTP (`/mod.ctn`), CLI (`./ctnr mod`), in-process (`$C->mod('mod', $args)`). Same args, same output.
7. **Containers are namespace-flat** — mod and static file share one namespace; dispatcher resolves mod-first, static fallback.
8. **Core is realm-free** — Core has no `$_GET` / `$_POST` / `header()`. Stackers are the only realm-aware layer.

## Vocabulary

- **CTN block** — fundamental content unit. Typed, parseable, composable.
- **Container** — source of CTN blocks. Either a mod or a static file.
- **Mod** — short for *modifier*. PHP file at `modules/**/*.<type>.php`. Emits CTN via `print`/`echo`; return values are ignored.
- **Stack** — flat list of containers composing a page. File at `stacks/*.txt`. Matched by URL parts via priority-sorted wildcard (`foo--bar` > `foo--*` > `*--bar` > `*--*`).
- **Skin** — web Stacker's render layer. One `.html` + one `.css` per CTN type.
- **Core** — CTN-producing subsystem. Registers/executes mods, parses CTN, resolves container names. Realm-free. Proper noun (capital C).
- **Stacker** — realm adapter: web (`index.php`), CLI (`ctnr`), MCP, etc. Talks to Core only via `$C->mod()` / `$C->ctn()`.
- **`@in`** — mod input contract, declared as line-2 comment: `// @in: name1 (required), name2 (default: 10), name3 (optional)`.
- **`@args`** — stack frontmatter binding URL parts to named args: `@args: note_id = {{2}}`. Per-line args extend the grammar per-invocation.

## Stack syntax

Stack body is a list of container refs, one per line:

```
CTN: stack
@args: id = {{2}}
---
page-header
note-detail?id={{id}}
htmx: related-notes?id={{id}}
page-footer
```

- Each body line: `<container-name>` optionally followed by `?key=value&key2=value2`.
- `@args` frontmatter binds URL numeric parts (`{{N}}`) or literals to named args.
- `htmx: <name>` prefix emits an HTMX placeholder block; content loads client-side after page paint.

Full grammar: `STACK-SPEC.md`.

## CTN block

```
CTN: article
title: "Hello"
published: 2026-04-20
---
Some Markdown prose.
```

- **Structured data → fields** (YAML frontmatter). Consumers read programmatically.
- **Prose → body** (text below `---`). Skinner renders.
- Anti-pattern: emitting structured data as body text forces every consumer to re-parse. If you find yourself writing a second parser for a body, move the content into fields.

Full grammar: `CTN-SPEC.md`.

## Skin pair

One `skin/<type>.html` + one `skin/<type>.css` per CTN block type. Template engine is Mustache: `{{field}}` (HTML-escaped), `{{{body}}}` (raw). No slots, no layouts, no component composition. New block type = new skin pair.

## URL suffix dispatch

| Suffix | Returns |
| --- | --- |
| *(none)* or `.html` | Full skinned HTML page |
| `.ctn` / `.raw` | Raw mod or container text, `text/plain` |
| `.stack` | Raw stack-file source, `text/plain` |
| `.stackctn` | Combined pre-skin CTN, `text/plain` |
| `.htmx` | Single mod → skinner → HTML fragment (no page wrap) |
| `.trace` | Structured dispatch debug dump (requires `TRACE_ENABLED=true` or `?trace=1`) |

## Arg lifecycle

When a mod is invoked through the Web Stacker, `$args` is assembled in this precedence (later wins on key collision):

1. **URL numeric parts** — `{{1}}`, `{{2}}`, … from the path after suffix strip.
2. **Stack `@args`** — named bindings from numeric parts or literals.
3. **Stack per-line args** — per-invocation overrides on an individual container ref.
4. **Query string** — every `$_GET` key except `q` (Apache rewrite key) and `trace`.
5. **POST body** — every `$_POST` key (write-surface mods).

The dict is then schema-checked against the mod's `@in`:

- Required inputs → throw `InvalidArgumentException` if missing (HTTP 400 at web).
- Optional inputs with `default:` → filled if absent.
- Undeclared keys → not extracted into the mod's scope.

Each schema-matched key becomes a local via `extract()`. `$C` (the Core instance) is additionally in scope.

CLI (`./ctnr <mod> key=val`) and in-process (`$C->mod('<mod>', $args)`) skip steps 1–2 and pass args directly to the schema-check.

## Writing a mod

Six things, in order.

1. **Filename = type declaration.** `<name>.ctn.php` for CTN (composable default); `<name>.html.php` for terminal HTML; `<name>.<other>.php` for other typed outputs.
2. **Declare `@in` on line 2** (after `<?php`): `// @in: name1 (required), name2 (default: 10), name3 (optional)`. Undeclared args don't reach scope. `$C` is additionally in scope without declaration.
3. **Emit with `print`/`echo`**; never `return $value`. Top-level `return <expr>;` is silently discarded — the one drift that fails quietly. Use bare `return;` for early exit.
4. **No realm globals.** `$_GET`, `$_POST`, `$_SERVER`, `$_SESSION`, `$_COOKIE`, `$_REQUEST`, `$_FILES`, `STDIN` — banned inside a mod.
5. **Explicit `$C->mod(...)` / `$C->ctn(...)`** — never `$C->foo(...)`. Core has no `__call`.
6. **New CTN type → new skin pair.** Add `skin/<type>.html` + `skin/<type>.css`. One type = one pair = one render path.

## Public Core API

A running mod has `$C` (the `Containerist` instance) in scope.

**Methods**
- `$C->mod($name, $args)` — invoke a mod by name.
- `$C->ctn($id, $args)` — resolve name. Order: mod → exact container id → bare-stem fallback (when `$id` has no slash and exactly one registered container has that stem). Ambiguous stems raise a loud error.
- `$C->mod_exists($name)`, `$C->mod_path($name)`, `$C->is_container_mod($name)`, `$C->mod_output_type($name)`.
- `$C->parse_ctn($string)` — parse CTN text into blocks.

**Properties (read-only)**
- `$C->mods` (name → filepath), `$C->container_mods` (subset of `.ctn.php`), `$C->mod_types` (name → output type), `$C->containers` (path-relative id → filepath), `$C->container_stems` (bare stem → [full id, …]).

## Review criteria (ask before every change)

Five questions. Operationalize the four simplicities (see `mission.md`) as a per-change alignment check. Apply to every mod written, every stack edited, every skin tweaked — not just framework edits. Like unit tests at the architectural-alignment level. If one fails without a named reason, the change is drift, not improvement. Reject.

1. **Does this make a part more complex?** One mod, one concern. A 400-line mod doing five things fails.
2. **Does this make an interface less uniform?** `@in` declarations, `CTN: type` naming, `$C->mod()` / `$C->ctn()` call shape — same patterns everywhere. Novel syntax fails.
3. **Does this require a specific realm to test?** Default is realm-agnostic. If a mod can only be exercised from HTTP (or only from CLI), it's realm-locked. Realm-independence is pillar 6 in action.
4. **Does this require changing more than one file to adjust one behavior?** Stack file binds args; mod consumes them; skin renders; one behavior = ideally one file. Spreading logic across three files to tweak one thing fails.
5. **Does this degrade the experience on a constrained device?** Old PowerBook G4, slow network, limited JS. Server-render first; no fat client. Reaching for React/Alpine reflexively fails. The G4 test is a drift vaccine, not nostalgia.

## What not to do

Category bans. Complement the review criteria above (criteria ask the general drift questions; bans name specific patterns). Violating requires a named exception.

1. **No middleware, hooks, filters, event buses.** A mod is called, produces output, stops.
2. **No shared mutable state between mods.** No `$C` mutation, no globals, no carryover.
3. **No realm globals in mods.** Stackers populate `@in`; mods consume inputs only.
4. **No nested CTN blocks.** Blocks are siblings in a flat list.
5. **No explicit `CTN: standard` header on static containers.** Implicit default is the feature.
6. **No component trees, slots, layout engines.** One type = one skin pair.
7. **No Composer, PSR-4, service locators, DI containers, ORMs.**
8. **No abstract base mods or mod-interface hierarchies.** Mods are plain PHP files.
9. **No mod modulates another mod.** A mod may *source* (call) another mod, never *observe* or *override* it.
10. **No mod knows its caller, placement, or realm.** It takes `@in`, returns typed output. Period.
11. **No side effects outside `@in` / output contract.** If a mod's job is a side effect, its CTN output MUST describe what happened. Silent state changes are forbidden.
12. **No `__call` / magic dispatch on Core.** Always `$C->mod('foo', ...)` or `$C->ctn('foo', ...)` explicitly.

## Further reading

- **`mission.md`** — why Containerist exists (origin, principles, imperatives).
- **`briefing-detailed.md`** — full pillar rationale, anti-patterns, drift warnings, worked examples.
- **`CTN-SPEC.md`** — CTN block wire format (authoritative).
- **`IN-SPEC.md`** — `@in` contract grammar.
- **`STACK-SPEC.md`** — stack-file grammar (`@args`, wildcards, per-line args).
- **`FEDERATION-SPEC.md`** — cross-origin container fetch.
- **`compared-to.md`** — how Containerist differs from Astro, Next.js, Laravel, EmDash, 11ty, etc.
- **Per-module `modules/<ns>/README.md`** (when present) — module-local conventions.
