---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-15
---

# scriptc: the rest of mocking compiles statically

## Intent

The mock-value generator (`packages/run-types/src/mocking/`) compiles under `scriptc build --strict --tier
static-only` with no `any` / `unknown` slow path, except code that really walks a value of unknown shape, which
carries a `scriptc-allow SC6107` mark naming the scriptc bug that blocks the typed form. Typing only: the same mocks
on Node, same public behaviour.

The walker already reads a typed, fully resolved options bag (`ResolvedMockOptions`). In the strict build of the
atomic validation suite 77 mocking functions are still dynamic.

## Known causes

- `MockRandom` method calls: every class method call in the program is dynamic. The class rebuild no longer causes
  it; other runtime code still does (computed writes into untyped objects, scriptc bug 30, and the untyped entry
  walker in `runtypes/entryTuple.ts`). Re-measure once those are typed.
- `MockOptions` keeps open pools: `unknown[]` (`anyValuesList`, `promiseReject`) and per-kind options read by key.
- The walker (`mockType.ts`, `mockInvalid.ts`, `childMatch.ts`, `generators/`) dispatches on the run type tree and
  returns values of any shape.
- `mergeMockOptions` takes `DeepPartial<RunTypeMockOptions>`, a conditional mapped type.

## Direction

- Measure first: strict-build the atomic validation suite and list every dynamic mocking function with
  `scriptc coverage --explain-dynamic`; group by cause.
- Type the helpers: closed option types per kind, typed generator signatures. Keep `unknown` only where the value
  truly has no static shape, and type its callers.
- A public type change is listed in the PR with its reason; prefer none.
- Per-type generated mock functions (the generator emitting a typed mock per type) are the full fix for the walker;
  they belong to the generated-code typing work. Note any walker left marked as a gap there.

## Done when

- The mocking functions in the strict build of the atomic validation suite drop to the marked walkers only, each mark
  naming a scriptc bug; the count before and after is in the PR.
- Node mocks unchanged (the mocking tests and the fuzz lanes pass); no strict scriptc pin rises.
