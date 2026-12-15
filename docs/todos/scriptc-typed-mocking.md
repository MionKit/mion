---
type: chore
spec: guidelines
size: medium
status: ready
created: 2026-12-15
---

# scriptc: mocking compiles statically

## Intent

The mock-value generator (`packages/run-types/src/mocking/`) compiles under `scriptc build --strict --tier
static-only` with no `any` / `unknown` slow path, except code that really walks a value of unknown shape, which
carries a `scriptc-allow SC6107` mark naming the scriptc bug that blocks the typed form (bug 23,
`generic-walk-narrowed-member`). Typing only: the same mocks on Node, same public behaviour.

Why: measured on the strict build of the atomic validation suite, mocking is the largest single source of dynamic
functions: about 276 of 277 SC6107 findings outside generated code. It is shared by every suite that mocks, so the
strict test work rebases on it instead of carrying it (owner, 2026-12-15: a global fix is its own todo).

## Known causes

- `MockOptions` (`mockTypes.ts`) is an open record: `unknown[]` pools (`anyValuesList`, `promiseReject`),
  `Record<string | number | symbol, unknown>` (`parentObj`), and per-kind options read by key.
- `MockRandom` flows into `any` parameters (about 25 functions).
- The walker (`mockType.ts`, `createMockData.ts`, `childMatch.ts`, `generators/`) dispatches on the run type tree and
  returns values of any shape.

## Direction

- Measure first: strict-build the atomic validation suite on main and list every dynamic mocking function with
  `scriptc coverage --explain-dynamic`; group by cause.
- Type the options and the helpers: closed option types per kind, typed `MockRandom` parameters, typed generator
  signatures. Keep `unknown` only where the value truly has no static shape, and type its callers.
- A public type change (for example `MockOptions` fields) is listed in the PR with its reason; prefer none.
- Per-type generated mock functions (the generator emitting a typed mock per type) are the full fix for the walker;
  they belong to the generated-code typing work. Note any walker left marked as a gap there.

## Done when

- The mocking functions in the strict build of the atomic validation suite drop to the marked walkers only, each mark
  naming a scriptc bug; the count before and after is in the PR.
- Node mocks unchanged (the mocking tests and the fuzz lanes pass); no strict scriptc pin rises.
