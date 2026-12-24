---
type: fix
spec: guidelines
size: medium
status: ready
created: 2026-12-24
---

# A union read by the wrong member loses data

Two bugs in how the generated JSON code picks a union member, both on every strategy unless said. Neither has a
diagnostic.

## Problem

**1. A key typed `any` in one member swallows the other member's type.** The encoder tests the key's types in
declaration order, and `any` accepts everything, so a `Date` is written as the `any` one and never rebuilt:

```ts
type T = {held: any; a: string} | {held: Date; b: number};
const wire = createJsonEncoderFn<T>()({held: new Date(0), b: 1}); // '{"held":[0,"1970-01-01T00:00:00.000Z"],"b":1}'
createJsonDecoderFn<T>()(wire); // held is a string, so the value fails validation; the parser throws
```

With `{when: unknown} | {when: bigint; b: number}` the encoder throws: `Do not know how to serialize a BigInt`.

**2. The clone and compact parsers drop keys of a later member.** They keep the first member that fits and rebuild it,
so the keys only a later member declares are gone. `validate` and the decoders keep them:

```ts
type T = {held: any; a: string} | {a: string; c: number};
createJsonParseFn<T>()('{"a":"x","c":1}'); // {held: undefined, a: 'x'}
createJsonDecoderFn<T>()('{"a":"x","c":1}'); // {a: 'x', c: 1}
```

A first member that needs no rebuild returns the value whole, so `{a: string} | {a: string; c: number}` is right.

## Context

- Found while fixing the union restores that lost a required `any` key. Those restores test which members a value fits
  and never hand it to the parser, because of bug 2.
- The wire of bug 1 does not say which member wrote the value, so the fix is in the encoder's choice.

## Direction

- Bug 1: `any` / `unknown` is the last type tried for a shared key, or the whole member's check decides. The index on
  the wire stays the type's place in the list, so old wires still read.
- Bug 2: prefer the member that declares every key the value has, or rebuild from every member that fits. Whatever the
  rule is, the decoders and the parsers give the same value.

## Tests

- Round trips of both types on the three strategies, decoder and parser, static and value-first.
- The fuzz suites: a decoded value and a parsed one are equal for every generated union.

## Done when

- Both examples give back what went in on every strategy.
- The `output-compare` differences are explained in the PR.
