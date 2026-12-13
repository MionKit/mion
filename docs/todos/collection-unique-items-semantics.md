---
type: fix
spec: guidelines
status: ready
created: 2026-12-12
---

# `uniqueItems`: review the spec and document one rule

## Intent

Review how `uniqueItems` decides that two entries of an array, `Set` or `Map` are the same, write that down as one
rule, make the code follow it, and update the documentation. Owner's rule: anything that is data only compares by
value.

## Where things stand

- `uniqueItems` is a collection keyword of `TF.FormattedArray`, `TF.FormattedSet` and `TF.FormattedMap`. The shared
  pure fns (`uniqueArrayItems`, `uniqueSetMembers`, `uniqueMapEntries`) key each entry with `canonicalJson`.
- Until recently `canonicalJson` keyed every `Date`, `Map` and `Set` as `{}`, so `[new Date(1), new Date(2)]` failed
  `uniqueItems`. They now compare by JSON value.
- There is no spec saying which kinds compare by value and which by reference, nor whether `isUnique` is its own
  generated function or part of the collection format checks.

## Direction

- Review the current behaviour kind by kind (atoms, objects, arrays, tuples, `Date`, `Set`, `Map`, classes,
  functions, `unknown`). Present the table to the owner and agree on the expected behaviour BEFORE changing code.
  Owner decisions (2026-12-13):
  - Map: today's rule stays. Entries are the `[key, value]` pairs (the wire form), compared by value; primitive keys
    are skipped (a `Map` already makes them unique). `[{a:1},'x']` and `[{a:1},'y']` pass; two identical pairs fail.
  - Class instances follow the non-data rules: compared by their data fields like any object. Pure non-data items
    (functions, symbols) are compared by reference. Nothing is refused.
  - `isUnique` stays part of the collection format checks: no new function family.
- Then make validators and the mock generator agree with the written rule, with tests per kind.
- Update the documentation: the collections format page states the rule with examples, and any other page that
  describes `uniqueItems`.

## Done when

- The owner-approved rule is written in the spec and on the collections format page.
- Validators and mocks follow it, tested per kind.
- simplify-docs and simplify-comments passes, each its own commit.
