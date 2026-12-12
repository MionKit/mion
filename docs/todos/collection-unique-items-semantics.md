---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# What `uniqueItems` compares: one written rule

## Intent

Write down, and make the code follow, one rule for how `uniqueItems` decides that two entries of an array, `Set` or
`Map` are the same. Owner's rule: anything that is data only compares by value.

## Where things stand

- `uniqueItems` is a collection keyword of `TF.FormattedArray`, `TF.FormattedSet` and `TF.FormattedMap`. On Node the
  shared pure fns (`uniqueArrayItems`, `uniqueSetMembers`, `uniqueMapEntries`) key each entry with `canonicalJson`;
  under `--target scriptc` with `typedInput`, the generator builds a typed key per item type, falling back to the
  shared fns for items it cannot key.
- Until recently `canonicalJson` keyed every `Date`, `Map` and `Set` as `{}`, so `[new Date(1), new Date(2)]` failed
  `uniqueItems`. They now compare by JSON value.
- There is no spec saying which kinds compare by value and which by reference, nor whether `uniqueItems` is its own
  generated function or part of the collection format checks.

## Direction

- Check the current behaviour kind by kind (atoms, objects, arrays, tuples, `Date`, `Set`, `Map`, classes, functions,
  `unknown`) on Node and under scriptc. Present the table to the owner and agree on the expected behaviour BEFORE
  changing code. Open questions to bring:
  - Map keys: compared by reference, as a `Map` looks keys up, or by value? Would that need a value-keyed map on top?
  - Class instances and other non-data values: by reference, or refused?
  - Is `isUnique` its own generated function family, or part of the collection format checks with no more formality?
- Then make Node, the typed scriptc check and the mock generator agree with the written rule, with tests per kind.
- Record the rule on the collections format page.

## Done when

- The owner-approved rule is on the collections format page.
- Node, scriptc and mocks follow it, tested per kind.
- simplify-docs and simplify-comments passes, each its own commit.
