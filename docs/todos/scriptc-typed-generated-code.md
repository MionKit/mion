---
type: feature
spec: guidelines
size: feature
status: ready
created: 2026-12-15
---

# scriptc: every generated function fully typed

## Size

feature: several independent emitter families, each part at most complex, its own PR and agent.

## Intent

The goal of the scriptc work is full support for `scriptc build --strict --tier static-only`. The generator must
emit every type scriptc needs: typed parameters, typed bodies, typed locals, typed return types and exact wire types.
No `any` and no `unknown` in generated code, so nothing falls back to scriptc's dynamic tier (SC6107, SC6101).

The only allowed exception is a real scriptc bug: an entry in the upstream bug reports list with a minimal repro and
the scriptc version. "Parked", "kept dynamic" or "by design" is not an exception. When a typed form looks hard, the
answer is still to type it: give the function a fixed input and output shape scriptc can compile.

Earlier typing work listed the gaps below as kept limits, and later work reused those untyped emitters. This todo
types them.

## Parts

Each part: plan, build, PR, merge, before the next starts. Order follows the node order used by the wire types work.
A part ticks its line here with the PR number when it merges.

1. **Undiscriminated object unions** (`{r: number; at: Date} | {side: number; at: Date}`): clone and compact
   encoders, decoders, member guards and merged-prop restores take `v: any` today. Direction: the encoder takes the
   union read as one object with every member's fields optional and returns the merged wire type, which already
   exists; the decoder takes that wire type (typed parse already produces it) and returns the union. No per-member
   validate pass, no wire change. This resumes the typing that was parked when the union wire changed to "an index
   only where wires collide".
2. **Compact object unions**: the same shape in compact form.
3. **Sub-wrapped union props and merged props that sub-wrap** (`{v: string} | {v: Date}`): `typedObjectArms`
   excludes `NeedsSubWrap` today, so these decode untyped.
4. **Formatted objects** (`TF.FormattedObject`): the decoder is untyped because a typed result through the brand ran
   dynamic. Type the brand path, or show the scriptc bug with a repro.
5. **The remaining generator fallbacks**, measured in the strict `--target scriptc` output of the wire types suites:
   - index signature next to a Date prop (`{id: Date; [key: string]: Date | number}`): clone and compact encoders
     and restores;
   - recursive prop holding undefined in a union (`{n: number; next: MaybeNode | undefined}`): compact encoder and
     restore of the type and its inner union;
   - recursive index signature (`{[key: string]: Dict | string}`) and recursive array (`(number | NestedList)[]`):
     validators;
   - discriminated object union and object or null (`{a: bigint} | null`): compact encoder and restore;
   - Map keyed by a union (`Map<string | undefined, number>`): the key entry (`e0?: any`);
   - `patternProperties` objects: JSON, parse and unknown-keys functions (their `T` and `W` print no index
     signature, so a keyed write never type checks: print one);
   - remove unknown keys of a mixed index signature object (the untyped copy).
6. **The empty object type `{}`**: scriptc flags a typed `const o: W = {}` where `W` includes `{}` (scriptc 0.5.1).
   Confirm with scriptc first. If it is by design, the generator emits a fixed type for it.

Typed inputs (validators and the restore entry taking `unknown`) are the separate typed-inputs todo: same rule.

## Direction

The implementer plans each part. For every part:

- Measure first: build the part's rows alone with `--strict --tier static-only` and list every SC6107 / SC6101
  with its generated function (`scriptc coverage --explain-dynamic`).
- Follow the existing typed emitters and the visitor rule in `ts-go-runtypes/AGENTS.md`. Typed JS output stays the
  same on Node: typing changes annotations and casts, never the wire or the errors.
- Check the scriptc bugs in `scriptc_workarounds.json` before choosing a typed form; reuse an existing workaround.
- A form scriptc truly cannot compile goes to the upstream bug reports list with a repro, and the part names it.
- Strict pins in `scripts/core/scriptc-suites.mjs` go down with each part to the measured value.

## Docs

The native scriptc page (`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`), existing sections
"Native Fast Path" and "Compiler Limits": remove each limit as its part lands.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Every part merged, or blocked only by a listed scriptc bug with a repro.
- The strict output of the wire types suites has no generated function taking `any` or `unknown`.
- The wireTypesUnions and wireTypesClasses strict pins are back down to the measured value.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
