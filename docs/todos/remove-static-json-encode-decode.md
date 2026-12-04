---
type: chore
spec: guidelines
status: ready
created: 2026-12-04
---

# Remove the static-only JSON encode / decode generator

## Intent

Static builds (`emitMode: 'static'`) got their own JSON encode / decode generator beside the normal one. That was
the wrong direction: a static build must run the same logic as every other build and only add types, the way
validation already works. A second copy drifts (the static suites found bugs only in it) and doubles the code to
maintain. Remove it, and everything that exists only to serve it, so the codebase is back to one encode / decode
generator. How static builds get typed encode / decode is re-planned later, from that clean base.

After this, a static build supports validation only; it refuses the JSON encode / decode families like it already
refuses the mutate and compact strategies.

## Direction

Remove, leaving no trace (AGENTS rule):

- `ts-go-runtypes/pkg/cachegen/typefunctions/json_prepare_static.go`, `json_restore_static.go`,
  `json_composite_static.go`, and the static switches that call them (`emitStaticPrepare` in
  `json_prepare_clone.go`, `emitStaticRestore` in `json_restore_clone.go`, `collectStaticCompositeEntry` in
  `json_composite.go`).
- Code that only these emitters use: static parts of the wire type printer (`wire_type.go`: envelopes, params
  roots, the `WP_` parse form, `TP_` params types), the static params-object emitters, the static thrown errors
  slot encode path, the read-side parse-type pieces of the untyped opt-in, entry and type module code in
  `pkg/compiler/entrymodules/` and `pkg/compiler/resolver/` (`static_types.go`, `typemodules.go`, `render.go`,
  `static_sites.go`) that only exists for them. The implementer traces every caller: what validation also uses
  stays.
- Static diagnostics, catalog entries and examples that only these emitters raise.
- Tests of the removed code: Go tests, `packages/devtools/test/static-emit.test.ts` encode / decode cases, the
  encode / decode cases of `packages/devtools/test/static-emit-scriptc.test.ts`, the typed emit fuzz static
  document rules (SE5 / SE6 in `packages/run-types/test/fuzz/type/typedEmitStatic.ts`) and the `tupleWire`
  helper, the static suites' encode / decode checks.

Keep:

- Static validation (validate, validation errors) and its tests, the static suites' validate checks.
- Normal-build readers that accept the object forms (`{i, v}` unions, `{k, v}` map entries, params as an object):
  the union wire format work builds on them.
- Static refusal checks that validation still needs.

Add:

- The JSON encode / decode families in the static refusal table (`static_sig.go`), with a clear diagnostic: a
  static build does not write JSON encode / decode functions yet. Test it.
- If the static output hardening branch is merged first, remove its encode / decode parts too; if not, that
  branch rebases onto this.

All tests not tied to scriptc pass. The opt-in scriptc tests keep only what still applies (validation).

## Docs

`container/website/content/02.runtypes/01.introduction/04.configuration.md`, existing sections "Static Output",
"Static Output on the Wire" and "Static Output Errors": static builds write validation only; the wire section and
the removed error codes go. The diagnostics catalog is regenerated.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- No static-only JSON encode / decode code, types, diagnostics, tests or docs remain.
- A static build that asks for JSON encode / decode gets the refusal diagnostic (test).
- Static validation still builds and passes its tests.
- `pnpm test` and `pnpm run lint` green (scriptc opt-in tests aside).
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: remove the static JSON generator (approved 2026-12-04)

- Delete `json_prepare_static.go`, `json_restore_static.go`, `json_composite_static.go` and their three switches.
  Move the helpers `validate.go` reads (`staticWireClass`, `staticDataTest`, `staticInstanceClasses`, `staticPath`)
  unchanged into `static_union.go`.
- Wire printer: drop its static mode (params object, `{i, v}` envelopes, `{k, v}` pairs, mion classes, declared
  order, `readonly`), the envelope payload facts and the reason codes. `WP_` again leaves out an untyped type, in
  every build. Static builds write no wire modules.
- One new code, `static-json-unsupported`, on every JSON encode / decode family; the four old JSON codes
  (`static-data-no-wire`, `static-json-prepare-strategy`, `static-json-restore-strategy`,
  `static-json-prepare-class-serializer`) go.
- Keep (validation uses them): `TP_<id>` route params and the params twin, the static data findings,
  `static-data-union-overlap`, mion classes in type modules, `static-marker-circular-guard`,
  `static-unknown-keys-strict`.
- Docs: configuration page static sections, architecture notes, regenerated catalog.

## Decisions taken while building it (approved by the orchestrator)

- Route and middleware slots: a static build drops their JSON families with no module, no row and no error
  (`staticRouteFamilies` in `static_sites.go`); a slot that asks for JSON only gets no row. An explicit
  `create*Json*` call stays refused with `static-json-unsupported`. Static route slots get validation only for now.
- A noop JSON entry is refused too. A JSON composite writes a throwing stub and reports nothing: its primitive's
  refused entry reports the site once.
- `static-json-unsupported` is a graph scope code with a nested example.
- Disk cache format bumped to 27: a v26 static entry would replay a JSON function or a code nothing registers.
- The wire printer's payload facts (`PayloadArm`, `KeyPayload`) went with the static mode. The `WP_` untyped revert
  also restores the pre-opt-in wire type tests and the fuzz `untyped` no-parse-form mark.
- Dead code found on the way, removed: `EmitContext.GetContextItem`, `orderedItems.get`, `isBranded`.
- `tsconfig.static.json` excludes rebuilt from the real refusals of a static build; the JSON tests now give
  `a JSON encode / decode function` as their reason.
- The opt-in scriptc test keeps validation only: case values validated in both call shapes, and route params
  validated as an object keyed by position. The thrown errors slot and the fast parse checks went (JSON only).
