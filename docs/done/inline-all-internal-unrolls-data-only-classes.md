---
type: fix
spec: guidelines
size: medium
final-size: complex
status: done
created: 2026-12-24
---

# `--inline-mode allInternal` writes a 59 MB function for a three field class

## Size

`medium`: one rule in the Go resolver (when a child is written inline) plus tests; the hard part is picking the bound.
Final: `complex`. The same cause also sat in the type ids, the JSON Schema document and the ids of linked types.

## Intent

Stop one tiny type from generating a function of tens of megabytes. Today it can fill the disk, slow the build and crash
the engine that loads it.

## Context

No prior discussion: found while building the same behaviour check, on `main`, not caused by it. Verified:

- `DataOnly<T>` has a depth limit (12 by default), so TypeScript can finish on types that hold themselves. For an
  interface or a type alias the result closes on itself: one small function. For a **class** it does not: every level is
  a type of its own, 12 in a row, and the last one falls back to the class itself.
- In the default inline mode each level is a function of its own: 13 files, about 4 KB. Fine.
- In `allInternal` every level is written into its parent. Each field that holds the class multiplies the text:

  ```ts
  declare class C {a: C; b: C}          // 2 fields: 0.5 MB
  declare class D {a: D; b: D; c: D}    // 3 fields: 59 MB, and 4 fields would be gigabytes
  createValidateFn<DataOnly<C>>();
  ```

- Running the 59 MB function crashes Node: `FATAL ERROR: Zone Allocation failed - process out of memory`, while V8
  optimises it.
- Re-check: compile each line above with `mion compile --emit-mode code --inline-mode allInternal` and add up the
  generated files; the interface version stays at 225 bytes.
- `allInternal` is an opt-in flag. A default build is affected too, by a type without a name and by the type ids: see
  the plan.

## Plan: write a large type once (approved 2026-12-25)

A type used twice was written out twice at every level, so the output doubled per level. That happened in more places
than the `allInternal` functions, for classes and for plain interfaces, and in the default mode too:

| Place                      | Smallest case found                                                               |
| -------------------------- | --------------------------------------------------------------------------------- |
| Function bodies            | default mode, a depth limited type of the user over the 2 field class: 0.5 MB     |
| Text of the type id        | default mode, `DataOnly` of a class with 5 fields of itself: out of memory        |
| JSON Schema document       | default mode, `DataOnly` of the 2 field class: 1.4 MB                             |
| `rejectCircularRefs`       | default mode, `DataOnly` of the 3 field class: 95 MB                              |
| Ids of linked types        | 8 interfaces that all hold each other: 1 s, about 9 times more for each extra one |
| `createParseFn` of a union  | default mode, one member with 24 levels of a type used twice: never ended           |
| Typed modules (`ts` emit)  | 12 interfaces that all hold each other: never ended                               |

What was built, each with its own limit and no mode check:

- **Function bodies.** A type of more than 32 nodes met a second time in one function becomes a call to a function of
  its own, with the options of the caller. The function is then compiled once more with those types as calls from the
  start, so no first copy stays. The size alone never moves a type out: one used once stays where the inline mode puts it.
- **Type ids.** An id over 64 KB becomes its sha256, so a parent holds 65 characters and not the text. Equal types keep
  equal ids.
- **Ids of linked types.** The first walk opens each type of a group once. A group whose spelled out id passes 4096
  expansions gets the digest of the group's table plus the rank of the type in it. One more than 64 levels deep is
  refused, as before.
- **JSON Schema document.** A type of more than 32 nodes met a second time goes under `$defs`, as cycles do. Nodes and
  not characters: the pattern of one text format is long, and it repeats without doubling.
- **`rejectCircularRefs`.** The list of paths to follow gets an entry of its own for a type that repeats with more than
  32 of them. The function that reads the list already could follow such an entry.
- **`createParseFn` of a union.** The text that tells which members share a shape names a large repeated type by its id.
  Members where such a type holds a format are no longer checked together, since that code is written in place.
- **Typed modules.** The check of what a module can reach visits each type once.
- **A type refused as too deep.** Found by the tests: only the first call that used one was reported, the next one got a
  wrong id. Each call is reported now.
- **The behaviour check.** It no longer compares type ids or the names of generated functions, which hold one. `DataOnly`
  in its corpus is back at the default depth.

Rejected: closing the projection of a class on itself, as an interface's does. It fixes only `DataOnly`, not the other
cases, and changes what the default mode writes today.

## Result

| Case                                             | Before  | After  |
| ------------------------------------------------ | ------- | ------ |
| 2 field class, `allInternal`, `code`             | 0.5 MB  | 5.2 KB |
| 3 field class, `allInternal`, `code`             | 47 MB   | 5.9 KB |
| 3 field class, default mode, `rejectCircularRefs` | 95 MB   | 11 KB  |
| JSON Schema document of the 2 field class        | 1.4 MB  | 3.6 KB |

## Limits

- The limits change which functions a build ships, and which part of a document is a `$ref`, not what they answer.
- A type past an id limit gets a new id, so the API version of a route that uses it changes once.
- When data holds more than one cycle, `rejectCircularRefs` can report another one of them than before.
- A class still gives one function per level in the default mode: 13 small files.
- Five or more interfaces linked to each other through `| null` still take very long as soon as a JSON encoder is made.
  Another cause: the JSON layout of a union.

## Docs

`container/website/content/02.runtypes/02.guide/08.json-schemas.md`, the existing note about `$defs`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- The two classes above compile to a few KB in every inline mode, and answer the same as before.
- The behaviour check's corpus, which stops `DataOnly` at depth 3 because of this, uses its default depth again.
- Go tests pin the size of the generated code for both, for every function family, and for each case of the plan.
- The full output comparison shows no difference for the types in the suites.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
