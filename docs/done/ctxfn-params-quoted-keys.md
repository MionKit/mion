---
type: fix
spec: guidelines
size: medium
final-size: medium
status: done
created: 2026-12-20
---

# Hoisted helper functions take a quoted key as a parameter

## Size

One concern in one area (the Go code generator), but the proof spans every family that hoists helpers.
Final: as sized.

## Intent

A property key in quotes must never change the generated code beyond the key itself. Today a key like `'q-i0'`
can make a validator, JSON encoder or unknown-keys function throw `ReferenceError: i0 is not defined` at runtime.

## Context

- When a generated function needs a block of statements where an expression goes, the generator moves the block
  into a helper function ("ctx fn") and calls it. The helper's parameters are the emitter's own arguments plus any
  loop variable (`i0`, `e0`, `k0`, ...) the block needs from the outside.
- Those loop variables are found by scanning the value's access expression as text (`v.a[i0]`, `v['q-i0']`). The
  scan skips names after a `.`, but reads the inside of a quoted key as code. A gate keeps only names the walk
  handed out earlier, which does not help: the name was handed out, just for a loop that has already closed.
- Repro (Go walker, validate): `{a: string[], 'q-i0': Map<string, string>}` gives
  `return (… && ctxFn0(v) && ctxFn1(v,i0))`. `i0` exists only inside `ctxFn0`'s loop, so the root throws.
  Right: `ctxFn1(v)`.
- Families hit, found by trying several key names, first-property shapes and second-property shapes per family:
  validate (plain, `checkUnknowns`, `checkUnionUnknowns`), the JSON clone encoder, the compact encoder, and the
  three unknown-keys families. Validation errors, keyed JSON, the decoders and parse did not show it with those
  shapes. Parse runs the same scan, but only on the dynamic parts of a path: quoted keys are already split out.
- The comment on the scan says a quoted key "can surface as a false candidate" and calls it harmless. It is not:
  the extra name is passed at the call site, where it may not exist.
- The structural fix (each helper takes its parameters from accessor nodes that carry their path) is planned in
  the generated-code-tree work, phase B. It needs the node tree first, which is not there yet. So this fix keeps a
  scan, but a real one: string literals must be skipped, ideally by the TypeScript scanner the Go side already
  links, not a hand-written byte loop.
- Coordinator's rules for this fix: prove the bug first with a failing test per affected family; no regex or text
  search over generated code where the structure gives the answer; if a text scan stays, it skips string literal
  and quoted key contents and the PR says why; output stays byte for byte the same except for types with such keys,
  checked with `pnpm miondevx core output-compare` against main.

## Direction

- Make the free-name scan skip string literal contents. The implementer plans the details.
- Pin it with a family-agnostic test: renaming a quoted key (`'q-i0'` → `'q-zz'`) changes nothing in any family's
  output except the key text. Run it over every family, a few shapes and the loop-variable names each family uses.
- Add a runtime test in run-types that builds the affected functions for such a type and runs them.
- Fix the scan's comment: an extra name is not harmless.

## Limits

- The scan stays a scan until the generated-code-tree work gives accessors their own nodes.

## Docs

None, because no documented behavior changes: the functions now work for keys they crashed on.

## Done when

- A Go test and a run-types test fail on main and pass with the fix, covering every affected family.
- `pnpm miondevx core output-compare` against main says `SAME`.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan: scanner-based free-name scan (approved 2026-12-20)

- The free-name scan tokenizes the accessor with the TypeScript scanner the Go side already links: only identifier
  tokens not right after `.` or `?.` count, so string and template literals are skipped by the lexer itself.
- Its comment loses the claim that a false candidate is harmless.
- Go test: renaming a quoted key (`'q-<local>'` to `'q-zz'`) changes nothing but the key text, for every family,
  several shapes and each family's local names, plain and typed output. Fails on main for the eight hit families.
  Both outputs are compared token by token with the same scanner: only string literals may differ, and only by the
  key. A direct walker test pins `v['q-i0']` with `i0` allocated.
- run-types `features/` test: validate (3 key modes), JSON encoder (clone + compact) and removeUnknownKeys
  (3 sharedValues modes) built for such types and run. Listed for the scriptc suites. It needs inline shapes:
  a named `Map` or `Record` is its own entry and never hoists, so the repro type above does not throw in a real
  build; `{a: string[]; 'q-i0': bigint[]}` (validate) and `{a: string[]; 'q-k0': {[key: string]: {x: bigint}}}`
  (encoders, unknown keys) do.
- The structural fix (params from accessor values) comes with part 5b1 of the generated-code-tree work; both tests
  must stay green through it.
