---
type: fix
spec: guidelines
status: ready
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
