---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-29
---

# Generated mock functions part 10a: every shape has code

## Size

`complex`: one PR in the Go mock family, the build checks and the mock tests. Split from the deletion
(`docs/todos/feature-generated-mock-functions/part-10b-delete-the-walker.md`): here the walker is still in the package, so each new
piece of code is compared with it, and every value change stands alone in this PR.

## Problem

A mock whose type had no generated function still ran the old interpreter, the walker. Part 10b deletes it. Until then every type and
every option needs generated code, or a clear error.

## What reached the walker, and what happens now

Logged on 2026-12-29 over the whole test suite (271 files, 6,030 tests), with JavaScript and with TypeScript output. Nothing outside
these lists was found. The letters are the owner's answers in `feature.md`, "Owner decisions".

### Read in another way than the walker

| What | Now |
| ---- | --- |
| `mockSamples` of the wrong type: `{mockSamples: 'a@b.io'}` for an email | a build error, `format-invalid-params` (C). `mockSamples: string[]`, with no text known, counts as no samples |
| an own brand on a function member, or on an object, list or Map that holds a text with a rewrite, which the walker rewrote twice | a rewrite runs once (C) |
| a sample or character set with half of a surrogate pair, `'\uD800'` | drawn as written, and the sample hash tells two halves apart (C) |
| a time in a limit written another way than its layout, `min: '1:05'` on `HH:mm`, with a small `t`, or `'2020-01-01T45:30'` | read as `validate` reads it (C) |
| a property named `''` or `þ@…`, which the walker left out | mocked like any other (C) |
| a Temporal limit with a part its type does not use, `PlainDate` with a time, a calendar in brackets | a build error. Of brackets only the time zone of a `ZonedDateTime` stays |
| a wrong limit, unknown layout or broken `now`, counts nobody can meet, a rule of the wrong type | one shared throw at the call: "Cannot mock this type: its rules cannot be read, or no value meets them." (B) |
| an `enumIndex` that is no whole number of 0 or more, or past the last member | throws, one text for each. The walker gave `undefined` past the end |

### Shapes with no code

| Shape | On Node, every output | With `target: 'scriptc'` |
| ----- | --------------------- | ------------------------ |
| a union with an arm of no data, `{a: symbol} \| string` | works | that arm is left out. No arm left: throws, "make it optional" |
| a Map or Set on a loop, `interface T {kids: Map<string, T>}` | works | throws, "make it optional" |
| a Map or Set of a class with a private or protected member | works | throws, "make it optional" |
| a Set item or Map key of `undefined`, `void` or RegExp | works | throws, "make it optional" |
| a RegExp or function as a root, a tuple slot or a Promise's value | works | throws, "make it optional" |
| a list of such values, `RegExp[]` | works | an empty list. As a required member it throws |
| a buffer, and an object that holds one | works | works. With `nonDataTypes: true` it throws, "leave it off" |
| a registered class with its own `serialize` | works | throws, "make it optional" |
| a type with its own `overrideFormatTransform`, and each type holding it | works | works |
| a rule on a collection whose value or match becomes another type, with a `Set` or `Map` inside | works | throws, "run it on Node" |
| a count, `closed`, `patternProperties` or `propertyNames` on an object with a method or a member of no data | works | throws, "answer with `values`" |
| `invalid: true` | works | throws, "run it on Node": the validator is not in the build |

Everywhere a type is left out of a union, an optional member or a list before it throws. "Make it optional" is the way out because an
answer of `values` cannot give a native program a value it cannot hold.

## Design, in build order

1. This todo split, and the owner's answers in the umbrella.
2. **TypeScript output on Node.** Six entries of `scriptc_workarounds.json` went from scope `typed` to `scriptc`. The gaps are one
   function, `mockGapOf` in `mock_gaps.go`. New casts add no `any`; where one would need it, the smallest typed form is used on Node
   and the shape throws on `target: 'scriptc'`.
3. **An own `overrideFormatTransform`**: draw, then the run-time `rewrite(value, 'id')` call part 7d prints.
4. **Correct readings**, each a change of seeded values, see the first table.
5. **Build errors** for `mockSamples` and for Temporal limits. The day of a `PlainYearMonth`, the date of a `PlainTime` and the
   offset of both `PlainTime` and `PlainDateTime` are a commit of their own, which can be taken out alone.
6. **One shared throw** for what is left of a silenced build error.
7. **`enumIndex`**, see the first table.
8. **Frozen values**: the table, the light runner, then the full comparison.

## Tests

- **Frozen table** (`Frozen.test.ts`): one row per case, made by the walker, which the generated function must give too. Two digests:
  one shared by Node and native programs, one for Node only (key order, `-0`, settled promises, number of draws). Plus the first
  value as text, cut at 60 characters. Written by `vitest -u`.
- **Light runner**: both call shapes, every option bag, 10 seeds x 2 calls. A bag with no cap on lists runs one seed, and not for the
  cases with several levels.
- **Once, before anything is deleted**: the full comparison, 50 seeds x 5 calls, all cases, both call shapes, and more than 2,000 random
  types, with and without `values`. The numbers are in the PR.
- Each shape of the second table in a native program (`scriptcMockGaps.test.ts`), where one can take `values` also with them.
- `mockRecursion`, the loop through a Map or Set: the value on Node, the throw in a native program.

## Docs

The native guide has a section on the shapes that throw, and says that native builds need `target: 'scriptc'`. The scriptc upstream
reports have an entry for the loop through a Map or Set.

## Fuzzing

No new lane. The random type pool got a formatted bigint and a credit card.

## Out of scope

- Removing anything: part 10b.
- A build error for every rule of the wrong type (`{minItems: '2'}`): waits for the owner. Until then such a mock throws at the call.

## Limits

- A native program built without `target: 'scriptc'` gets Node's code, since the build cannot tell the two apart. A Map or Set on a loop
  gave a value there before and throws `expected map<…>, got Map` now. `Set<undefined>` stops the native build (SC1090).

## Done when

- No type known at build time reaches the walker, checked with a log line in its place over the whole suite. Only calls whose type is
  known only at run time are left (part 10b).
- The full comparison passes, with its numbers in the PR.
- The frozen table is on `main`, made by the walker.
- Strict native limits only went down.
