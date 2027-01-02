---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Registered classes that extend a list or hold no data

## Size

`medium`: three wrong answers for one kind of class, in validate, parse, the JSON functions and mocks.

## Intent

A class registered with its own `serialize` works in every function: the handler decides the JSON, so what the class extends or
which members it has must not matter.

## Context

Found while `extends` was given the rule of `&`. Run on 2027-01-01, on Node. Registered means:

```ts
registerClassSerializer<Names, string>(Names, {serialize: (names) => names.tag, deserialize: (tag) => new Names(tag)});
```

**A. A class that extends `Array`.** Encode and decode work. Validate says `false` for every instance and parse throws, because
the check for an object refuses a list:

```ts
class Names extends Array<string> { tag = 't' }
createValidateFn<Names>()(new Names()); // false
```

**B. A class with no data member of its own.** Every function throws, and the handler is never called:

```ts
class Stamp extends Date { iso() { return this.toISOString(); } }
createJsonEncoderFn<Stamp>()(new Stamp(0)); // throws json-prepare-clone-all-members-skipped-root
```

As a member or a list item (`{at: Stamp}`, `Stamp[]`) it is left out, as a value with no data is.

**C. Mocks of a registered `Array` class** are mostly holes: `length` is filled as any number.

A `Date` class with a field, a `Map` class and a `URL` class work.

## Direction

- Validate of a class that extends `Array`: accept a list that has the class's own members. Say in the plan what parse reads.
- "Holds no data" must not be the answer for a class with a registered `serialize`. The registration is known to the build only
  when it compiles it: say what an unseen one gets.
- A mock of such a class: a valid one, or it throws.

## Docs

The page on JSON round trips, if a limit stays.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- A, B and C give a right answer or a build error, through both call shapes, as a root and as a member.
- The simplify-docs and simplify-comments passes ran, each as its own commit.
