---
type: feature
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# Generated mocks part 1: the mock family, its typed signature, pure draw helpers, and every atomic kind

## Size

Final size: as sized.

`complex`: one PR across Go and TS. It adds a new generated function family (an operation, a cache module, an emitter,
a signature row, a resolver demand), the public marker name `'mock'`, a set of pure draw helpers in run-types that
`MockRandom` itself then uses, the same-values checker, and a runtime switch in `createMockDataFn`. The atomic kinds are
small. Most of the work is the shared design that parts 2 to 10 build on.

## Problem

`createMockDataFn<T>()` runs a runtime interpreter (the mock walker). No generated function exists for mocking, so a
strict scriptc build of any code that mocks fails (umbrella, "Why"). This part starts the generated family and fixes
the contract every later part extends. When it is done, an atomic type is mocked by a small typed function per type,
and every other type still runs on the walker:

```ts
// <genDir>/types/... for createMockDataFn<string>(), TS emit (sketch: the names are the build's)
const rndString = utl.getPureFn<...>('_rt:…')!, rndInt = utl.getPureFn<...>('_rt:…')!;
return function mk_x_str(c: MockCall): T_str {
  const length = c.o.stringLength ?? rndInt(c.r, 1, c.o.maxRandomStringLength);
  return rndString(c.r, length, c.o.stringCharSet || c.d.stringCharSet);
};
```

The same seed gives the same value as the walker.

## Context

### Preconditions

Both are bug fixes with their own PRs, merged before this part starts (owner, 2026-12-26: "fix the found bugs first, then
start other parts"):

- **The walker's known wrong values are fixed.** "The walker" in this todo means the walker after those fixes, and parity
  is with that one. One of them meets this part: `maxMockRecursion: 0` means the same as 1, so only types that recurse
  react to the option.
- **Mock sites keep their format transform.** Two bugs lost it: from three reflected types in one generated module, every
  site got the first site's dependency list, and a type that another file reflected first had its second list skipped.
  Each site now registers its own list, whatever the module holds and whichever file runs first. The `mk` entry travels in
  that same list (blocker 2). Without the fix, a site would lose its `mk` entry and stay on the walker with no error.

### How mocking works today

- `createMockDataFn<T>(valOrSchema?, options?, id?)`. Its trailing `id` is an `InjectRunTypeId<T>` marker: the build
  injects the run type graph entry of `T`. The factory merges the factory options over `defaultMockOptions` once. Each
  call merges the call options, sets the random source (`new MockRandom(seed)` when a seed is given, else the shared
  native one), then runs the walker (`mockRunType`), or the invalid walker when `invalid: true`.
- What the walker does for each atomic kind, in draw order (every draw is `MockRandom.float()` under the method):
  - string: `random.string(o.stringLength ?? random.int(1, o.maxRandomStringLength), o.stringCharSet || stringCharSet)`:
    one length draw, then one `int` per character;
  - number: `random.number(min, max)`, where min and max come from the hook's bounds if any, else `o.minNumber` /
    `o.maxNumber`. Undefined bounds take the method defaults 0 and 10000, and min > max throws;
  - bigint: `random.bigint(o.minNumber, o.maxNumber)`. boolean: `float() < 0.5`;
  - symbol: `random.symbol(o.symbolName, o.symbolLength, o.symbolCharSet)`: with no name, it draws a string of a random
    0..30 length;
  - any / unknown: `random.any(o.anyValuesList)` = `list[int(0, list.length - 1)]`, where an undefined list means the
    default pool (a parameter default);
  - enum: `values[o.enumIndex ?? int(0, n - 1)]`. An empty enum throws `Cannot mock enum without values.`;
  - literal: the literal value, no draw. null: `null`. undefined and void: `undefined`. never throws
    `Cannot mock never type.`;
  - template literal: the texts, with each placeholder drawn in order (literal → `String(lit)`, number → number draw,
    bigint → bigint draw, string / any / unknown → the string draw, any other kind → `''`);
  - **an option can be present but undefined.** The merge is a plain spread, so `{mock: {anyValuesList: undefined}}`
    erases the default, and a partial slot bag (part 2) lacks it. The walker then falls back per draw, through
    `MockRandom`'s parameter defaults or its own `??` / `||`. For the options atomics read:

    | option undefined | the walker's answer | kept in generated code by |
    |---|---|---|
    | `anyValuesList` | the default pool | `?? c.d.anyValuesList`, the context's default bag (Design) |
    | `maxRandomStringLength` | `int(1, undefined)`: a length of 1..10000 | the int helper's own default |
    | `minNumber`, `maxNumber` | 0, 10000 | the number and bigint helpers' defaults |
    | `stringCharSet` (or `''`) | the default set | `\|\| c.d.stringCharSet` |
    | `symbolName`, `symbolLength`, `symbolCharSet` | a drawn name, 0..30 long, the default set | the symbol helper's defaults, `?? c.d.stringCharSet` |
    | `enumIndex`, `stringLength` | a draw | `??` in the generated code |

  - before the kind switch, a hook's `value` wins, and a node with a format annotation asks the registered format
    mock first. After the switch, a formatted node runs its `fmt` transform.
- Recursion: `mockRunType` counts the node's occurrences on its stack. A count above 1 shrinks the options, and one
  above `maxMockRecursion` (0 counts as 1, undefined is no cap) ends the walk. An atomic root always has count 1, so the
  option never changes an atomic mock. Generated atomic code does not read it, and the dispatch has no condition on it.
- A mock site already carries a demand beyond the graph. The resolver gives every `createMockDataFn`-shaped site (a
  signature with a `CompTimeHints` options slot) the plain `fmt` (formatTransform) entry of its type. The entry rides
  the facade's soft deps, an entry the emitter dropped becomes a missing stub, and the walker finds the transform at
  run time with `getRTUtils().findRTForType('fmt', id)` (memoised, keyed by family tag and type id). Re-check: the mock
  format transform demand in the resolver's scan, and `reflectionSiteDemandKeys` in the runtype entries.
- `isMockOnlySite` (the resolver's mock-site format checks) recognises a mock site by exactly one demand, the `fmt` one.
- Generated code reaches shared helpers through `ctx.UsePureFn(<purefnids constant>)`. That hoists one
  `utl.getPureFn(id)` per factory, typed in TS emit by the pure fn entry's own binding, and records the dependency, so
  the build serves the body. Built-in pure fns live in run-types files named `*-pure-fns.ts`. Their ids (`_rt:<hash>`)
  are generated twice by `pnpm miondevx core codegen builtinpurefns`: Go constants in `purefnids` and
  `pure-fn-ids.generated.ts`.
- Pure fn bodies may use `Math`, `Symbol`, `BigInt`, `Array` (an allowlist) and call methods on their arguments. They
  reach other pure fns only through `utl.getPureFn` inside a factory.
- A pure fn's typed text keeps a run-types type only if the type is in the run-types type-name list
  (`runtimeTypeModules` in entrymodules) and declared in the marker package. Otherwise a class it names prints as
  `any` (an alias or interface is copied in instead). Re-check: `publicRunTypesName` / `localName` in the pure fn typed
  text copier.
- The visitor contract (`ts-go-runtypes/AGENTS.md`, `docs/done/feature-visitor-contract-test/`): an emitter's kind
  switch is a `...Visitor` labelled `//mion:visitor <RowTest>`, with every kind, no `default`, and `panic` after. The
  family emitters share `TestFamilyEmitters_EveryKindHasARow` (one column per family, one row per kind, run through
  the walker's front door). A switch over a few kinds is labelled `//mion:kind-subset`. The template placeholder regex
  helper in validate (`spanRegexPattern`) is the precedent.

### The families, compared (umbrella: "model it on the closest existing family")

A mock builds a fresh value of type `T` per node, with nested types calling each other, and no input value.

- **Picked: `removeUnknownKeys` (`ruk`).** It builds a fresh value typed `T_<id>` (signature `(v: T_<id>) => T_<id>`,
  "a typed T_ copy"). It covers every kind in one visitor. A nested type is an expression call
  (`EmitDependencyCall` returns `child.fn(v)`, never a mutation). Its typed body declares its locals and literals with
  their T types (object copies write their own type). Its tests are the family grid column, the typed-body tests and
  the kind rows. The mock family takes the same pieces: one emitter file, an expression dependency call returning the
  child's value, values typed `T_<id>`, the same test homes. What differs: the input is the mock call context, not a
  value of `T`, and there is no sharing of non-data.
- Rejected: `prepareForJsonClone` (the umbrella's example, an encoder). It builds a new value, but of the wire type
  `W_<id>`, with JSON concerns (bigint to string, the absent marker, class handlers owning the wire).
- Rejected: `restoreFromJsonClone`. It builds `T`, but reads a wire input under decoder guards (MustValidateJson) and a
  typed wire walk.
- Rejected: `formatTransform` (writes in place), `validate` / `validationErrors` (return a verdict), `jsonSchema` (root
  only, built at build time: the rejected "print values at build time" option).

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond what the umbrella describes. A bug fix found on the way is only the
   smallest fix for that bug.
2. Anything else found (a bug, a doubtful logic case, a new design, a wider refactor, a breaking change): describe it
   to the owner with a tiny example and do not build it.
3. Seeded mock output: say up front whether it changes (`mockSeed.test.ts` pins the draw order), and wait for the
   owner's OK. **This part changes no seeded output** (design below).
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test).

### Other decisions already taken (umbrella)

- One generated family, typed from the start (no `any` / `unknown` in the TS output), with JS and TS printed from one
  code node tree. `createMockDataFn<T>()` keeps its public shape. The walker is deleted in part 10, and until then
  `createMockDataFn` runs the generated function when one exists and the walker otherwise.
- Owner, 2026-12-26: **mocking gets a public marker like the other functions, `InjectTypeFnArgs<T, 'mock'>`.** A helper
  around `createMockDataFn` declares it. It is added here, so no later part has to change how a site is marked. The error
  for a helper that declares only `InjectRunTypeId<T>` comes in part 10, with the walker's removal.
- Random draws move to pure registered helpers, so generated code calls typed functions and keeps one draw order.
- A clear check proves that generated functions and the walker give the same values (same seed, options and sequence),
  for every migrated kind and the random types of the fuzz lanes, until part 10 (owner, 2026-12-26).
- No duplicated functionality at the end: no second copy of a draw that exists only to sit beside another (owner,
  2026-12-26).
- Parts in order: atomics (this), arrays and tuples (2), objects (3), unions (4), recursive (5), native types (6),
  formats (7), hooks (8), invalid mocks (9), delete the walker (10).

### In flight elsewhere

PR #928 edits the restore emitters, `accessors.go` and the format count rules. This part touches none of them. It
changes the families list, the operations registry, the cache modules, the signature table, the module renderer (one
option, below) and the resolver's mock site demand. Whichever PR is green first merges, and the other rebases. This
part plans no disk cache format bump (blocker 8). If one turns out to be needed, it is main + 1 at merge time.

## Blockers

**1. A type the family does not cover yet must fall back to the walker silently.** Today a node whose emitter answers
`CodeNS` turns its entry into an alwaysThrow factory and reports a diagnostic (`internal-kind-not-compilable` when the
family has no code). That is wrong for "not generated yet": the user would see a throw or a warning for a type that
mocks fine today. Solution: one family option ("partial coverage": a kind with no arm yet leaves no entry). With it on,
an unsupported compile returns no entry and no diagnostic. A parent in the same family that calls the missing child
is dropped by the existing dangling-dep cascade, and the site's soft dep becomes the missing stub (the `fmt`
precedent). The runtime then finds no `mk` entry and runs the walker. Part 10 removes the option. `Supports` answers
true for every non-nil node, so the walker's "unsupported child is a noop" dependency path never hides an uncovered
child.
Rejected:
- a whole-graph coverage check inside `Supports`: `Supports(rt)` gets no ref table, so it cannot see the children;
- demanding `mk` only for covered types in the scan: the scan computes demands before the node graph is complete, and
  named children would still need the same answer;
- the alwaysThrow path with a new mock diagnostic: a new user-visible diagnostic for an internal seam (rule 2).

**2. The site has no way to ask for the mock function.** `createMockDataFn` declares `InjectRunTypeId<T>`, which asks
for the type graph only. Today's extra `fmt` demand hangs on the shape of the signature (a `CompTimeHints` options slot
and one marker), so a helper with two markers never gets it. Solution: `createMockDataFn` and every helper around it
declare the marker `InjectTypeFnArgs<T, 'mock'>` (Design, "The marker"). The build injects **the same entry as today**,
the type's own one, and its dependency list brings the `mk` entry beside `fmt`. The runtime finds it with
`findRTForType('mk', id)`. A schema whose id has no `mk` entry simply runs the walker.
- Why the type's own entry and not `mk` itself: the walker needs the graph until part 10, hooks and registered format
  functions need it for good. And a kind with no code yet gives a missing stub, which could not carry the graph.
- **What a mock site loads is one list in the resolver**, the same for `createMockDataFn` and for a helper. Later parts
  add or drop a line there and never touch the marker: part 9 adds the invalid mock (`mi`), so `invalid: true` works
  inside a helper too, and part 10 drops `fmt`.
- `isMockOnlySite`, now `isMockSite`, asks "does the site inject the type's own entry and demand functions?", in place of
  matching one exact demand. Otherwise every mock site loses its format diagnostics here, and again in each part that
  changes the list. It counts beside another function too: `'jsonEncoder', 'mock'` checks no sample but the mock's. Beside
  `validate` both report the same problem, and the build keeps one. `reflectionSiteDemandKeys` takes every demand flagged
  `LoadedByTypeEntry`.
- *Proof.* With the `fmt` demand: static, value and schema calls, a helper, a helper with two
  markers, and `'validate', 'mock'` in both orders each get the right entry and list, in all three module modes. The
  existing Go tests of the resolver, the entry modules and the source rewrite pass unchanged, but for the pinned count
  of operations (blocker 6).

Rejected:
- the options slot as the signal, as today: a helper that takes no options would have to declare one, and a helper with
  two types cannot say which of them it mocks (owner, 2026-12-26);
- a second marker parameter next to `InjectRunTypeId<T>`: every helper would forward two handles for one mock;
- `getRTFunction<'mock'>`: the raw function takes an internal context, so it stays out of reach.

**3. A pure fn signature naming `MockRandom` prints `any` in typed output** (Context, last pure fn point). Solution: add
`MockRandom` and the mock call context type (below) to the run-types type names. That is a code node type name, plus
an entry in `runtimeTypeModules` for the module `@mionjs/run-types/mocking`. Pure fn rows and generated entries then
import them by name. Rejected: a structural `{float(): number}` parameter. It needs no import, but under scriptc a call
through a structural type is less likely to stay static than a call on the class.

**4. One copy of each draw, shared by `MockRandom` and generated code.** Generated code needs the draw as a pure
function, and `MockRandom` stays public for good (user format functions and hooks receive one), so its methods need the
same arithmetic. Solution: **the method's body moves into the pure function, and the method calls it.** The precedent is
`credit-card-pure-fns.ts`, whose exported functions (`luhnCheckDigit`, `getCardNetworkRules`) read a pure function from
the registry for ordinary code. Here the methods of `MockRandom` read the registry themselves. One side effect: a
subclass that overrides `int` no longer changes `number`, `bigint`, `string` and `symbol`, one that overrides `float` does.
- *It works in a consumer build.* Only the files listed in `BUILTIN_FILES` of `scripts/core/hollow-builtin-purefns.mjs`
  lose their bodies in `dist`. The draw file stays off that list, like the card file, so the bodies are always there,
  mk entry or not. Update that script's comment, which names the card file as the only one left whole.
- *It works in a scriptc build.* Probed with scriptc 0.5.1, a class whose methods call two registered draws this way:
  same output as Node, the draws and the class methods compile typed, and no dynamic function is added (47 with or without
  the draws, all in the entry code every pure function already brings).
- *Speed*: 5 million `int` draws take 100 to 119 ms through the registry, 99 to 102 ms with the arithmetic in the method.
- *Size*: about 1.0 KB minified, 0.5 KB gzip, for the 6 draws of this part, only in apps that import the mocking entry.
  An app that runs an `mk` function also gets that function's draws as cache modules, so those bytes ship twice there
  (the card functions do the same). It is one source, under one id.

Rejected:
- a second copy kept equal by a test: against the owner's rule;
- the pure function calling the method (`(r) => r.int()`): one copy too, but then the pure function does nothing and
  generated code would call `c.r.int()` directly, against the umbrella's pure helper decision;
- registering a named module function that the method also calls: the compiler takes only an inline function there
  (`purefn-not-inline`).

**5. Enum and template literal values must type in TS emit.** Checked with `tsc --strict --noUncheckedIndexedAccess
--exactOptionalPropertyTypes`:
- a plain string literal is not assignable to a string enum (`const s: S[] = ['a']` fails with TS2322);
- a per-value cast `'a' as T_s` compiles for string, numeric and mixed enums;
- a concatenated template string compiles with `as T_t` (string narrows to a template literal type by cast);
- a bigint literal `12n`, a `throw` in a `never` function, `undefined` for `void` and `Symbol(...)` for `symbol` all
  compile as typed returns;
- `ev[i ?? draw()] as T_e` compiles over a typed list. Not `!`: with `enumIndex` past the end, a scriptc build ended the
  whole program there, and the cast makes it a normal error.
Solution: the enum list is one hoisted, typed declaration with per-value casts in TS emit. The template result is
cast once to its `T_<id>`.

**6. A family needs rows in shared tables, or gates fail.** Each of these, found by reading:
- the operations registry: `FnKey: 'mock'`, so the marker can name it, but `Public: false`, a `Doc`, `Factory:
  createMockDataFn`. The precedent is `classSerializerReg`. Non-public rows stay out of the catalog, the
  `JIT_FUNCTION_IDS` mirror, `getRTFunction` and overrides. The fn hash test re-checks the 4-character length and pins the number of operations;
- `CacheModules` (tag `mk`): `gen-ts-constants` and `gen-fn-hashes` regenerate the TS mirrors;
- `Families`: the count test goes 26 → 27, and validate stays the last row;
- the signature table (`TestTsSignature_EveryFamilyHasARow`);
- the JS `familyMeta` table, keyed by family tag, has a coverage test (`familyMetaCoverage.test.ts`) and falls back to
  identity silently when a tag is missing. The `mk` row names the family's one argument. Its noop is never used,
  since a mock is never a noop: make it throw;
- the family-wide Go checks that loop over `Families` (spacing, tree, print, lifetime, user strings, dropped work, noop
  agreement): they run over the new family as is;
- `TestNonDataAgreement_RootThrowsWithItsOwnCode`: the mock family has no root codes (it mocks a symbol root as the
  walker does), so it joins that test's no-root-code list, with that reason;
- `TestNestedDiagCorpus_CoversEveryFamily`: a row, or a `corpusExempt` entry with its reason (the mock family emits
  no diagnostics in this part; mock sites keep their format checks in `mockSiteFormatDiagnostics`).

**7. The family must never be typed loose.** The walker relaxes some typed bodies to `any` (`useLooseInner`). For the
removeUnknownKeys body form, that happens when anything reachable is non-data, a `symbol` root included. Solution: the
mock family keeps no loose fallback. Use the family options' default (no typed body form) if that already types the
inner function from the signature, else add one form whose loose answer is always false. A kind that cannot be typed
yet answers `CodeNS` and stays on the walker (blocker 1).

**8. Disk cache.** The new tag writes new files (`<type>/mk.json`), and no existing family's bytes change, so
`FormatVersion` stays. A type with no code writes no file. A parent that calls one writes its own right code, and is
dropped while the child is missing. If the build finds an existing tag's persisted
bytes changing, bump to main + 1 (coordinate with #928).

**9. Draw order.** Seeded values depend on the exact sequence of `float()` calls. Solution: the generated code calls
helpers in the walker's order, with the same arguments the walker passes to `MockRandom`.

None found for: bundle size (mock entries are demanded only by mock sites, and the helpers sit in the mocking subtree),
the wire.

## Design

### End state of this part, and the contract later parts build on

**The family.** Operation `mock`, cache module tag `mk`, one emitter modelled on removeUnknownKeys, registered in
`Families`.
- `Args()` is one argument, the mock call context `c`. It is the walker's accessor, so the existing accessor machinery
  (child accessor, locals, hoisted context functions) carries a per-node context down. A later part that needs
  different options for a child (tuple slot options, nesting shrink, recursion decay, a hook cursor) sets a child
  context through the child accessor. It never adds a parameter.
- `EmitVisitor` returns an expression (`CodeE`) or a self-returning block (`CodeRB`), never empty code and never `CodeS`.
  The walker would return the first argument after a statement body, which for a mock is the context.
- `EmitDependencyCall` is an expression: `child.fn(<context for the child>)`.
- `IsNoopType` is always false, and `Finalize` never answers noop.
- `DiagCodeFor`, `DiagCodeForLeaf` and `DiagLabelForLeaf` answer `""`. `EmitConstraints` returns its base (part 7
  adds formats). `IsRTInlined` delegates to the default. `EmitCircularGuard` is never armed (no option forks it).
- The family option "partial coverage" (blocker 1) is on.

**The typed signature.** `(c: MockCall) => T_<id>` in TS emit, `function mk_…(c)` in JS emit, from one row in the
signature table: input = the context type, inner argument = the context type, result = the value type, not loose.
- The context type is an interface in the mocking subtree, exported type-only from `@mionjs/run-types/mocking`.
  It is `MockCall`, marked internal in its doc comment.
- Part 1 fields:
  - `r: MockRandom`, the random source, one for the whole call. The one exception comes with part 2: a `tupleOptions` /
    `paramsOptions` slot bag that sets the internal `random` option gets it for that slot, as in the walker
    (`mergeChildOptions`). At the root, `createMockDataFn` always sets the source itself;
  - `o: MockOptions`, exactly the options bag the walker holds at the node, undefined options included. Defaults are
    never filled into it, as a slot bag or a hook would then see a different bag than today;
  - `d: MockOptions`, the default options (`defaultMockOptions`), the same object in every context, slot bags included.
    It is read only where the walker falls back to a default constant. So the default pool and the default character set
    keep one home, `constants.mock.ts`.
- Later parts add fields, each decided in its own plan: a collection nesting count (part 2), recursion state (part 5),
  a bound hook with its cursor (part 8). The generated signature never changes. Atomic bodies read only
  these three fields, so adding a field changes no atomic output.
- Rejected: positional parameters `(r, o)` (each later need appends a parameter, changes every entry and bumps the
  cache format). Also rejected: `ResolvedMockOptions` as the parameter (it carries the walker's `hookCursor: unknown`
  and an optional `random`).

**Random helpers.** One pure registered helper per `MockRandom` draw that generated code needs, in a new
`*-pure-fns.ts` file in the mocking subtree (listed in run-types' `sideEffects`, like the format mock modules, and
**not** in the hollow list). Part 1: int, number, bigint, boolean, string, symbol.
- **Each is the only copy** (blocker 4): the body moves out of the `MockRandom` method, and the method calls the helper
  through a typed function exported from the same file, which fetches it from the registry at call time (an importer may
  load before the registrations run). `MockRandom`'s public signatures do not change.
- Each takes the `MockRandom` as its first parameter and draws only through `r.float()`. That keeps the native mode
  soundness contract: `Math.random()` is read live inside `float`, so the fuzz harness swap still works. `float` and
  `now` stay in the class: they are the source, not a draw.
- The number defaults (0..10000, a random 0..30 string length) and the throws move with the body. A helper's parameters
  accept `undefined` there, so the method and the generated code both pass a missing value as it is.
- The character set is a required parameter. The method passes its default (`stringCharSet` of `constants.mock.ts`), and
  generated code passes `c.o.stringCharSet || c.d.stringCharSet`, the walker's own expression. A default inside the body
  would be a second copy of the literal, as a pure body reads no import.
- Helpers reach each other through `utl.getPureFn` (string uses int). Generated code reaches them through
  `ctx.UsePureFn`, typed by their bindings.
- The `any` read is `list[int(0, list.length - 1)]` inline over the int helper, with `c.o.anyValuesList ??
  c.d.anyValuesList` as the list. Reading `c.o.anyValuesList` alone would throw when it is undefined.
- **Rule for later parts**: a draw that `MockRandom` or a format mock already has is moved into a helper and called from
  its old place, never copied (date, uuid, regexp, the format generators).

**Atomic arms** (EmitVisitor, one case per kind; a type with a format answers `CodeNS` before the switch until part 7):
- string, number, bigint, boolean, symbol: the walker's call with the same arguments, read from `c.o`;
- any / unknown: the inline pool read above;
- enum: a hoisted typed list with per-value casts (blocker 5), indexed by `c.o.enumIndex ?? int(0, n - 1)`. An empty
  enum compiles to the walker's throw;
- literal: the JS literal through the existing literal quoting (a bigint literal as its checked decimal plus `n`, as
  validate's literal arm does), cast to `T_<id>` in TS emit: a string enum member type refuses its plain string. A `unique symbol` literal answers `CodeNS` (non-data, part 6);
- null, undefined, void: the constant;
- never: a block throwing `new Error('Cannot mock never type.')`, with no build diagnostic (today has none);
- template literal: texts and placeholders concatenated left to right, so the draws keep the walker's order. Texts
  are escaped as user text. The placeholder switch is its own small helper labelled `//mion:every-kind
  TestMock_PlaceholderKinds`. A literal placeholder is written as its JS literal, and JS turns it into text. validate's
  own stringify rule prints 1000000 as `1e+06`, so it is not used. The
  result is cast to `T_<id>` in TS emit, and a missing layout gives `''`, as in the walker;
- every other kind answers `CodeNS` (a later part's arm): object, class (Date, Map, Set, URL, Temporal, user classes,
  non-serializable), regexp, array, tuple, tuple member, rest, object literal, index signature, property, property
  signature, union, intersection, promise, function and the call or method signatures, method, parameter, type
  parameter, enum member, infer, ref.

**The marker `InjectTypeFnArgs<T, 'mock'>`.** Both overloads of `createMockDataFn` declare it as their last parameter,
in place of `InjectRunTypeId<T>`. What a helper writes:

```ts
function fakeOf<T>(id?: InjectTypeFnArgs<T, 'mock'>): T {
  return createMockDataFn<T>(undefined, undefined, id)();
}
fakeOf<User>();

// two types: one marker each
function pair<A, B>(a?: InjectTypeFnArgs<A, 'mock'>, b?: InjectTypeFnArgs<B, 'mock'>) {...}

// several functions of one type: the handles come in the order of the names
function check<T>(fns?: InjectTypeFnArgs<T, 'validate', 'mock'>): boolean {
  const mock = createMockDataFn<T>(undefined, undefined, fns?.[1]);
  return createValidateFn<T>(undefined, undefined, fns?.[0])(mock());
}
```

- **Both call shapes**: `createMockDataFn<T>()` and `createMockDataFn(value)`, a schema included, and the same for a
  helper that takes a value: `like<T>(value: T, id?: InjectTypeFnArgs<T, 'mock'>)`.
- **What the build does.** `'mock'` is the one name that answers with the type's own entry (an empty function id, the
  binding a `getRunTypeId<T>()` site gets) and adds the mock list, here `fmt` + `mk`. In a marker with several names each
  name is judged on its own. Five places skip every site that has a function id: the three that gather the type entries,
  the one that stamps each site's module, and `isMockSite`. They now ask one shared question, "does this site inject the
  type's own entry?", but for the demand list, which reads a flag on each demand.
- **The slot's type.** The handle for `'mock'` is typed like the one of `InjectRunTypeId`, the others as today. In a
  marker with several names that include `'mock'`, the slot is a tuple with one place per name, so `fns?.[1]` has the
  right type:

  ```ts
  type SlotEntry<F> = F extends 'mock' ? RunTypeIdEntry : TypeFnSlotEntry;
  ```

  Checked with `tsc --strict`: a `'validate'` handle given to `createMockDataFn` is a type error, and so is a `'mock'`
  handle given to `createValidateFn`.
- **An old helper that forwards `InjectRunTypeId<T>`** still compiles and still mocks, on the walker or on an `mk` entry
  the program already loaded: same values. The old rule (an options slot and one marker brings `fmt`) stays for it until
  part 10. `CompTimeHints` keeps its own job, reading the literal `mock.seed`, for a site with one marker as today.
- **Typed and scriptc output**: the injected value is the typed entry a `getRunTypeId<T>()` site already gets, so nothing
  new is emitted. The tuple has no optional place, which scriptc would keep as a checked dynamic value.
- The compiler's own errors are unchanged: a name written twice, an unknown name, a call inside a generic body.

**Runtime.** `createMockDataFn` keeps its other parameters and `MockTypeFn<T>`.
- When the factory is created, after the injected entry is registered, it looks up the generated function once with
  `findRTForType('mk', effectiveId)`. The function is typed `(call: MockCall) => unknown` and held as `unknown`
  first, the way `resolveEntryTupleFn` casts.
- Each call merges the options and sets the random source as today. It then runs the generated function with
  `{r: random, o: merged.mock, d: defaultMockOptions}` when all of these hold:
  - a generated function exists;
  - no hook is set (until part 8);
  - `invalid` is off (until part 9).
- Otherwise it runs the walker. Each condition is one line, deleted by the part that takes it over.
- The source comments that say mocking has no per-type function (the `createMockData.ts` and `mockType.ts` headers)
  are updated.

**The same-values check.** `checkSameValues`, one shared test helper in `packages/run-types/test/util/sameValues.ts`,
used by the parity suite and by the type fuzz lanes until part 10:

```ts
checkSameValues(runType, {title, seeds, calls?: 5, options?}): Promise<SameValuesReport>
// SameValuesReport: {title, generated, seeds, calls, draws, difference?, line}
```

- **Two sides, one seed.** Per seed it builds two recording sources: a `MockRandom` subclass whose `float()` logs every
  result. A seeded source draws only through `float()`, so the log is complete. One side runs the walker directly
  (`mockRunType` on the node), the other the generated function (`findRTForType('mk', runType.id)`, called with its own
  context). Both get their own copy of the same bag: the defaults, the options, the source.
- **The sequence.** Each side makes `calls` calls in a row on its one source, so state left by a call shows in the next.
- **Values, strict per kind**: `Object.is` for primitives; symbols by description; own keys (symbol keys by description) and
  their order, an absent key against an `undefined` one; the constructor; array length and holes; `Map` and `Set` entries
  in order; Dates by time; the same shared references and cycles; a throw by its message. A kind it cannot compare is a
  failure, never a pass. A part that generates a new kind adds its comparison here (part 6: Temporal, URL, functions,
  typed arrays, a Promise by its settled value, waited for before the next call: why the checker is async now).
- **Draws**: the two logs must be equal, compared after each call. Equal values from another draw order fail.
- **No `mk` entry**: `generated` is false and nothing is compared. The caller decides: the parity suite fails, the fuzz
  lane goes on.
- **One line per type**:

```
same  Tag: 50 seeds x 5 calls, 1240 draws
DIFF  Tag: seed 7, call 3, at $.name: walker "ab", generated "ba"
DIFF  Tag: seed 7, call 3, draw 12: walker 0.413, generated 0.027 (values equal)
```

- **Allowed differences** are one exported list in the same file, `ALLOWED_DIFFERENCES`: each entry has the part, the case
  it matches, and why the owner took it. **Empty in part 1.** An entry that no longer matches anything fails.
- It calls the generated function directly, so it does not prove that `createMockDataFn` picks it. The dispatch test and
  the fuzz lanes' "really ran" check do that.

**The seam, for later parts.** A kind not generated yet answers `CodeNS` in the mock EmitVisitor. Its grid cell says
`unsupported` (no entry), and the runtime runs the walker for any type that reaches it. A part covering a kind turns
the `CodeNS` arm into code, adds its cases to the parity suite and its comparison to `checkSameValues`, and deletes any
runtime condition it replaces. Part 10 removes the
partial coverage option and the runtime fallback.

The grid cells do not all flip with their part. The grid's container rows (array, tuple, tuple member, object literal,
property, property signature, index signature, union, intersection, and the record / Map / Set shape rows) wrap one shared
"busy" object holding a `Date`, a lowercased string and a string array (`busyRoot`). One uncovered child drops the whole
entry, so those cells stay `unsupported` until the last of them, the format, is generated in part 7. A container part
(2, 3, 4, 6) instead adds its own shape rows over atomic children, `code` for the mock family, with a cell for every
other family. Part 7 flips the busy cells.

**Visitor contract.**
- The EmitVisitor is labelled `//mion:visitor TestFamilyEmitters_EveryKindHasARow`. The grid gets a `mock` column:
  `code` for the part 1 kinds (string, number, boolean, bigint, symbol, null, undefined, void, any, unknown, never,
  literal, enum, template literal) and `unsupported` for every other kind and for the record / Map / Set shape rows.
  The shared row helpers (`rootless`, the non-data `refusedRoot` rows) gain the mock cell.
- `TestEmitVisitor_UnwalkedKindsKeepTheirAnswer` gains the mock family (`CodeNS`).
- The template placeholder helper lists every kind and gets a small row test over every kind as a placeholder kind: code for literal, number, bigint, string, any
  and unknown, and `''` otherwise.
- No package needs a new `visitorcontract.Check` call: both switches live in typefunctions, which already calls it.

### Stages (each leaves the tree working)

0. **Check that both preconditions are on main**, by their tests: `createMockDataFn<string>()({mock: {maxMockRecursion:
   0}})` gives a string, and a file with three mocked formats transforms all three. If one is missing, stop and report it.
1. **Draw helpers.** The pure helpers file, the ids regenerated (`codegen builtinpurefns`), and `MockRandom`'s methods
   calling them. Every existing mocking test passes unchanged, `mockSeed.test.ts` included.
2. **Family skeleton.** The operation, the cache module, the `Families` row, the signature row, the type names
   (`MockRandom`, the context type) under the mocking module, the partial coverage option, the `familyMeta` row, the
   context type export. Every EmitVisitor arm answers `CodeNS`, so no entry renders anywhere. The grid column and the
   family-wide gates go green with every cell `unsupported`. Codegen mirrors are regenerated
   (`pnpm miondevx core codegen all`).
3. **Atomic arms.** The arms above, the grid cells flipped to `code`, the Go typed-output tests. Still no site demands
   `mk`, so nothing changes at run time.
4. **Marker, demand and dispatch.** First the marker, with today's `fmt` list only: the slot type, the signature of
   `createMockDataFn`, the shared question about a site, `isMockSite`. Every existing test passes. Then the `mk`
   demand, the `createMockDataFn` lookup and the dispatch conditions. Then the same-values checker, the
   parity suite and the fuzz fixture's mock site over it, the "really ran" check, the strictest typecheck site, and the
   scriptc suites.
5. **Docs and passes.** The marker page and its example (below), then the simplify-docs pass and the simplify-comments
   pass, each committed on its own.

## Tests

- **Go, grid** (`TestFamilyEmitters_EveryKindHasARow`): the `mock` column as above. Break one row on purpose, watch it
  fail, restore it.
- **Go, typed output.** For each part 1 kind, render the root in TS emit under the scriptc profile and under plain TS.
  Check that the inner function is typed `(c: <context>): T_<id>`, that each pure fn fetch is typed by its binding,
  that the entry text holds no `\b(any|unknown)\b` (the `T_` aliases live in the type modules, not the entry), and
  that the code is an expression or a self-returning block. The model is `TestRenderTypedDepLookups_NestedContainers`'s
  untyped-word check.
- **Go, JS output.** Literal, enum and template texts with quotes, backslashes, `${` and newlines come out escaped.
  A bigint literal that is not a decimal panics, as in validate.
- **Go, seam.** A formatted string, a `unique symbol` literal, an array of strings and an object render no `mk` entry
  and report no diagnostic. A parent depending on a missing child is dropped. The resolver demands `fmt` + `mk` on a
  mock site, and `isMockSite` recognises it. A mock site with a broken format sample still reports its
  format diagnostic.
- **Go, the marker**, static, value and schema calls, in the three module modes: `createMockDataFn` itself, a helper, a
  helper that takes a value, two markers of two types, `'validate', 'mock'` in both orders. Each slot gets its own type's
  entry, and that entry lists `mk`. `'validate', 'mock'` reports a broken format once. A helper with only
  `InjectRunTypeId<T>` gets no `mk`, one that also has the options slot still gets `fmt`. `'mock', 'mock'` and `'mok'`
  report today's two errors.
- **JS, the marker**: the same helpers mock through a real build, JS and typed output, a lowercased string each. The type
  pins (`markerSlotTypes.test.ts`): the tuple's places and length, the two wrong handles above, and that
  `getRTFunction<'mock'>` does not compile.
- **Go, placeholder row test** (above), and the shared gates in blocker 6.
- **JS, one copy of each draw.** Before stage 1, record what each `MockRandom` method gives for a few seeds and a spread of
  arguments (undefined bounds, min = max, min > max, an empty and a one-char character set, a disallowed set, an explicit
  length 0), and keep it as a table test: the moved bodies must give the same values and throws. A second test
  imports `MockRandom` from the built `dist` with no build plugin and no `mk` entry, and draws once from each method, so a
  draw file added to the hollow list by mistake fails (skipped on a tree with no `dist`, like the artifact check in
  `repo-contracts.test.ts`; a test over `src` would not see it).
- **JS, generated vs walker parity**, a new suite folder (a new contract over every node kind, per
  `test/AGENTS.md`). `types.ts`, `index.ts`, `Atomic.ts` + `Atomic.test.ts`, plus a coverage test: every kind has a
  case or a listed reason (here "walker until part N").
  - For every part 1 kind, both call shapes (`createMockDataFn<T>()` and `createMockDataFn(value)`, the marker coverage
    rule), **every case goes through `checkSameValues`** (Design): seeds 1..50, 5 calls each, and option bags
    (`stringLength`, `maxRandomStringLength`, `stringCharSet: ''`, a custom `stringCharSet`, `minNumber` / `maxNumber`,
    `enumIndex` in and out of range, a custom `anyValuesList`, `symbolName` / `symbolLength`), plus every option in
    Context's table present but `undefined`, one at a time and all at once (`{mock: {anyValuesList: undefined}}` must
    draw from the default pool).
  - A case with no `mk` entry fails here. A seam type (formatted string, `string[]`) must have none.
  - Goes into the scriptc `SUITES` list if it compiles, else `JS_ONLY_FILES` with its reason.
- **JS, the checker itself**: it must fail on broken functions. Give it hand-written pairs: two draws swapped, one
  unused extra draw with an equal value, a value that differs only from the third call on, keys in another order, `-0`
  against `0`, `NaN`, a missing own key against an `undefined` one, two throws with other messages, a value of a kind it
  does not know. Each gives the right first difference. A stale entry in the allowed list fails.
- **Go and JS, each mock site gets its own entries** (Preconditions). The fixes' tests for `fmt` are extended to `mk`:
  a file with 3 mocked atomic types finds an `mk` entry for each id, and so does a type that another file reflected first.
- **JS, dispatch.** With a hook and with `invalid: true`, the walker runs (same value as `mockRunType`).
  Without them, the generated function runs.
- **Existing suites, unchanged:** every mocking suite, `mockSeed.test.ts` (including the pinned generator values,
  which are formats and stay on the walker), `mockHook.test.ts` (whose walker-vs-generated comparisons hold only with
  parity), the validation suites' mock passes, and the fuzz lanes `unit`, `types`, `nondata`, `typedemit` and
  `jsonsize`, the last four over the changed fixture (Fuzzing).
- **Strict typed output.** The devtools `compile-cli-ts` test type-checks the emitted TS tree under the strictest
  tsconfig. Add `createMockDataFn<…>()` sites there for a string, a number, a string enum, a numeric enum, a template
  literal, a bigint literal, `never` and `symbol`, and the three helpers of the Design, so the mock entries and the
  marker's bindings are type-checked strict from this part on, in the three module modes (the enums not in `allModules`, see Limits). One scriptc suite calls a
  helper. The
  scriptc suites (`pnpm miondevx core scriptc-suites`, the mocking suites and `validation/Atomic`) keep their pins, none
  raised.

## Docs

Only the marker is new to users. Values and options stay the same.

- Compiler markers guide (`02.runtypes/02.guide/10.compiler-markers.md`): "Wrapping Generated Functions" gets the
  `fakeOf` helper, as a typed file in `packages/private-examples/src/guide/`, and one sentence: a helper that mocks
  declares `InjectTypeFnArgs<T, 'mock'>`. "Turning a Handle into a Function" says that every function can be named that
  way: add that `'mock'` is the exception, its handle goes to `createMockDataFn`.
- The doc comment of `InjectTypeFnArgs`: one line for `'mock'`.
- The guide's generated files table already lists mock functions. Part 10 rewrites the mocking guide page.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

**Today no type fuzz lane would run a generated mock.** The lanes `nondata`, `typedemit` and `jsonsize` draw their values
from `compileType` in `test/fuzz/type/typeFuzzHarness.ts`. It calls `createMockDataFn` by hand, with the entry injected
at the fixture's `getRunTypeId<T>()` site. That site demands no `fmt` and no `mk`, so the walker would answer, silently,
in every part. The lane `types` wires the mock but never draws from it (its values come from the shape generator). The
`unit` and `cloning` lanes do have real mock sites, but over fixed types. Only `behaviour-compare` (base against head)
already has a real site over random types.

**The change (test files only).** In `renderFixture`, the first reflection site becomes a real mock site:

```ts
import {createMockDataFn} from '@mionjs/run-types/mocking';
createMockDataFn<T>();                 // was getRunTypeId<T>();
getRunTypeId<DataOnly<T>>();           // unchanged
```

- A mock site injects the same root entry under the same type id, now with the `fmt` + `mk` deps, and it has no function
  id. So it still counts as the first of the 2 reflection sites the runner expects, and the code that builds `mock` and
  `mockFull` from that entry stays as it is. Every later part is fuzzed with no further change to the fixture.
- Rejected: a third site next to `getRunTypeId<T>()`. Same root, same entry, and the site count and every lookup by
  order would change for nothing.
- `typedemit` renders the same fixture, so it also type-checks the `mk` entries of random types strict, in both targets.
- A mock site reports the format problems of its type at its own line. The per-function checks read only their own
  lines, but check that no lane starts to skip types on it.

**The check that the generated function really ran**, so a lost demand or a wrong dispatch cannot stay green:
- The harness counts root calls of the generated function: it wraps the `fn` of the entry that
  `findRTForType('mk', id)` returns before it builds the mocks, and restores it after (the registry outlives one type).
- New oracle in the runner: when the build served an `mk` entry for `T` and a mock was drawn, the count must have moved.
- The report counts the types drawn that way, and the `nondata` lane asserts a floor, like its strong-oracle floor. In
  this part only atomic roots count: 28 to 31 of 100 types over three seeds (measured with the lane's generator,
  enums included), so the floor is 10%. Each part that covers a kind raises it. In part 10 it is every drawn type.
- One smoke test with hand-written shapes, so the check does not depend on the draw: `string`, an enum and a literal
  each run the generated function, `string[]` and a formatted string do not. Later parts move their
  kinds over.
- Prove it: remove the `mk` demand once, watch the smoke test and the floor fail, restore it.

**The walker comparison on random types.** Until part 10, the runner calls `checkSameValues` on every generated type that
has an `mk` entry, in the `types` and `nondata` lanes:
- The node comes from the graph the lane already has: the harness registers it when it builds the mock, and the runner
  reads it by the type's reflection id, as the `DataOnly` oracle does.
- 3 seeds derived from the iteration's seed, 3 calls each, with the options the lane mocks with (`nonDataTypes` on) and
  once with the plain defaults. A difference is a violation with its line, and replays by the lane's seed.
- It runs before the behaviour tier's early exit for recursive types, so part 5's types join as soon as they have an
  entry.
- The report gives the number of types compared. The floor above covers it.
- A budgeted run prints the line of every type, a normal run only the differences. The budgeted summary gives the total.

The lanes' own oracles (a mock must validate and round trip) run on top. No new lane. `docs/FUZZING.md` and the fuzz
README get a few lines on the mock site, its floor and the walker comparison. In part 10 the comparison goes with the
walker, and the lanes keep generating random values with the same `createMockDataFn<T>()` site, through generated
functions only.

## Out of scope

- Arrays, tuples, tuple members, rest, `tupleOptions` / `paramsOptions`, and the collection nesting count in the
  context: part 2.
- Object literals, interfaces, properties, optional presence, `optionalPropertyProbability`, index signatures
  (including template literal keys, which reuse this part's template helper), and methods: part 3.
- Unions and intersections: part 4.
- Recursion, depth bounds and `maxMockRecursion`: part 5.
- `object` (the `objectList` pool), Date, Map, Set, URL, Temporal, user classes, Promise, regexp, functions, the
  non-data mocks, `unique symbol` literals: part 6.
- Every formatted atomic (registered format functions, generators, the `fmt` transform after the mock): part 7.
- Hooks and the hook runtime condition: part 8.
- `invalid: true` and its runtime condition: part 9.
- Deleting the walker, the partial coverage option and the fallback, the old demand rule, the error for a helper that
  declares only `InjectRunTypeId<T>`, and the docs rewrite: part 10.
- The scriptc strict build of mocking: the scriptc strict feature's part 7, re-planned against this feature.

## Limits

- Only unformatted atomic roots run generated code. Every other type mocks exactly as before, through the walker.
- `MockOptions` still holds `unknown` pools (`anyValuesList`, `promiseReject`). Generated code reads them without
  writing `unknown`, and the `T_` of an `any` / `unknown` type is the user's own `any` / `unknown`. Typing the pools
  belongs to the scriptc strict feature.
- Until part 10, the walker and the generated functions exist side by side, compared by `checkSameValues`. The draws have
  one copy from this part on (blocker 4). The bytes of the draws an app's `mk` functions use ship twice in that app.
- The build reads `mock.seed` as a literal only when the call has a single marker, as today.
- The type of `createMockDataFn`'s last parameter changes. Users only forward a handle there, and both handles fit.
- The context type is a new type-only export of `@mionjs/run-types/mocking`, internal by its doc comment, listed in
  the PR.

- An enum mock site is not type-checked strict in the `allModules` mode: an enum's own type node fails there, mocked or
  not. `declare enum Level {Low = 1}` with `getRunTypeId<Level>()` writes
  `c('KHkT1Ni').indexType = {'family':'A','id':'_enumIdx_number','kind':6}`, and `RunType` declares no `family` (TS2353).
  Reported to the owner. The other two modes check it.
- Two kinds of literal stay on the walker, because the type graph writes them wrong and a right mock would change the
  value (`graphMisspells` in `mock.go`). Both are older bugs, reported to the owner. **They must be fixed before part 10**,
  where the walker goes away; then the check goes too.
  - A text with a bell character, or an unprintable one past U+FFFF: `createMockDataFn<'\x07'>()()` gives `"a"`, and
    `'\u{E0067}'` gives `"U000e0067"`. `quoteJS` in `pkg/cachegen/runtype/module.go` uses Go's `strconv.Quote`, whose `\a`
    and `\U000e0067` are plain letters to JavaScript. Smallest fix: write only those as `\u` escapes.
  - A number that is not finite: `createMockDataFn<1e999>()()` gives `undefined`, the graph cannot hold it. And
    `createValidateFn<1e999>()` throws `Inf is not defined`: `jsLiteralFromAny` in `validate.go` prints Go's `+Inf`.
    Smallest fix: print `1e999` and `-1e999`, as `schemadoc.FormatNumberLiteral` does.
- In a scriptc build, `createMockDataFn<symbol>()()` gives no value, as before: its public type is `DataOnly<symbol>`,
  which is `never`. And `enumIndex` past the end throws there, where JS gives `undefined`.

## Done when

- `createMockDataFn<T>()` for every unformatted atomic kind listed above runs a generated, typed `mk` function. Both
  call shapes, the same values as the walker for the same seed and options.
- A helper that declares `InjectTypeFnArgs<T, 'mock'>` mocks through the same entry as a direct call, alone, beside a
  second marker, and next to other names in one marker.
- Every other type still mocks through the walker, with no new diagnostic, throw or value change.
- The `mk` entries' TS output holds no `any` / `unknown` (Go test), and type-checks under the strictest tsconfig
  (`compile-cli-ts`). The scriptc suites keep their pins.
- The grid's `mock` column, the placeholder row test, the draw table test and the parity suite pass, along with
  every shared gate in blocker 6. Every existing mocking and validation test passes unchanged.
- The type fuzz lanes draw from a real `createMockDataFn<T>()` site. The smoke test and the `nondata` floor prove that
  the generated function ran, and no oracle reports a violation.
- `checkSameValues` finds no difference, in values or draws, for every part 1 kind and for every random type with an
  `mk` entry in the `types` and `nondata` lanes. `ALLOWED_DIFFERENCES` is empty.
- No draw exists twice in the source: `MockRandom`'s int, number, bigint, boolean, string and symbol call the helpers.
- No seeded output changed.
- The simplify-docs pass ran on every touched page and example and the simplify-comments pass on every touched source
  file, each committed on its own.

## Check against main (2026-12-27, `42ff397..b06233f`)

52 commits in the areas. Scope, size, order and owner decisions: no change.

- Both preconditions are on main, their tests pass.
- The walker fixes did not touch the six draws. The option checks run in the merge, before the dispatch.
- Added: the cast on literals and the JS literal for a placeholder (Design). For the placeholder, a test with 1000000, a
  negative number, a fraction and a bigint: the Go test pins the code, the JS test compares that code with the walker.
- Added: a branded template literal collapses to the template and a branded enum member to its literal, so each gets a
  case. A branded enum is a union of its members, so it waits for part 4.
- Added: partial coverage and the disk cache. A cold then a warm build of `string[]` and of a parent that calls a missing
  child. The type with no code leaves no entry, no diagnostic and no file, and the site mocks on the walker. The parent
  keeps a file with its own right code, but its entry is dropped, cold and warm, until the child has one.
- Added: the recording source of `checkSameValues` stays seeded (`isSeeded`, the fixed `now()`), with its own test.
- Added: `'validate', 'mock'` keeps validate's own entry in its slot in the three module modes, and the same marker
  without `mock` keeps today's modules in each mode.

## Owner questions

None left. Owner, 2026-12-26, with the approved parts:

1. **Seeded values stay the walker's**, draw for draw. `createMockDataFn<string>()({mock: {seed: 1}})` returns the same string before
   and after this part. It keeps the generated-vs-walker comparison exact for every later part. The cost is in later parts: they
   reproduce the state the walker keeps on its stack (the array shrink in part 2, the recursion decay in part 5) as context fields.
2. **Template literal types are in this part**: atomic, the same draws, and no later part covers them.
