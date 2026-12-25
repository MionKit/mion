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

Final: medium, with ten fixes more than planned: the JSON Schema documents, five in the typed functions, the `URL`
oracle, the ids of types that refer to themselves, the Windows path, the download retry.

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

A second gate run found three more:

7. Typed-emit soak, seeds `3240879017` and `3832495641`: a strict check over an object with no data key writes
   `const k = []`, which TypeScript refuses.
8. Types soak, seed `1059719272`: the resolver does not answer within 10 s.
9. Cross-compile stopped on one HTTP 503 from the host of the uWebSockets binaries. Two jobs of the first run failed the
   same way.

A third gate run found two more:

10. Typed-emit soak, seed `3236139858`: the oracle calls two equal modules different.
11. Hostile request soak, gate seed `0x98559a7`: one kind of attack never fired.

A fourth gate run, the first to reach the end to end jobs, found four more:

12. Convert soak, gate seed `0xa451fd8`: a type's id moves when it is converted to builders.
13. Typed-emit soak, scriptc target, seed `2166861301`: a module with a tuple in a tuple's rest does not type-check.
14. Typed-emit soak, scriptc target, seed `3785786686`: nor does one with a tagged union whose members share a key.
15. End to end on Windows: every build stops at start with `fileName should be normalized and absolute`.

A longer local soak found one more:

16. Typed-emit soak, scriptc target, seed `1857628881`: a batch of params with an object slot does not type-check.

A fifth gate run, after a rebase, found one more:

17. Generated code soak, gate seed `0xafa7a44`: `instanceof RangeError` is reported as a check on a user class.

A sixth gate run found one more, and a probe of its class in real scriptc binaries found four beside it:

18. Typed-emit soak, scriptc target, seed `2248658555`: `Type '42 | undefined' is not assignable to type '42'`, for an
    optional key of an object nested in a tagged union arm.
19. A native binary throws `null is not representable in the target union` when it encodes or copies a `null` in
    `{d?: Date | null}`, or copies one in `Record<string, string | null>`.
20. `{t?: [Date] | null}` does not compile typed: the copied tuple reads as `string[]`.
21. A native binary throws `expected null | array at $, got number` when it decodes `{b?: [number, Date?] | null; h:
    ([Date] | null)[]}`.
22. scriptc refuses a `typeof` on a keyed read when the value has several arms.

Two more gate runs found one each:

23. Non-data soak, seed `1160126161`: `validate<T>` accepts a value that `validate<DataOnly<T>>` refuses.
24. Static docs site build: the site is built, then `podman cp` finds no `/app/.output` in the container.

The run after them was green. Two longer typed emit soaks (seeds `0x7d19c3`, `0x3b61f07`) still found three:

25. `Set<{}>`: the unknown keys clone names a loop variable it never reads, which strict type checking refuses.
26. TE5 reports the plain error a fixed-length tuple throws when its rest list is no list.
27. The typed emit soak passes its tests, then fails on 193 stray `Cannot mock never type.` errors.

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
7. The product is wrong: the empty list has no type, and a nested function reads it.
8. The product is wrong. A type's id spelled every path through the type. `DataOnly<T>` over a class that names itself
   is 12 levels deep, so the text multiplied at each level. The same happened to models that all refer to each other:
   the walk took every path, so 8 of them took 1.5 s and 9 took 11 s.
9. Our download scripts gave up on the first failed answer.
10. The oracle is wrong: it found leftover cast parens with a text pattern, which the property name `');f();('` broke.
11. The test is wrong: 60 random draws miss one of 7 kinds in about 1 run of 200.
12. The product is wrong, and it is older. In a recursive builder, a tuple with a `rest` that the recursion runs through
    became a plain array, so `[N0?, ...string[]]` accepted a string in the first slot.
13. The product is wrong: the rest items are spread into the literal, where TypeScript expects no type, so a `[B]` item
    came back as `B[]`.
14. The product is wrong: each member of a tagged union has its own arm, but the shared key was encoded with the code of
    every member, so the arm read fields its own type lacks.
15. The product is wrong: reading the tsconfig and the configs it extends passed on the Windows path with its
    backslashes. Windows is only tested in the gate, and last passed before that code was added.
16. The product is wrong: a slot of a batch may hold `null`, and the helper that writes the slot reads it with no null
    check in sight.
17. The oracle is wrong: main began to emit that check, so a full stack is not taken for bad JSON text. `RangeError` is
    a JavaScript built-in, as `TypeError` is, which the oracle already takes.
18. The product is wrong: TS narrows no read through a cast, so the value takes a `!`.
19. The product is wrong: scriptc checks a `!`, and throws when the value is `null`. A value that may be `null` is read
    bare where its own guards narrow it, and by a cast where it is only copied.
20. The product is wrong: a hoisted helper has no declared result, so the copy a union arm returns is cast to its type.
21. The product works around a scriptc bug: `new Array(n)` with an untyped `n` takes it as the first item. The length is
    cast to `number`, listed as `untyped-list-length`.
22. The copy of a union reads its value into a local first.
23. The oracle is wrong: it removes the members `DataOnly<T>` drops before it compares, but skipped values inside a union.
    It now follows the one arm the value fits.
24. Our script copied from a container that had just stopped, whose disk podman unmounts in the background. The most
    likely cause, not reproduced here. The build now runs inside a container that stays up until the copy is done.
25. That loop now names its variable the way every other loop does, `_e0` when unread.
26. The check was wrong: that error is plain on purpose, so a client with outdated type data sends the call again. TE5
    takes that one error, and only where the changed spot was a rest list.
27. A mocked `Promise<never>` rejects as it should, and JSON drops it, so nobody awaits it. The lane's helper missed a
    promise inside a promise's value and one left by a mock that fails halfway. The lane now ignores that one error, and
    any other stray error still fails it.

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
- **Typed functions**: main fixed the optional param meanwhile, a generated param is never optional now. The seed stays
  pinned.
- **Typed key lists**: the list is written `const k: string[] = []` in typed output. The JavaScript is unchanged.
- **Ids of types that refer to themselves**: main fixed the time and the length of these ids first, so its code stays (each
  type is walked once, an id over 64 KB becomes a digest). Added on top: a union the walk builds itself inside a cycle is
  shortened like a written one, or one type could get two ids near that length. Which form an id
  takes depends on the type alone, so two spellings of one type still share an id. Shorter ids do not
  change, except in a cycle holding an intersection: `{x: string} & {y: B}` now shares the id of `{x: string; y: B}`.
  A tuple merge asks if two slot types are one type. Inside a cycle that answer followed the walk, so `[A] & [B]` of two
  equal types could become `never`. One function now answers from the two types alone, for the id and the projection.
- **Overrides on two types that refer to each other**: found on the way, older. The second one could be dropped, and the
  ids then followed the order they were written in. Each override key is now computed on its own.
- **Downloads**: drizzle's test suites come from the file host that failed the gate, and now retry through the same helper
  the uWebSockets.js download uses.
- **Typed-emit oracle**: a `URL` refusing exactly the text the oracle wrote is not a crash. Any other throw still is.
- **Typed-emit oracle, cast parens**: it found the parens a removed cast leaves with a text pattern, which a property named
  `');f();('` broke. It parses the code now.
- **Hostile request lane**: the test wants every kind of attack to fire, but drew 60 at random, so about 1 run in 200
  missed one. It draws 300.
- **Recursive builders**: a tuple keeps its slots. Labels and format rules are taken off the tuple, its slots are
  filled in, and they go back on. This replaces the code that rebuilt a labelled tuple slot by slot, which also dropped
  `null` from an optional slot.
- **Typed rest items**: the item function names its result type. The JavaScript is unchanged.
- **Typed union arms**: an arm encodes a shared key only as its own member declares it, and leaves out a key that member
  holds only as `void`.
- **Typed batch slots**: a read of a slot that was checked for `null` asserts it, as optional slots do.
- **Windows paths**: the tsconfig path is written with forward slashes before it is read.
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
- An empty key list has its type, both call shapes.
- 14 models that all refer to each other, and a 24 level chain: twins written in another order share an id, a changed
  leaf changes it, both call shapes. An override on one model reaches the ids of the others.
- Nineteen pairs of one type written two ways, with the length limit moved from 65 (a digest) up: same id and same nodes, both call
  shapes. A walk refused as too deep leaves nothing behind for the next type. An id clash names a member of a long type.
- Random types that refer to each other, each spelled three ways and entered from several types at four length limits:
  one id per type, a new one after a change. 12 seeds in the suite, over 100 run once by hand.
- Cycles whose merges compare equal types, each type asked for first once: same ids, and `never` keeps its own node.
- Two overrides on two types that refer to each other, in either order.
- A step count: 8 such models need under 100 steps, where every path took 14000.
- A union arm reads only its own member's fields. Rest items name their result type.
- All eleven fuzz seeds pinned, plus the shrunk class shapes as fixed cases.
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
