---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-26
---

# `invalid: true` on a type that accepts everything must throw

## Size

`complex`: one throw in the mocking runtime and a new build error at mock sites. Small code, but breaking.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`createMockDataFn<T>()({mock: {invalid: true}})` gives a value the type's validator refuses. It breaks one place of a valid mock, asks
the validator, and tries other values and places until one is refused. A type that accepts every value it tries still gives back a
**valid** mock, so a test built on it checks nothing:

```ts
createMockDataFn<any>()({mock: {invalid: true}}); // 'hello'
type Json = string | number | boolean | null | Json[] | {[key: string]: Json};
createMockDataFn<Json>()({mock: {invalid: true}}); // a valid Json
```

Other unions were on this list and are solved: `{a: string; j: Json}`, `{v: string} | {v: number}` and
`string | number | boolean | object` now always give a refused value.

## What is left

- `any`, `unknown`, and unions with them.
- `Json`, and any union that takes a string, a number, a boolean, an object, a list and `null`. Only values JSON
  cannot carry are refused there: `1n`, `NaN`, a symbol, a function. `Json` gave a valid value 200 of 200 times
  (2026-12-30).

## Decided (owner, 2026-12-29 and 2026-12-31)

- What goes wrong while mocking throws, the same in Node and in native programs. So such a call throws: "this type accepts every value,
  so it has no invalid mock". Breaking: today a valid value comes back.
- Where `invalid: true` is written as a literal and the build can tell, it is a build error too. `any` / `unknown` as the whole type is
  the easy case, others may be too hard to find. The same type mocked without `invalid` stays fine.
- 2026-12-31: `Json` throws too, like `any` and `unknown`. The last value tried is never one JSON cannot carry (`1n`).

## Direction

- The runtime place is the last step of `breakMock`, where nothing was refused.
- The build reads the literal from the options of the factory call. A call that passes `invalid` later, or as a variable, only throws.

## Tests

`any`, `unknown`, `Json` and a list of `any` with no items, both call shapes: the throw, and the build error for a literal option. The
fuzz lanes: every invalid mock is refused or throws.

## Docs

The mocking guide (`container/website/content/02.runtypes/02.guide/07.mocking.md`), "Generating Invalid Data". Before opening the PR,
run the simplify-docs pass (the `docs-simplifier` subagent) over every touched page and example, committed as its own commit.

## Done when

- No call with `invalid: true` returns a value its validator accepts.
- The guide says which types throw.
- The simplify-docs and simplify-comments passes are each committed on their own.
