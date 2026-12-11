---
type: fix
spec: guidelines
status: ready
created: 2026-12-11
---

# scriptc: no `any` / `unknown` boxing in generated code, tests or benchmarks

## Intent

Under `mion compile --target scriptc`, the generated code must stay statically typed end to end, so a
`scriptc build --strict --tier static-only` build runs with no dynamic fallback (no boxing). The typed fast path
work stopped short of that: only the entry function of a type is typed, and the tests and benchmarks still widen
values to `any` / `unknown`. The benchmark numbers show it: flat types run at Node speed under scriptc, nested ones
are 3x to 10x slower, and parse is about 10x slower than Node.

Gaps found (head `3083fd2` of the typed fast path PR):

- Dependency calls between types are fetched loose: in the generated bench code about 150 `utl.getRT<(v: unknown) => …>`
  or `getRT<(v: any, ...rest: any[]) => …>` lookups against about 20 typed ones. Each nested call (object property,
  array item, Map / Set member) boxes its value.
- Inner functions still fall back to `any` / `unknown` in several cases: unprintable wire types (no `w/` module, e.g.
  a type holding a `Set`), unions, index signatures, rest tuples, unsafe optional names, fixedTuples root tuples,
  branded primitives, and the `// scriptc-allow SC6101 SC6107` suppressions that go with them.
- Parse starts from `unknown`: JSON parse / wire decode takes `(v: unknown)` and narrows dynamically.
- Benchmarks: only the serialization REALWORLD shard builds with `--strict --tier static-only`; typed-validation,
  parse and the other serialization groups use a plain `scriptc build`, and non-REALWORLD cases are cast to
  `<unknown, unknown>` / `as any`. `--target scriptc` is passed only when every shard of a suite is strict, so never.
- Tests: scriptc suites still cast through `as unknown as T` / `as any` (e.g. the fixedTuples null placeholder test
  calls its encoder through `(v: any)`), and many suites run without `--strict --tier static-only`.

## Direction

The implementer plans the details. Rough direction:

- Typed dependency calls: with `--target scriptc`, emit each dep lookup with the dep's own typed signature
  (`(v: T_<id>) => …`, `(v: W_<id>) => T_<id>` for the wire side) instead of `unknown` / `any`.
- Close each loose fallback above with a typed emit, or prove it cannot be typed and make it a compile error under
  `--target scriptc` (never a silent `any`).
- Typed parse: decide how a parse can start typed. E.g. a typed wire decoder from string straight to `T` (no
  intermediate `unknown` value), or a scriptc-native JSON reader keyed on the wire type. Keep an untyped entry only
  where the input really is unknown, and keep it out of the hot path.
- Benchmarks (`scripts/website/bench-data/scriptc-bench.mjs`, `container/benchmarks/scriptc/harness.ts`): build every
  scriptc shard with `--target scriptc` + `--strict --tier static-only`, typed fixtures, no `as any` / `<unknown>`.
- Tests (`scripts/core/scriptc-suites.mjs`): move the suites to the strict build; a test that needs bad input
  passes it through one documented helper, not ad hoc casts.
- The strict build is the gate: any boxing left fails the build, so regressions cannot slip back in.

## Docs

The scriptc page under `container/website/content/` (existing section on the typed fast path / strict build):
update what runs statically, and the benchmark charts once re-measured.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- Generated code under `--target scriptc` has no `any` / `unknown` parameter, dep signature or result in typed
  paths, and no `scriptc-allow SC6101 SC6107` suppression.
- Every scriptc test suite and benchmark shard builds with `--strict --tier static-only`, with no `as any` /
  `as unknown as` casts in fixtures or harness.
- Re-run serialization, parse and typed-validation benchmarks: nested types no longer 3x+ slower than flat ones
  relative to Node; numbers reported in the PR.
- CI green, typed-emit fuzz lane clean at a long soak.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
