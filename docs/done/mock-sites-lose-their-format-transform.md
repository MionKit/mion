---
type: fix
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Mock sites lose their format transform when several types or files are involved

## Size

`complex` because it crosses the Go and TypeScript halves: two small fixes of one symptom, one in the Go module renderer
and one in the runtime registration, each with its own tests. No new abstraction, option or diagnostic.

Final: `complex`, as sized.

## Problem

A mock of a format with a transform (lowercase, trim, ...) should come out transformed. It does not in two cases, with
no error. Both were seen in real compiler output on `main` (2026-12-26).

**Bug 1, three or more reflected types in one generated module:**

```ts
type Low = TF.String<{transform: {lowercase: true}; mockSamples: ['ABC']}>;
type Up  = TF.String<{transform: {uppercase: true}; mockSamples: ['abc']}>;
createMockDataFn<Low>()();   // 'abc', right
createMockDataFn<Up>()();    // 'ABC', right
// add createMockDataFn<number>() to the same file: now 'ABC' and 'abc', both transforms lost
```

**Bug 2, one type used in two files:**

```ts
// a.ts, runs first
getRunTypeId<Up>();
// b.ts
createMockDataFn<Up>()();    // should be 'ABC', gives 'abc'
```

## Context

- Every reflected type of a file has one small entry (a facade) in a generated module. The entry holds a function
  returning its dependencies: the run type data of the module, plus what that call site asked for. A mock site asks for
  the type's format transform, so two entries of one module can have different lists.
- Entries are per file. Only the entry of the file that mocks a type lists the transform.
- The mock generator looks the transform up at run time by type id. Not registered → no transform, silently.
- **Cause of bug 1.** From three entries up, the renderer writes the dependency function once, as a shared `rtL`, to save
  bytes (`renderBundle` in the entry modules package). It takes the first entry's list for all of them. That was right
  when every list held only the module's data, and stopped being right when mock sites began to add the transform.
  Compiler output for the example: `const rtL=()=>[__rt_mzca_I75q8Dz,__rt_runtypes];`, used by all three entries.
- **Cause of bug 2.** The runtime walks an injected entry and its dependencies once per key, and skips a key it already
  processed (`collectClosure` in run-types). An entry's key is the type id, the same in both files, so the second file's
  entry is skipped together with the transform only it lists.
- Owner decision (2026-12-26): both land in one PR of their own, before any work on generated mock functions, which will
  deliver their functions through these same lists. "A bug fix found on the way is only the smallest fix for that bug."

## Blockers

None found. Checked: nothing else reads the shared `rtL` (the injected import, the pruning and the TS object form work
from each entry's own dependencies). A devtools module-mode test and two Go hoist tests pin `rtL` for plain reflection
sites, whose lists are identical, so they stay as they are.

## Design

**1. Share the list only between entries that ask for nothing extra.** Every entry of a module lists the same run type
data. What a mock site adds names its own type, so two mock lists are never equal and only the plain list can repeat.
Three or more plain entries share one `rtL`, every other entry keeps its own inline function. A module where all lists
are equal renders the same bytes as today.
- Rejected: compare the lists and give each repeated one its own name (only one list can repeat, the rest is dead code).
- Rejected: no sharing at all (every bundle with many reflected types grows).
- Rejected: one merged list for all (loads transforms that a site never asked for).

**2. Never skip a facade by its key.** It registers nothing itself, so walking it again costs one short list. Its
dependencies are still skipped one by one when already registered. Data, type and function entries keep the skip, and the
guard against cycles inside one walk stays.
- A dependency removed from the registry also comes back when its facade is loaded again.
- Cost: a repeated `getRunTypeId<T>()` goes from about 70 to about 115 ns. Accepted (2026-12-26): these calls run at
  set-up, never per request or per mock value.
- Rejected: remember each facade object already walked. It costs only about 5 to 13 ns, but adds state and does not bring
  a removed dependency back.
- Rejected: a key per file (changes the injected id, which user code reads).

## Tests

- **Go**: one file with a plain root and three mock sites of three formats, in the per-file and the single-module modes,
  JS and TS emit: each entry's dependencies name its own transform. Three plain roots plus two mock sites: the plain ones
  share `rtL`, the mock ones stay inline.
- **JS, one file**: three mock sites of three lowercase formats with mixed-case samples, and no `createFormatTransformFn`
  call that would load the transforms another way: every mock is lowercase.
- **JS, runtime unit**: two facades of one id, the second with one more dependency: that dependency is registered. A
  dependency already registered is not registered twice. A removed one comes back with its facade.
- **JS, two files**: one reflects a type, loaded first, the other mocks it: the mock is transformed.
- Cover both `getRunTypeId` call shapes where the marker coverage rule asks for it. Prove each test fails without its fix.
- The generated output changes for modules with different lists. No cache format bump: only type function entries are
  stored on disk, never a facade or its list.

## Docs

Docs: none, because the guide already says a transform is applied to the mock.

## Out of scope

- A transform on a value nested in an object or array (`{a: Low}` can mock as `{a: 'ABC'}`). It has another cause: no
  transform entry exists for a nested type. The owner will decide it with the generated mock functions.
- `moduleMode: 'allModules'`, two packages built apart that hold the same type, only the second one mocking it: the
  transform can still be lost, as there one entry holds the data and the list, and data entries keep the skip. Found by
  reading, not reproduced.
- Any other wrong value of the mock generator: a separate change, right after this one.

## Done when

- Both examples give transformed mocks, and the tests above pass.
- A module whose lists are all equal renders the same bytes as before.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
