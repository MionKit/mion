---
type: fix
spec: guidelines
size: complex
status: done
created: 2027-01-01
final-size: complex
---

# `Readonly` of a built-in type is the built-in

## Size

`complex`: one reading of a type, for every built-in, a new build error, and a breaking change.
Final: complex. One new file with the rule, one diagnostic, no new walk over kinds.

## Order

Part of the one breaking release.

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

## Plan: one generic rule (approved 2027-01-02)

The owner's rule: any native type mion supports must support `readonly`, by one rule, never a list per type.

**Rule.** A mapped type is read as the built-in it was made from when it has every public member of it, and each member
has the same type or is itself such a copy (what a deep readonly makes). The name of the mapped type never matters.

- It sits in `typeid.Readable`, which both walks (id and node) ask before any test for a built-in.
- Anything lost, added or changed gives an object of its members, as before: one changed value type, one key less or
  more, an added `| undefined`, a renamed key, an index signature.
- Data (`Date`, `Map`, `URL`, `Temporal`, ...) is compared all the way down. What is not data is compared by its
  members, and each member's own members by key only, since nothing reads them: a deep readonly `HTMLElement` took over
  20 seconds, now one.
- A type that holds itself ends: one still being compared counts as a copy.
- `Required<X>` is `X`.
- `Partial` of a built-in that is data is the new build error `data-partial-of-builtin`. TypeScript keeps a plain list or
  tuple a list, so that one still builds. Of one that is not data it is
  `X`, so the message is the one of `X`.
- The project's own declaration files reach the rule too, so `Readonly<Headers>` works with `@types/node` only.

**Breaking.** `Readonly`, `Required` and `Partial` of `Error`, `RequestInit`, `Intl.DateTimeFormatOptions` and other
platform types were read as plain data and are now not data, as the plain type. `Pick<Error, 'name' | 'message'>` stays
data. `Readonly<TF.FormattedArray<...>>` was a build error and now keeps its rules.

**Limit.** TypeScript maps every function to `{}`. A type that maps each method through a second mapped type has the
same members as a deep readonly, and is read as the built-in. `DataOnly<T>` keeps the shape of `Partial<Uint8Array>` and
`Partial<RegExp>`, which hold no data: this shows only with `onlyDataTypes: false`, since the build stops otherwise.

**Proof per function.** The Go tests compare the id of every built-in with the id of its copies, in both call shapes. One
id is one set of generated functions, so the JS tests run each function on a few built-ins only.

**Not built.** A deep readonly without a conditional also turns a method of the user's own object into `{}`. It is
no built-in and needs a decision on `DataOnly<T>`, so it was split off with the plan's approval.
