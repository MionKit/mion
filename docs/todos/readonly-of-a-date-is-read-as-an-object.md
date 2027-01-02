---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# `Readonly<Date>` is read as an object, not as a date

## Size

`medium`: one reading of a type, for several built-in types. Ids change, so it is a breaking change.

## Order

The owner has not picked it yet. If picked before the one breaking release, it belongs in it.

## Intent

The type decides, and every function follows it exactly (owner, 2026-12-31). `Readonly` takes no rule away from a date.

## Context

Found while fixing branded dates, 2027-01-01, on `main`. No prior discussion.

```ts
type Event = {n: number; d: Readonly<Date>};
createJsonEncoderFn<Event>(); // build error `data-only-types-non-data`: d.toString and 37 or more others
// with `onlyDataTypes: false`
createValidateFn<Event>()({n: 1, d: new Date()}); // true
createJsonEncoderFn<Event>()({n: 1, d: new Date()}); // '{"n":1}', the date is gone
```

- TypeScript turns `Readonly<Date>` into an object type that holds every method of `Date`, so mion sees no date.
- By default the build stops, but the message lists the methods and never says what to write instead.
- A branded date (`Date & {__brand: 'x'}`) and `readonly` lists already keep their base.
- `Partial` does the same, also of a branded date (`interface Day extends Date {readonly __brand: 'x'}`). Seen
  2027-01-02, with `onlyDataTypes: false`: `{d: Partial<Day>}` encodes to `{"d":{}}`, with one warning per method.
- Not run yet: `Readonly` of `Map`, `Set`, `URL`, `RegExp`, a `Temporal` type and a typed array, `Partial` of each, and
  a deep readonly type of the user that reaches a date. The last one is the likely way to meet this.

## Direction

Run the cases above first. Then one of:

1. `Readonly` of a built-in is read as the built-in, as for a brand. For a `Map`, as `ReadonlyMap`.
2. A build error that says what to write instead.

The first fits the rule above. Say in the plan how a mapped type the user wrote is told apart from one that changes
the members. The implementer plans the details.

## Docs

The page on built-in types, if it lists what is read as a date.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Each case above gives the chosen answer in validate, parse, JSON and mocks, through both call shapes.
- Ids and generated code of every other type stay byte for byte.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
