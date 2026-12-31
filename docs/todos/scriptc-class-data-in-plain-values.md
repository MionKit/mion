---
type: fix
spec: guidelines
size: medium
status: open-question
created: 2026-12-31
---

# scriptc: a plain object where a registered class is declared

## Size

medium: two code paths in the Go generator, each with a test on Node and native. In one todo because both answer the
same question: may a plain value stand where a class is declared?

## Why

TypeScript accepts a plain object where a class with the same public properties is declared. Node encodes and cleans
such a value by its properties. Native does too with no union, and for a class that is itself a union member. It throws
in the two cases below. No wrong data is written: it is a throw.

Out of scope: a class with its own `serialize` takes only a real instance on native. The guide names that limit.

Both use:

```ts
class Tick { constructor(public n: string) {} }
class Holder { constructor(public t: Tick, public w: string) {} }
```

## 1. A registered class nested inside a plain value

`createJsonEncoderFn<Holder | {t: {n: string}; w: string}>()({t: {n: 'x'}, w: 'w'})`, both classes registered.

- Node: `[0,{"t":{"n":"x"},"w":"w"}]`.
- Native: throws `expected Tick at $.t, got object`.

The union arm of a class already copies the declared keys of a plain value (`dataReadCode` in `json_prepare_clone.go`),
but its nested properties are still read as their class. The copy has to go down through the nested types.

The same happens one union deeper: `{a: Tick | null} | {a: {n: string}}` with `{a: {n: 'x'}}`. Node writes
`{"a":[0,{"n":"x"}]}`, native throws `expected Tick at $, got object`.

And for lists and tuples: `Tick[] | {n: string}[]` with `[{n: 'x'}]`. Node writes `[0,[{"n":"x"}]]`, native throws
`a '{ n: string }[]' value is not representable in the target union`.

## 2. Removing unknown keys from a plain value

`createRemoveUnknownKeysFn<Tick | Record<string, string>>()({n: 'x', m: 'y'})`.

- Node: `{"n":"x"}`.
- Native: throws.

The code is `emitUnion` and `emitScriptcClass` in `remove_unknown_keys.go`.

## Open question

The owner decides, for each case: give native the Node result, or keep the throw as a documented limit.

## Done when

- The owner's answer is written here for each case. Native then gives the Node result, or the guide names the limit.
- A test runs each case on Node and native. No strict scriptc pin goes up.
