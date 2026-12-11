---
type: fix
spec: guidelines
status: done
created: 2026-12-11
---

# scriptc: calling a factory's result inline is a dynamic call

## Intent

A scriptc user who writes the natural one-liner gets slow code, whatever the type:

```ts
expect(createJsonEncoderFn<{probeA: number}>()({probeA: 1})).toBe('{"probeA":1}');
```

Under `scriptc build --strict --tier static-only` this adds one SC6107 finding, reported as a `dynCall` at the call
(`scriptc coverage --explain-dynamic`: `%fn.<hash> ... dynCall at <file>:<line>:<col of createJsonEncoderFn>`).
The generated encoder module itself compiles static. The same call through a `const` is static:

```ts
const encProbe = createJsonEncoderFn<{probeA: number}>();
expect(encProbe({probeA: 1})).toBe('{"probeA":1}'); // no finding
```

Users should not have to know this. Every public factory should give a static call in both spellings.

## Facts (scriptc 0.5.1, measured in `features/scriptcStrictFastPath`, one case added at a time)

- Inline `createJsonEncoderFn<T>()(v)`: +1 SC6107 for `{probeA: number}`, for a class (`Point`) and for `void`.
- `const enc = createJsonEncoderFn<T>(); enc(v)`: +0, with or without a `JsonEncoderFn<T>` annotation on the `const`.
- The public result types are plain function types (`packages/run-types/src/createRTFunctions.ts`):
  `JsonEncoderFn<T> = (value: T) => string | undefined`, `JsonDecoderFn<T> = (serialized: string) => T`,
  `JsonParseFn<T> = (json: string) => DataOnly<T>`, `ValidateFn<T> = (value: unknown) => value is DataOnly<T>`.
- The factories are not: each is `createTypeFnArgsFunction<...>(...) as unknown as (A & B)`, an intersection of two
  generic call signatures (the `RunType<T>` form and the `val?: T` form). The likely cause is scriptc resolving
  the call on an intersection-typed call result dynamically when it is not first bound to a name. Not proven: the
  first step confirms it.
- A related, separate shape: an object literal passed straight to a `(value: unknown)` parameter (any plain
  validator, `createValidateFn<T>()({...})`) is built as a dynamic object (`dynObjLit`). A typed `const` value
  avoids it.

## Direction

1. Reduce the repro outside mion: a generic function typed as an intersection of two generic call signatures,
   called inline. If scriptc refuses it, file the repro with the scriptc project.
2. On the mion side, give each public factory a type scriptc lowers statically when called inline, without
   changing what TypeScript users see: for example one interface with two overloaded call signatures, or
   `function` overload declarations, in place of the `as unknown as (A & B)` cast. Cover every factory in
   `createRTFunctions.ts` (validate, validation errors, JSON encode / decode / parse, remove unknown keys, format
   transform, mocks...), not only JSON.
3. Check the hand-written `// scriptc-allow SC6107` comments in `features/scriptcStrictFastPath.test.ts`: remove
   each one this makes unneeded.

## Tests

- `features/scriptcStrictFastPath` gains the inline form for every factory it covers, on both `getRunTypeId` call
  shapes (`create...Fn<T>()(v)` and `create...Fn(val)(v)`), and its `strictDiagnostics` pin goes down, never up.

## Done when

- The inline repro above builds strict with no finding at the call.
- Every public factory's inline call is static, pinned by the strict suite.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan: interface-typed factories (approved 2026-12-11)

- Measured: the cause is any generic function type reached through `as unknown as`, single signature or
  intersection, called inline inside a function. An interface with the same call signatures is static.
- Each factory in `createRTFunctions.ts` plus `createMockDataFn` gets a non-exported interface with the same ordered
  call signatures in place of the intersection cast. TypeScript users see the same overloads.
- Strict suite: inline calls on both call shapes for the families it covers, reusing type and option combinations it
  already builds, so no new generated module enters and the pin stays `{SC6101: 2, SC6107: 29}` (34 without the fix).
- The other families (validation errors, prepare / restore, parse, format transform, mock) get the inline calls in a
  scriptc-lane feature suite: in the strict suite their generated code would raise the pin.
  `docs/todos/scriptc-strict-tests-and-benchmarks.md` records their measured counts.
- Each `// scriptc-allow SC6107` on a touched line is rechecked by removal.

## What shipped

- Cause, measured: not the intersection. Any generic function type reached through `as unknown as`, single
  signature or intersection, makes `f<T>()(v)` a dynamic call when it sits inside a function. The same signatures
  as an interface (or a type literal with call signatures) are static, and so are `function` overloads.
- `createRTFunctions.ts`: the 10 factories cast to a non-exported `Create...Fn` interface with the same ordered call
  signatures. `createMockDataFn` the same. TypeScript users see the same overloads.
- `// scriptc-allow SC6107` on the factory lines stays: removing them adds 9 findings (the cast's adapter).
  The one in `scriptcStrictFastPath.test.ts` is the `dynObjLit` shape (`toStrictEqual({...})`), not a factory call.
- `features/scriptcStrictFastPath`: one case per covered factory (JSON encode / decode / parse, typed-input
  validate, remove unknown keys) with inline calls on both call shapes. Pin unchanged `{SC6101: 2, SC6107: 29}`;
  without the fix the same file gives 34. Lower than 29 was never possible: no earlier finding came from a call.
- The other families (validation errors, prepare / restore, parse, format transform, mock) have their own strict
  suite, `features/inlineFactoryCalls`, one case per factory, pinned `{SC6001: 6, SC6101: 3, SC6107: 168}` (most
  from their generated code); without the fix it gives 175 SC6107. A separate file keeps the generated-code findings
  of those families out of the `scriptcStrictFastPath` pin. Their measured counts went into
  `docs/todos/scriptc-strict-tests-and-benchmarks.md`.
- The strict lane no longer batches feature suites into one binary: its pins are per suite.
- Static calls let scriptc check argument and return types, so two fixtures that lied about their types failed
  natively: the `overrides` object-family cases (overrides returning `{cloned: true} as never`) now pass real values.
  And one `compactWireForm` case hit scriptc's known `Record<string, T>` segfault (second repro below): it is
  flagged no-run beside the other record cases.

## Report to scriptc

Not filed from here: the scriptc repository is outside this session's reach. Handed to the orchestrating session,
which files it with the other scriptc repros.

scriptc 0.5.1, `scriptc build --strict --tier static-only repro.ts`: SC6107 on `run` (dynCall at the inline call), plus the cast's adapter, flagged in every variant.
Change the `run` body to `const enc = mk<number>(); console.log(enc(1));`, or the cast to an interface
`{ <T>(val?: T): Fn<T> }`, and `run` compiles static.

```ts
type AnyFn = (...args: any[]) => any;
type Fn<T> = (v: T) => string;
function resolve<F extends AnyFn>(_name: string, identity: F, _val: unknown, _args: unknown): F {
  return identity;
}
function factory<F extends AnyFn>(name: string, identity: F): (val?: unknown, options?: unknown, args?: unknown) => F {
  return (val, _options, args) => resolve(name, identity, val, args);
}
const fallback: Fn<unknown> = (_v) => 'x';
const mk = factory<Fn<unknown>>('enc', fallback) as unknown as <T>(val?: T) => Fn<T>;
function run(): void {
  console.log(mk<number>()(1));
}
run();
```

Second crash, met once the factory calls went static: a native `Record<string, {a: number}> | {kind: 'x'}` value
passed to an `unknown` parameter segfaults (scriptc 0.5.1, plain `scriptc build`). Without the `| {kind: 'x'}` arm it
prints `{"x":{"a":1}}`.

```ts
type RecordOfObjects = Record<string, {a: number}> | {kind: 'x'};
function show(v: unknown): string {
  return JSON.stringify(v);
}
function run(): void {
  const v: RecordOfObjects = {x: {a: 1}};
  console.log(show(v));
}
run();
```
