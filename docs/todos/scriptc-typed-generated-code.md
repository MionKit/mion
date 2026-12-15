---
type: feature
spec: guidelines
size: feature
status: ready
created: 2026-12-15
---

# scriptc: every node generates every type it needs

## Size

feature: one general typing contract, then per-kind work in parts, each part at most complex, its own PR and agent.

## Intent

The goal of the scriptc work is full support for `scriptc build --strict --tier static-only`. The generator must
emit every type scriptc needs, for every node kind: parameters, inlined functions in the body (`ctxFn*`), locals,
literals, dependency calls and returned values, plus exact wire types. No `any` and no `unknown` in generated code,
so nothing falls back to scriptc's dynamic tier (SC6107, SC6101).

Fix it with a general pattern, not issue by issue. Today every family has a typed path and a "loose" path, and a
node takes the loose path when the generator has no typed form for it. Each loose decision is a missing typed form
for some node kind. Close those per kind, then delete the loose path.

The only allowed exception is a real scriptc bug: an entry in the upstream bug reports list with a minimal repro and
the scriptc version. "Parked", "kept dynamic" or "by design" is not an exception.

## Where `any` / `unknown` enter today

Starting points on main (verify and complete in part 1):

- `tsmark.go` signature table: `sigValidate`, `sigErrors`, `sigToJson`, `sigFromJson` type the inner parameter
  `any`; the `loose` variants (`sigFromJson`, `sigEncoderLoose`, `sigDecoderLoose`, `sigJsonSchema`) return `any`
  and cast at the factory.
- `walker.go` `useLooseInner`: picks the loose body per family from node predicates (variadic tuple wires, unions
  without typed arms, `looseIndexSig`, compact object unions, registry-serialized classes, ...). Every predicate is
  a node kind with no typed form yet.
- `typed_wire.go` `emitTypedWireLooseFallback`; wire printers returning `"any"` (`json_wire_type.go`,
  `json_compact_wire_type.go`); `ctxFnLocalParamType` (`walker.go`); `paramType = "any"` in `json_composite.go` and
  `parse_path.go`; `module.go`; `parse_union_group.go`; `tsmark.go`.
- Per-node emitters writing `(v as any).x`, `u0: any` locals, untyped `{}` / `[]` literals and `v?: any` inlined
  functions (object unions, merged props, sub-wrapped props: see the evidence below).

## Parts

Each part: plan, build, PR, merge, before the next starts. A part ticks its line here with its PR number.

1. **Audit and contract.** List every place a type enters generated code, by position: outer parameter, inner
   parameter, inlined function parameter and return, local, literal, dependency call, cast, result. For each node
   kind, write down the types it must provide for every family: value `T`, wire `W` / `C`, and any view an emitter
   needs (for example an object union read as one object with every member's field optional, a Map's entries).
   Follow the existing pattern in `ts-go-runtypes/AGENTS.md`: one printer per output, one method per kind
   (`typeprint.Generator`, like the wire type printers). Emitters read every type from it, never print `any`
   themselves. The plan goes to the owner before building.
2. **Coverage test first.** A Go test over every node kind × every family that fails when generated code holds
   `any` or `unknown` (signature, inlined functions, locals, casts), like `TestWireTypeGens_PrintsOrRefusesEachKind`.
   It starts with a pinned list of today's gaps; each later part shrinks the list.
3. **Per-kind parts**, in the node order the wire types work used (atomic, arrays, objects, recursive, unions,
   others). Each part gives its kinds a typed form through the contract and removes their predicates from the loose
   path. Known gaps per kind are listed in the evidence below.
4. **Delete the loose path**: the `loose` signatures, `useLooseInner`, `emitTypedWireLooseFallback` and the `"any"`
   fallbacks. A node that still cannot be typed under `--target scriptc` fails the build with a marker naming the
   scriptc bug, never a silent `any`.

Typed inputs (validators and the restore entry taking `unknown` at the outer parameter) follow the same contract;
the typed-inputs todo settles how untrusted input keeps its structural checks.

## Evidence: known gaps

Measured in the strict `--target scriptc` output of the wire types suites; use as the per-kind checklist.

- Undiscriminated object unions (`{r: number; at: Date} | {side: number; at: Date}`) and compact object unions:
  clone and compact encoders, decoders, member guards and merged-prop restores take `v: any`. A typed form needs no
  per-member validate: the encoder reads the union as one object with every member's fields optional and returns the
  merged wire type; the decoder takes that wire type and returns the union.
- Sub-wrapped union props and merged props that sub-wrap (`{v: string} | {v: Date}`): `typedObjectArms` excludes
  `NeedsSubWrap`.
- Formatted objects (`TF.FormattedObject`): the decoder through the brand runs dynamic.
- Index signature next to a Date prop, recursive prop holding undefined in a union, recursive index signature and
  recursive array validators, discriminated object union and object-or-null compact forms, Map keyed by a union
  (`e0?: any`), `patternProperties` objects (their `T` and `W` print no index signature), remove unknown keys of a
  mixed index signature object.
- The empty object type `{}`: scriptc 0.5.1 flags a typed `const o: W = {}` where `W` includes `{}`. Confirm with
  scriptc whether it is a bug; if by design, the contract gives `{}` a fixed type.

## Direction

The implementer plans each part. Measure first: build rows alone with `--strict --tier static-only` and list every
SC6107 / SC6101 with its generated function (`scriptc coverage --explain-dynamic`). Typing changes annotations and
casts only: the JS behaviour, the wire and the errors stay the same on Node. Check `scriptc_workarounds.json` before
choosing a typed form and reuse an existing workaround. Strict pins in `scripts/core/scriptc-suites.mjs` go down
with each part to the measured value.

## Docs

The native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), existing sections
"Native Fast Path" and "Compiler Limits": remove each limit as its part lands.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The coverage test passes with an empty gap list, or only gaps naming a listed scriptc bug with a repro.
- No `loose` signature, `useLooseInner` or `"any"` fallback left in the generator.
- The strict pins of the wire types suites are back down to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
