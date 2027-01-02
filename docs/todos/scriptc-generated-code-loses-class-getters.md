---
type: fix
spec: guidelines
size: medium
status: ready
created: 2027-01-01
---

# Native builds: our generated code makes a class lose its getters

## Size

`medium`: a few places in the generated code for native builds. The code for JavaScript stays as it is.

## Order

Any time, low priority. Owner, 2027-01-02: a lost getter is fine as long as all declared data is sent and received. So
only the places where our own code loses declared data count.

## Intent

The same code must give the same answer in a native build (scriptc) and in JavaScript.

## Context

Found while updating to scriptc 0.6.1, 2027-01-01. It is bug 43 in our list of scriptc bugs, wrong on 0.5.1 and 0.6.1.

- Once a program reads `.constructor` of a value with no known type, scriptc drops the getters of a class instance
  passed as an interface, anywhere in that program.
- An optional key is then missing from the JSON with no error. A required one throws.
- Some of our own generated code does that read, so a user gets the bug without writing it:
  - functions built with `checkUnknowns`;
  - the JSON functions of a union with a registered class;
  - the check for a registered class;
  - types that have a member named `constructor`.
- The core package reads `handler.constructor?.name` to find async handlers. Not checked if that triggers it.
- The native guide already lists the limit.

## Direction

Find out for each place if the code for native builds can ask the same question without that read. Where it cannot, the
limit stays in the guide. JavaScript output must not change and must not get slower.

The implementer plans the details.

## Second case, cause unknown

In user code on 0.6.1 this fails the native build with `SC2020`, and nobody looked for the cause yet:

```ts
createRemoveUnknownKeysFn<Record<string, Date>>()(dues).a.toISOString();
```

Find out if it is our output or scriptc. Ours: fix it here. Theirs: add it to the list of scriptc bugs.

## Docs

The native scriptc guide page, existing table of known limits: drop or narrow the row.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- A native test holds a class with a getter beside each kind of function above, and gives the same JSON as Node, or the
  guide names the case that stays.
- JavaScript output is byte for byte the same.
- The cause of the second case is known, and it is fixed or listed.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
