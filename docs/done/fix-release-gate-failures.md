---
type: fix
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-24
---

# The full release gate passes on main again

## Size

medium: two converter fixes, one JSON Schema document fix, one typed-module fix, two fuzz oracle fixes, one CI lane
widened, one test-setup fix, one data refresh.

Final: medium, with three fixes more than planned: the JSON Schema documents, the typed functions, the `URL` oracle.

## Problem

The full release gate failed on main with four failures. Default PR CI was green on the same commits.

1. Converted suites, symbol index keys: a converted `{a: string; [k: symbol]: Date}` no longer lets the mock write
   symbol keys.
2. Converted suites, array "contains counts only items passing the key checks": the converted validator accepts what
   the original rejects.
3. Non-data fuzz soak, seeds `237635564` and `1362570400`: 2 reports that the compiler drops a member `DataOnly<T>`
   keeps.
4. The website's test counts are stale.

A gate run on this branch found two more, in the typed-emit fuzz soak (seeds `592529975` and `2655303015`):

5. A typed function with an untyped param before a required one prints an optional param first, which TypeScript
   refuses.
6. Reading a wrong value for a `URL` throws, and the oracle calls that a crash.

## Context

Root causes, each reproduced:

1. The converter prints a symbol index key as `RT.record(RT.symbol(), …)`. `record` keys are `string | number`, so the
   checker resolves the key away: `mion convert` silently changes the user's type.
2. The converter drops the params an intersection put on a bare `object`, a tuple or a class:
   `TF.FormattedObject<object, {propertyNames: …}>` prints `object`. Both directions lose the rule. Only arrays,
   object literals, `Map` and `Set` kept theirs, because each spelled its own wrapper.
3. The product is right, the oracle is wrong. The oracle asks `subKind === none` to know a user class. The resolver
   leaves the field out for a user class, so it is `undefined`, and the oracle never looks inside a class. Its unit
   test hand-built classes with the field set, so it never saw that. Interface and object versions of the same shapes
   pass.
4. By design: the counts are checked at release only, and the release steps say to refresh them.
5. The product is wrong: a param without a type became optional even with a required one after it.
6. The oracle is wrong: it wrote the text `x` where a `URL` goes, and `new URL('x')` refuses it, as it should.

Why default PR CI missed them. Lane selection is right:

- The converted suites ran on PRs with a flag that skips the suites and checks only what conversion refuses, noted as
  too slow. They take about 40 s, in a job that is minutes shorter than the longest one.
- The PR fuzz lane draws 80 types. The soak hit this twice in about 4000.

Decisions (coordinator):

- The full converted suites run on every PR.
- No public API change: what a builder cannot say goes through `getRunType<Type>()`.
- The convert fuzz generator learns the missing shapes.
- A related shape whose rule is lost before the converter sees it, `TF.FormattedObject<{}, {minProperties: 1}>`, joins
  the existing todo on single objects that carry a format, with evidence.
- Whatever the later gate jobs (pack, cross-compile, e2e, binary exec) turn up is fixed in the same PR.

## Blockers

- None. The gate stopped before pack, cross-compile, e2e and binary exec, so those were unknown when this was planned.

## Design

- **Symbol index key**: `record` cannot say it, so the object takes the existing `getRunType<Type>()` escape, as other
  shapes without a builder already do.
- **Params on any object or collection**: one place wraps a printed type, used by both the convert and the api-types
  declaration printers, for every kind. It picks the wrapper from the params, and nests two when a type carries both
  array and object params. Params with no public wrapper on that type print as the raw brand. A kind that cannot carry
  params refuses, so nothing is dropped in silence. The per-kind
  wrapping goes away. The builder target escapes when its builder cannot take those params.
- **One class, one declaration**: params on a class change its type id, so the declaration printer declared the class
  twice. A class that prints with the same name, body and references is the same class. A project's own
  class with params is imported from the project, like the plain one.
- **Recursive `Map` and `Set`**: found on the way, the api-types output named the alias `Map`, hiding the class it is
  made of. It is named `Recursive` now.
- **JSON Schema documents**: found on the way, the same silent loss. `object` and tuples now print their params.
  With `fixedTuples` on, a tuple with optional or rest slots leaves them out: its wire form pads and nests items, so the
  rule would check wrong ones.
- **Fuzz oracle**: one helper answers "is this a user class", treating a missing sub kind as yes.
- **Typed functions**: a param is optional only when every param after it is.
- **Typed-emit oracle**: a `URL` refusing exactly the text the oracle wrote is not a crash. Any other throw still is.
- **CI**: the PR job runs the full converted suites.
- **Converted suites' generated folder**: its config takes the same lease the package's main config takes. Without it a
  test run finishing beside it deletes files it still imports.
- **Counts**: refreshed as the last commit.

## Tests

- Round trips of a symbol index key (alone, beside named members, beside string and number keys, readonly): same type
  id and same reflection graph both ways.
- Round trips of params on `object`, tuple (plain, readonly, rest) and class.
- Every kind: params are printed or refused by both printers, never dropped.
- Declaration printer: the same shapes keep their type id, a class with and without params in one file included.
- JSON Schema documents of `object` and tuples with params, both call shapes.
- Oracle unit test over classes shaped as the resolver sends them.
- All four fuzz seeds pinned, plus the shrunk class shapes as fixed cases.
- A required param after an untyped one, both call shapes.
- The two converted suites that failed, on every PR.

## Docs

Docs: none, because `mion convert` and the validators now do what the pages already say.

## Fuzzing

- The convert generator draws symbol index keys and params on `object` and tuples.
- The non-data soak runs its full 10 minutes with the fixed oracle.

## Out of scope

- A single object that carries its own format, such as a mapped or empty formatted object: separate todo.
- Telling the user what a JSON Schema document leaves out. The renderer notes it, nothing reads the notes: separate
  todo.

## Limits

- A symbol index key or params on a tuple, class or `object` have no value-first spelling, so the builder target prints
  `getRunType<Type>()`.
- Two classes that refer to each other, one of them used with and without params, still get two declarations.

## Done when

- The four failures pass, and a full release gate run on the branch is green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
