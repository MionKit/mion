---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-24
---

# Optimise the generated code, part 3: fewer bytes

## Size

`complex`: one PR, mostly in one area (the Go resolver's type function emitters and their node package, plus one small
change to the pure fn index a package ships), but it adds one fact to the code node (a group: "this node is already in
parentheses, or needs none"), changes output in every family, moves many Go pins, and touches typed output that
scriptc compiles. About 15 small changes, most a few lines. Stages 1 to 8 landed in one commit (their pins overlap),
stage 9 in its own.

Final size: as estimated. What differed: the package's pure fn index needed no `compiler` field, constant checks of
array and tuple items are dropped too, two small cases stay (see "Dropped while building"), and the compiled output
cache got a new version number (39).

### Measured per stage

Bytes of body text, after rebasing on part 2 (main at 1cf1b7d): the run-types `code` row (6,896 bodies) and the
rpc-router `scriptc` row (982 bodies).

| After                                                     | run-types `code` | rpc-router `scriptc` |
| --------------------------------------------------------- | ---------------- | -------------------- |
| before this part                                          | 2,376,263        | 305,385              |
| 1 to 3: group fact, parentheses, cast parentheses         | 2,364,825        | 304,271              |
| 4: one statement join rule                                | 2,363,111        | 304,177              |
| 5: root return, joins, newlines                           | 2,356,524        | 303,305              |
| 6: validate checks in place                               | 2,349,476        | 301,641              |
| 7: short spellings                                        | 2,348,955        | 301,640              |
| 8: typed parse locals                                     | 2,348,925        | 301,140              |

27,338 bytes less, 1.2%.

After the review and the rebase on main at 8f30590: 2,371,674 to 2,344,026 (27,648 less) and 305,385 to 301,135.

## Problem

The type functions mion generates (validate, parse, prepare, restore and so on) ship as code: in emit mode `code` each
one is a string that the runtime turns into a function, so no bundler ever minifies it. Every extra byte is paid in
every bundle and every disk cache. The move to a node tree kept odd output on purpose, so the output carries bytes no
reader needs:

- a `;` after a block, `if (…) {…};`, and a space before the root's `return`, `…; return v`;
- newlines: between hoisted lines, all through the validate bodies, doubled after a tuple's rest loop;
- parentheses around something already in parentheses, around a single read or call, and around a whole condition
  or returned value: `if (!((typeof v.rec[k0] === 'object' && …)))`, `(((ctxFn0(el0))) || …)`;
- in plain JS, the parentheses of a cast TypeScript needed: `(v)` printed from `(v as any)`;
- a local declared only to be read once on the next line, `const r0 = typeof v[0] === 'string';\nif (!(r0)) return
  false;`, `const _r=[-1, _o];return _r;`, `const mv0 = me0[1];m0.set(mk0,f(mv0))`;
- a package's pure fn index writes `"runTypesNames": []` on every typed row that names no run-types type (45 of
  46 rows of the run-types package's own index, about 1.3 KB of its 11 KB);
- a longer spelling where a shorter one exists: `_r['a'] = …` where `_r.a` works, `; continue;}` at the end of a
  loop, `const a0 = [];for (const e0 of v) a0.push(null);return a0` for a Set whose items all encode to `null`.

After this part none of those shapes is written, apart from the cases under "Dropped while building". Behaviour stays
the same; only the text of generated functions changes. Tests, not the byte comparison, are the safety net (owner, on
the umbrella).

## Context

### How the output was built before this part

- One factory tree per type function: a `function g_<key>(utl){<hoisted lines>;<inner function>return <key>}`. The tree
  is printed once as JS and once as TypeScript (types and casts are nodes of their own, printed in TS only). Nothing
  reads printed code back: every decision is taken on nodes (umbrella rule, and the code style rule "never a regex or
  text search to read or change source code").
- A node is a text leaf, a value read (accessor), a hoisted declaration or a reference to one, a typed construct (cast,
  `!`, annotation, function), or glue: text pieces with children between them. A node knows a few facts set when it is
  built: how its print ends (`;`, `}` or other), whether it is a constant `true`/`false`, its guard (`if (c) {…}`), its
  head before a closing `return true`.
- Emitters return a code result: a node plus its shape (an expression, statements, or a block that returns). The
  walker joins children by shape: a statement child gets a `;` unless it already ends in `;` or `}` (the full stop
  rule). A second, older join adds `;` after a `}` too (the end-statement rule), kept only to reproduce the old bytes.
- Locals inside a body are plain names counted per prefix (`r0`, `res0`, `el0`, `rk0`…); only hoisted lines are
  declaration nodes. So a local's reads cannot be counted by a walk today: each change below is decided where the
  local is made, by the emitter that knows what reads it.
- A cast is a typed node with a form: no parentheses, TS-only parentheses around the cast (`(e as T)`), TS-only
  parentheses around the expression (`(e) as T`), or through `unknown`. An accessor's own `Parens()` writes real
  parentheses, printed in JS too.

### What was measured (main at 41916c1)

Measured on the run-types corpus, emit mode `code` (the `run-types/code` row of `pnpm miondevx core output-compare`):
6,289 type function bodies, 2,001,637 bytes of body text. How to re-check: build `mion` from main, run its `compile`
verb on `packages/run-types` with the corpus flags (`--only-data-types=false --emit-mode code`, see the comparison
tool's matrix), parse each generated module with the TypeScript parser, take each entry's body string, wrap it in a
function and count with the parser (empty statements, a parenthesized expression whose child is one too, and so on).
Text counts below marked "about" came from a quick text search over the bodies, for measurement only.

| Case                                                         | Sites   | Bodies | Bytes saved (about) |
| ------------------------------------------------------------ | ------- | ------ | ------------------- |
| space before the root `return`                              | 1,531   | 1,531  | 1,500               |
| `;` after a block (empty statement)                          | 485     | 397    | 500                 |
| class serializer lookup `{ …; …; };` (the above included)    | 280     | 266    | 850 more            |
| newline between hoisted lines                                | 2,728   | 1,388  | 2,700               |
| newline inside validate bodies (rest loop's doubled one: 9)  | 1,481   | about 500 | 1,500            |
| `(( … ))`                                                    | 470     | 401    | 940                 |
| parentheses around a single read or call, `(hUKFA(v, k))`    | 1,159   | 740    | 2,300               |
| parentheses around a whole condition, return, initializer    | 2,568   | 1,678  | 5,100               |
| validate array, tuple, rest loop bind a check to a local read once (`r`, `res`) | about 326 | about 200 | 4,900 |
| `; continue;}` at a loop's end                               | 68      | 62     | 700                 |
| `_r['a'] =` where `_r.a =` works                             | 69      | 29     | 200                 |
| a Set, Map or array whose items all encode to `null`         | 8       | 8      | 150                 |

About 20 KB, about 1% of the corpus. The typed-only cases (scriptc and typed input) are rare in the corpora:
the typed Map parse binding appears in 5 bodies of the run-types `ts` row and 2 of the rpc-router `scriptc` row, the
tagged union index in 2 bodies of rpc-router `scriptc`; the merged union pair `[-1, _o]` is reached only by Go tests.

### Decisions and constraints

- Output may change; tests are the safety net. The heavy end-to-end lane runs on every PR of this feature (owner).
- A change to a type or a cast needs the scriptc suites, with no pinned count raised (umbrella).
- Which file a function or type lands in does not change; pure fn ids do not change (umbrella limits). No case here
  touches either: type function cache keys are not hashes of their body.
- Hoisted lines stay separated by `;`: a hoisted function expression followed by `function X` needs it.

### Neighbour parts

- Part 1 (names first) comes before: the typed parse post check case below names its local before the child is
  compiled, the names-first pattern part 1 brings.
- Part 2 (checks that do nothing or run twice) comes before. It takes the validate Map and Set lines whole (constant
  checks, the `rk0` / `rv0` / `ri0` locals, loops that check nothing) and the Set restore's `v = Array.isArray(v) ? new
  Set(v) : v`, which stays for a key: the write brings a key JSON dropped back as `undefined`. This part does the same local drop in the array, tuple and rest loop, and the newlines part 2 leaves in
  the Map and Set lines.
- Part 4 (hoist per-call functions, share equal hoisted lines) comes after and builds on the hoisted line join this
  part shortens. No overlap: this part changes the separator only.
- Part 3b (whitespace) comes right after (owner decision): every other droppable space and the `;` right before a
  `}`. This part removes only the spaces and newlines its entries name, so part 3b's sweep starts from its output.
- Part 6 (types) comes after: it owns every TS-only byte (casts, `!`, type spellings) and the restore clone's
  `const r0 = {…};return r0;` (owner decision). This part keeps a typed print correct and no longer than today where it
  touches one; it does not shorten types. The 7a cast-parentheses entry stays here (part 6 left it).

## Blockers

**The node's end does not say whether a `}` closes a block or an expression.** Dropping the `;` after `}` is unsafe if
the `}` ends an object literal or a function expression used as a statement (`x = {a:1}` then `if…`). Checked: the
full stop rule already drops the `;` after every `}` of a statement child, and every suite passes, so statement
children never end in an expression brace, except the accessor copy, which now brings its own `;`. Typed nodes (casts,
`!`) report "other", so a statement ending in `{…} as T` keeps its `;`. Solution: the end-statement rule goes and its callers (the flat union's object arm and class
lookups, the statement joiner) use the full stop rule. Any brace that is really an expression shows up at once as a
parse failure in every suite (GC-PARSE runs over the nasty corpus). Rejected: splitting the end class into "block brace"
and "expression brace" now; nothing needs it yet, part 6 owns the per-print end of casts.

**Parentheses are text, so a parent cannot know its child is already grouped.** Wrapping is `"(" + child + ")"` glue
with no fact. Solution: one new node fact, a group. A group constructor returns its child unchanged when the child is
already a group or an atom (a value read, a call, a literal, a name), else wraps it and marks the result a group. A
slot that needs no parentheses (an `if` condition, a `return` value, a `const` initializer, a call argument, an array
or object entry) asks for the child ungrouped and gets the inner node of a group. Every `"(" … ")"` that exists for
precedence moves to the group constructor; parentheses that are syntax (a call's, an `if`'s) stay text. Calls the
emitters build (the dependency call, hoisted function calls, pure fn calls, the unknown-keys helper `hUKFA(…)`) are
marked atoms where they are built. Rejected: a precedence table per operator (much more than the measured cases need);
reading the first and last byte of the print (breaks the rule, and `(a) && (b)` starts with `(` and ends with `)`
without being one group).

**`!` needs a group around anything but an atom.** `if (!(check))` must keep its parentheses for `a && b`. Solution:
the negation asks for the group (atom → `!check`, else `!(check)`), which also removes the doubled pair when the check
is already a group.

**The typed print relies on some of these locals.** The second local of a typed optional tuple slot carries the
member's narrowed type; the annotated `_r` of the merged union pair carries the wire tuple type; the tagged union
tests `uw0[0]` because TypeScript narrows a pair on a stable read (the emitter's comment says so). Checked with tsc 6.0.3: `const idx0 = uw0[0]; if
(idx0 === 1)` also narrows `uw0[1]` (aliased discriminant), for a `const` pair. Solutions per case in the design: the
fixed wire shares one local for the slot and the plain wire keeps two, the pair is returned through a TS-only cast.
scriptc may not narrow through an alias as tsc does: the scriptc suites decide. If one refuses with no pinned count raised, that case is
deleted from the list in this PR with the scriptc error as its reason.

**Many Go pins spell today's text.** The statement shape pins and many family tests compare whole bodies. They are
updated to the new text in the commit of the case that moves them, never loosened to a `Contains`.

**A missing `runTypesNames` was read as "written by an older compiler, types not importable".** Checked: no released
compiler (v0.20.0 is the newest) writes typed rows at all, so no such index exists. A missing list now means the row
names no run-types type; a row naming a type this compiler does not know still reads as untyped, with a warning.

None found beyond these. Checked: no runtime code parses generated bodies (the runtime only calls `new Function`),
the class serializer registry keys on literals not on body text, the disk cache keys on inputs not on output.

## Design

### End state

- The code node has a group fact and a group constructor; negation and the no-parentheses slots use it. The cast of a
  value read for a union's typed input uses TS-only parentheses, so plain JS prints the bare read.
- One statement join rule: `;` only where a statement ends in neither `;` nor `}`. The end-statement rule is gone.
- The root wrap writes `;return v` (`}return v` after a block): no space.
- No generated body holds a newline: hoisted lines are joined with `;`, the validate templates write none.
- Validate tests each check where it is made (`if (!check) return false;` or `if (!(a && b)) return false;`) in the
  array loop, the tuple and the rest loop: no `r` or `res` locals (part 2 did the Map and Set).
- Short forms: the keyed clone writes a safe key as `_r.a` in both object kinds; the restore clone's catch-all arm
  ends `…;}` with no `continue` when it is the last statement; the merged union pair is `return [-1, _o]` (TS:
  `return [-1, _o] as W`); an array whose items all encode to `null` is `v.map(function(){return null})` (no
  parameter, so no unread `_e0`).
- A pure fn index writes `runTypesNames` only when it is not empty.
- Typed parse: a Map entry's key or value that goes straight into its own function is read in place
  (`m0.set(ctxFn0(me0,i0),ctxFn1(me0,i0))`); a typed optional tuple slot on the fixed wire has one local; the tagged
  union arms test `idx0`; a formatted value is named before its type check, so the check and the result read the same
  local.

### The cases, in the order to build them

Each stage leaves the tree working.

1. **Group fact.** Add the group constructor and the ungrouped read to the code node package; mark value reads and
   names as atoms. Unit tests in the node package: a group of a group is one group, a group of a read is the read, a
   slot read of a group is its inner node, both prints agree.
2. **Parentheses in validate and the unions.** Move the precedence parentheses of the validate family (tuple member,
   property, index signature loop, union arms), the grouped union predicate of parse (`(((ctxFn0(el0))) || …)`), the
   object guards and the dependency and hoisted calls to the group constructor; the root `return`, `if` conditions
   and initializers read their child ungrouped. Umbrella entries 5c1 (a check already in parentheses gets a second
   pair) and 5b1b (a grouped union check has extra parentheses).
3. **Cast parentheses in plain JS.** The typed-input union read and the format value read take the cast form with
   TS-only parentheses in place of the accessor's real ones. Umbrella entry 7a (a cast keeps its parentheses in the
   plain JS too).
4. **One statement join rule.** Remove the end-statement rule and its `;` for an empty child; its callers use the
   full stop rule. The class serializer lookup drops its own `;` after its block and its inner spaces
   (`if (ep !== utl.csEpoch()) {slot = …;ep = utl.csEpoch()}`). Umbrella entry 5a1 (`endStatementCode` writes `;`
   after a `}` block and a lone `;` for an empty child).
5. **Root return, joins, newlines.** The root wrap of a statement body writes no space before `return`, and the
   unknown-keys strip's joined clauses follow the same rule. Hoisted lines joined by `;`. The validate templates
   write no newline (the only other source of one), which also removes the doubled one after an embedded rest loop.
   Umbrella entries 5a1 (root statement bodies `…; return v`), 5c1 (hoisted lines `const a = …;\nconst b = …;`), 5a1
   (validate tuple with a rest member, `}\n\nreturn true`), and the Map and Set newlines part 2 leaves.
6. **Validate checks in place.** Array loop, tuple, rest loop: write the check into its `if`, negated through the
   group. New finding while measuring, the same shape part 2 removes from the Map and Set (umbrella 5a2, "validate of
   a Map binds each check to a name and tests it once"). A check that always holds is dropped, so `any[]` is
   `return Array.isArray(v)`, and a `never` item leaves `Array.isArray(v) && v.length === 0`. The same goes for an
   index signature value.
7. **Short spellings in the clones and restores.** Keyed clone `_r.a` for a safe name in an object with an index
   signature too; restore clone index loop: the last arm writes no `continue`; merged union pair returned directly;
   constant array items mapped with no parameter. Umbrella entries 5b1b (the keyed clone writes `_r['a']`…), 5b1b (the clone
   restore's index loop ends its last catch-all arm with `; continue;`), 5b1b (the union clone's object arm builds
   then returns, `const _r=[-1, _o];return _r;`), 7d1 (an array of such items maps with an unread parameter).
8. **Typed parse locals.** Map entry key and value read in place when read once; one local for a typed optional tuple
   slot on the fixed wire; tagged union arms test the index local; a formatted value named before its type
   check (needs part 1's names-first). Umbrella entries 5b1b (a typed optional tuple slot is read twice), 5b1b (a typed
   Map parse binds the entry, then its key and value again), 5b1b (a typed tagged union reads `uw0[0]` into `idx0`,
   then tests `uw0[0] === 1` per arm), 5a2 (typed parse checks a formatted value's type on the read, then names it).
9. **The pure fn index.** Leave an empty `runTypesNames` out, read a missing list as empty. Umbrella entry 5e (a package's pure fn index writes `"runTypesNames": []`
   on every typed row that names none).

Each stage's PR note: bytes before and after on the run-types `code` corpus (the measurement above), and the
output-compare diff summary for that stage.

## Tests

- Go: `go -C ts-go-runtypes test ./pkg/... ./cmd/...`. New pins per stage, in the statement shape pin style (a tiny
  run type built by hand, the family, the exact body): no `;` after the flat union's object block, `;return v` at a
  statement root, hoisted lines joined by `;`, `if (!(… && …)) return false;` and `if (!Number.isFinite(v[i0]))
  return false;` in validate loops, `_r.a` in an object with an index signature, a restore clone loop ending without
  `continue`, the merged union `return [-1, _o]` in both prints, each typed parse case in both prints. Node package tests for the group fact (stage 1). Pure fn index
  tests: a row naming no type has no list and stays typed, a row naming an unknown type reads as untyped; the run-types
  package's own index is read back.
- JS: `pnpm test` on a bootstrapped host (built resolver), which runs the generated code over every suite.
- New generated-code check `GC-TERSE` beside the GC checks (`packages/run-types/test/fuzz/security/generatedCodeOracle.ts`): a
  body has no empty statement, no newline, and no parenthesized expression whose only child is one too. Parsed, not searched. Its
  unit test proves it fires on a broken body; it runs over the nasty corpus in `pnpm test` and in the secgen lane, so
  any later emitter that brings the bytes back fails.
- scriptc suites, with no pinned count raised: stages 3, 7 (the merged union pair) and 8 change casts or typed
  locals.
- The heavy end-to-end lane runs on the PR (umbrella).
- `pnpm miondevx core output-compare`: the diff is expected; the PR explains it per stage. Its `_x` check must stay
  clean (stages 6 and 8 remove locals).

## Docs

None expected: behaviour stays the same. A website page or example that shows a generated function gets its new
output; search the docs content for the shapes this part removes before opening the PR.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

The new oracle runs in the existing secgen lane over generated types: no new lane. The behaviour oracle is the
existing one (every suite and fuzz lane runs the generated functions).

## Out of scope

- Spaces everywhere else (`if (`, ` = `, ` && `, `) {`, `else { … }`), the `;` right before a `}`, and the spaces in
  types (umbrella 6, "types are written with spaces"): part 3b. Measured: about 135 KB of whitespace the parser does
  not need in the 2.0 MB corpus (6.8%), and about 8,600 `;` before a `}` (0.4%).
- `const r0 = {…};return r0;` in the restore clone and parse (193 sites, about 3.3 KB): part 6, with the restored
  object's types (the local carries the type in the typed print).
- Every TS-only byte (casts, `!`, type spellings, TS-only parentheses of a branded read): part 6.
- Checks that are constant or repeated (`const rk0 = true`, `if (true)`), the validate Map and Set lines, the Set
  restore's self-assignment: part 2.

### Dropped while building

- "A Set or Map whose items copy to a constant loops with an unread name" (7d1): 4 bodies in the corpus, all for one
  `Set<undefined>`, which holds at most one item. `new Array(v.size).fill(null)` saves 20 bytes on a type nobody ships.
- "A typed optional tuple slot is read twice" (5b1b), on the plain wire: TypeScript does not narrow the item by the
  list's length, so one local needs a cast on every read, longer than the second local. Taken on the fixed wire.
- A local for the item of an array, Set, rest list or record handed straight to its own function: it carries the
  TypeScript cast, and in place that function would read `v[i0]` through its cast each time. Part 6 owns those types.
- The `(k) =>` of a hoisted key check: the parentheses are needed in TypeScript, 2 bytes in plain JS.

### Entries looked at and not taken

- "A check repeats a long read, `v.a.b[i0].length >= 2 && v.a.b[i0].length <= 5`" (5b1a): 12 checks in the corpus,
  nearly all on `v` or a one-step read, where a local costs more bytes than it saves; the check is an expression, so a
  local would also need it turned into statements. Dropped.
- "Format transform writes a long path twice" (7h): 3 bodies in the corpus; the deepest (`v.inner.name` three times)
  saves 2 bytes with a parent local, the rest lose bytes. Dropped.
- "Every throw spells its whole path" (5b2): over 3,046 throws in the corpus, a shared start (`const p0 = '$.a.b';`
  then `p0+'.name'`) wins in 2 bodies, 29 bytes in all. Dropped.

## Limits

- Typed-only cases are kept only if scriptc accepts them with no pinned count raised; a refused one is deleted from the
  umbrella list in this PR with the scriptc error, and its bytes stay.
- Functions mode (a real function in the module) is minified by the user's bundler anyway; the gain there is in the
  unminified dev build and the disk cache. The gain is in code mode, where the body ships as a string.

## Done when

- None of the shapes in Problem is written by any family, apart from the cases under "Dropped while building". Go pins
  prove it for both prints, the new oracle for plain JS; TypeScript-only parentheses are part 6.
- Every Go and JS suite passes; the scriptc suites pass with no pinned count raised; the heavy end-to-end lane passes on
  the PR.
- The PR shows the size before and after on the run-types `code` corpus per stage, and speed before and after on the
  types it changes, and its output diff is explained.
- The umbrella's entries taken here are deleted from its list, and the entries dropped by this part's planning are
  deleted with their reason.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
