---
type: chore
spec: guidelines
status: ready
created: 2026-12-12
---

# Typed code builder for generated function bodies

## Intent

Generated functions are written as one string holding both the JS and the TypeScript, with TS-only spans marked by
a control character (`tsAnn` / `tsAnnIf`, `JsText` / `TsText` in
`ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`; about 94 `tsAnn` calls in 17 files). Every emitter must
remember every annotation, and a missing or wrong one only shows up in a scriptc build or a long fuzz soak.

Replace that with a small typed code builder: emitters build function bodies from typed parts (params with types,
locals, casts, calls, returns, loops, property reads) and one renderer prints JS or TS. The same kind of change as
the type printer refactor (one TS type generator per output), applied to function bodies.

## Why (evidence)

- The typed emit soak keeps finding annotation bugs: a helper hoisted with `v: unknown` while its root is `any`, a
  branded primitive member missing its cast, a helper reading a guarded optional member without `!`.
- Plain JS staying byte-identical is checked after the fact by diffing outputs; with one renderer it would hold by
  construction.
- Large emitter files (`validate.go`, `module.go`, `typed_wire.go`, `walker.go`, `json_prepare_clone.go` each about
  1,100 to 1,400 lines) mix control flow, string building and type text.

## Direction

- Study the current emitters and the type printer (`ts-go-runtypes/pkg/typeprint`) first. Propose the builder's
  smallest useful surface (expressions vs statements, how a type reference is held, how hoisted helpers and deps are
  named) and one pilot emitter family to migrate end to end. Send the proposal before building.
- Missing type information becomes a Go-side error at generation time (or an explicit, named loose type), never a
  silent untyped TS output.
- Migrate family by family after the pilot. Plain JS byte-identical on the full suites after each; typed output
  differences listed and explained.
- Builds on the wire-shape model and the capability profile todos; start after both have landed.

## Architectural decisions

Every design decision (builder surface, renderer, migration order, what is left on string emission and why) is sent
to the orchestrator as it is taken, for the owner, and recorded in this spec.

## Done when

- The pilot family and then every emitter family use the builder; `tsAnn` string marks are gone or left only where
  this spec lists why.
- Plain JS byte-identical; strict pins only go down; the typed emit soak passes.
- simplify-docs and simplify-comments passes, each its own commit.
