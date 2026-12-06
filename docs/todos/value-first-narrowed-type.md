---
type: fix
spec: full-plan
status: ready
created: 2026-12-06
---

# Value-first calls: the generated function and `T` disagree on a narrowed value

## Problem

A value annotated with a union and initialized with one member is narrowed by TypeScript:

```ts
type U = Date | number | string;
const v: U = 'hello'; // `v` reads as `string` from here on
const mock = createMockDataFn(v); // T = string, so mock(): string
mock(); // returns a Date, a number or a string: the marker resolved U
```

The marker resolves the declared type `U`, while TypeScript infers `T` from the narrowed type `string`. Every
value-first call has the mismatch; it shows wherever the result's type carries `T`, as the mock's return does.

Node never checks it. A scriptc binary checks the mock's return value against `string` at run time and fails:
`expected string at $, got Date` (13 `validation/Union` and 3 `validation/Utility` cases hit it; their
`mockTypeReflect` thunks now write `const v = x as U`, which does not narrow).

## Decision for the user

Both directions are coherent; pick one before building.

1. **Resolve the narrowed type** (match TypeScript). `createMockDataFn(v)` above mocks only strings and its type is
   right. Behavior change: code relying on a declared union through an annotated `const` gets a narrower function.
   Users wanting the union write `x as U`, or pass the type argument (`createMockDataFn<U>()`).
2. **Keep the declared type** and fix `T` instead. The value parameter of every value-first overload takes the
   declared type, which TypeScript cannot express for an argument: the realistic form is a diagnostic at the call
   ("`v` is narrowed to `string` here; the generated function covers `U`: write `x as U` or pass `<U>`").
   No runtime change; the mismatch becomes visible at build time.

## Plan

1. Find where the resolver picks the type of a value-first argument (`ts-go-runtypes/pkg/compiler/resolver/`,
   the path that fills `InjectRunTypeId<T>` / `InjectTypeFnArgs<T, …>` from an identifier argument). Confirm it reads
   the symbol's declared type rather than the type at the argument's location.
2. Option 1: read the type at the location (the narrowed one), so the id matches TypeScript's `T`.
   Option 2: compare declared vs location type; when they differ, emit a new diagnostic (follow the
   add-diagnostic skill) at the argument.
3. Tests, paired for both `getRunTypeId` call shapes (Marker test coverage rule in `ts-go-runtypes/AGENTS.md`):
   - Go resolver test: annotated union `const` initialized with one member, id (option 1) or diagnostic (option 2).
   - JS test: `createMockDataFn(v)` over that `const` returns only the narrowed member (option 1), or the
     diagnostic shows in `mion compile` output (option 2).
   - A `let` reassigned later and a function parameter (not narrowed) keep today's id.
4. Option 1 only: the validation suites' value-first thunks that relied on the declared union
   (`test/suites/validation/*.ts`, `validateReflect` / `getValidationErrorsReflect` / `mockTypeReflect`) keep their
   meaning only with `x as U`; rewrite the annotated ones and re-run the suites.
5. Website: the value-first section of the RunTypes docs says which type a value argument resolves to.
