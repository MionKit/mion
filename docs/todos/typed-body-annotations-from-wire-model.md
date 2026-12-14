---
type: chore
spec: guidelines
status: ready
created: 2026-12-12
---

# Typed function bodies: annotations from the wire model, printed by the type printer

## Intent

Generated functions stay one string holding both JS and TS, with TS-only spans marked (`tsAnn` / `tsAnnIf`,
`JsText` / `TsText` in `ts-go-runtypes/pkg/cachegen/typefunctions/tsmark.go`; about 94 `tsAnn` calls in 17 files).
Emitters keep building code by concatenating strings. What changes is where the type text comes from: today each
emitter writes it by hand, so a missing or wrong annotation only shows up in a scriptc build or a long fuzz soak.

From now on no emitter writes type text. Each annotation is asked for by type (a wire-model node, a type id or a
primitive) and printed by the shared type printer (`ts-go-runtypes/pkg/typeprint`):

- an interface, object, union, collection or any other composite type is printed as its declared name (`W_x`,
  `T_x`), narrowed where the position needs it (`W_x[number]`, an `Extract<...>` arm);
- a small atomic type (`number`, `string`, `boolean`, `bigint`, a literal, a short tuple of those or of names used
  for an intermediate value) is printed inline;
- a position whose type cannot be resolved is a Go error at generation time, never `any` or `unknown`.

## Scope (owner, 2026-12-14)

Minimal change to adapt to scriptc, not a rewrite of the emitters. Touch only the annotations that put a function on
scriptc's dynamic tier or write `any` / `unknown` in a typed body (the `?: any` / `unknown` fallbacks in
`tsannotate.go` and the emitters, starting with the Map decoder below), and make each print through the shared type
printer. Hand-written annotations that already build static-only stay as they are; replacing them family by family
is not part of this todo. No new options, errors or wire changes.

## Decisions (owner)

- The body annotations and the `W_`/`T_` declarations read the same wire model
  (`ts-go-runtypes/pkg/cachegen/typefunctions/wire_model.go`), so they agree by construction.
- The printed `W_` stays the contract; bodies refer to it by name. Inferring `W_` from bodies is ruled out (see
  evidence).
- Names for composite types, inline text for small atomic ones. Pick the cut-off by readability of the emitted code;
  list it in this spec.
- No intermediate AST in this todo. Moving emitters from strings to a node tree is separate work
  (`docs/todos/generated-code-ast.md`), not done during scriptc support.

## Why (evidence)

- The typed emit soak keeps finding annotation bugs: a helper hoisted with `v: unknown` while its root is `any`, a
  branded primitive member missing its cast, a helper reading a guarded optional member without `!`.
- The clone decoder for a `Map` with object values emits `me0?: any, e0?: number` on its context functions (the
  `?: any` fallback in `ts-go-runtypes/pkg/cachegen/tsannotate/tsannotate.go`), which sends 3 functions to the dynamic
  tier (SC6107) under `--strict --tier static-only`. Typed as `me0: W_<map>[number], e0: number` it builds
  static-only. Fix it here, with a strict build test.
- Experiment (2026-12-13, 3 types: flat object, nested Map/Set, discriminated union): replacing the printed `W_`
  with `ReturnType<typeof encoder>` fails to compile, because the typed bodies annotate their own locals with `W_`
  (TS2456, TS7023, SC0001). Reshaped bodies infer the exact `W_` for objects and Map/Set, but no body infers the
  union's merged wire shape, and plain arrays or `as const` widen or turn readonly. Build times did not differ.

## Direction

- Give the type printer an entry point that prints one type reference for a body position (name or inline, per the
  rules above). Emitters call it through the existing `tsAnn` marks; no emitter passes a literal type string.
- Replace only the fallback annotations named in Scope. Plain JS byte-identical (only TS spans change); typed output
  differences listed and explained.
- Remove the `?: any` / `unknown` fallbacks in `tsannotate.go` and the emitters; each becomes a resolved type or a Go
  error with a test.
- Builds on the wire-shape model (merged) and the capability profile.

## Architectural decisions

Every design decision (the printer entry point, the inline cut-off, anything left as written text and why) is sent
to the orchestrator as it is taken, for the owner, and recorded in this spec.

## Done when

- No `any` / `unknown` annotation in typed bodies; the Map decoder case builds `--strict --tier static-only`.
- Plain JS byte-identical; strict pins only go down; the typed emit soak passes.
- simplify-docs and simplify-comments passes, each its own commit.
