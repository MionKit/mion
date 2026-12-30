---
type: docs
spec: full-plan
size: medium
status: blocked
created: 2026-12-25
---

# scriptc strict everywhere, part 10: every scriptc gotcha on the guide page

## Size

`medium`: one PR, docs only. The scriptc guide page, the few other pages that state a scriptc limit, the `guide`
cells of the scriptc workaround registry (they must match the page's waiting table word for word), and one extra
assertion in the registry's contract test. No generator or runtime change, unless the audit finds a real bug (then
the repo rule applies: fixed in the same PR, and the plan check resizes the part).

## Problem

The scriptc guide page is the one place a user reads what behaves differently under `--target scriptc`. Its
"Compiler Limits" section and the sections around it were written piece by piece, by each scriptc PR, so today some
gotchas are missing and others will be wrong once parts 1a to 9 land. A user should never meet a scriptc gotcha the
page does not name, and never read a limit that no longer exists.

Tiny example of each kind, true on main on 2026-12-30:

- Missing: under scriptc, `createRemoveUnknownKeysFn` leaves function and symbol members out of its copy instead of
  copying them. The page says nothing about it (search the page for "symbol": 0 hits).
- Soon wrong: the "Native Fast Path" table's "Typed boundaries" row says validate and parse take `unknown` by
  default, so the strict build reports them. Part 5 makes typed input the only form, so after it that row is false.
- Stays true: the "Compile Checks" row saying `strategy: 'mutate'` stops the build, and the same clause on the
  configuration page's `target` row. The owner keeps that refusal (2026-12-25); part 3g widens it to the router's
  `parser` and may reword its text. Superseded: this todo first used that row as its "soon wrong" example, when part
  3g planned to give mutate a typed form under scriptc.

## Context

### Owner rules and decisions that apply here

- From the original filing of this work (2026-12-12): every gotcha found or created by the scriptc typing work must
  be on the guide page, so a user never meets one undocumented. Run it after the typing work in flight has merged,
  so it catches theirs too.
- Tidy-up (owner, 2026-12-25): this is part 10 of the scriptc umbrella and runs after every other part, though it is
  docs only. Its findings depend on what parts 1a to 9 removed, so it cannot run earlier or in parallel.
- Umbrella owner rules this audit enforces on the page: nothing stays on the dynamic tier by choice (2026-12-15), so
  no line on the page may say a limit is kept "by design" unless it is a scriptc design limit (code scriptc has no
  lowering for, like `new Function`). The only allowed exception is a real scriptc bug with a registry entry and a
  repro (the owner's note of 2026-12-25 adds an external spec forcing `unknown` and an exception the owner listed).
  Only a root the user typed `any` / `unknown` stays refused, and `strategy: 'mutate'` (owner exception, 2026-12-25:
  every mutate pick fails `mion compile` under target scriptc).
- 10a (owner, 2026-12-25): the guide lists only scriptc bugs a user meets through mion. Blockers, "Which scriptc bugs
  belong on mion's page".
- Node-side behaviour changes found on the way go on the matching format page, never on the scriptc page
  (the original example: `uniqueItems` comparing `Date` / `Map` / `Set` by value). Checked 2026-12-25: that one is
  already on the collections format page, section "Comparing Entries" ("`uniqueItems` compares data by value, the
  way it travels as JSON"). Nothing to do for it, it stays as the model. Part 7c changes that rule on every target
  (owner, 2026-12-25: uniqueness is defined by the type; undeclared keys never make two entries different) and
  updates the same section; this part checks the section matches what 7c shipped.
- Three dynamic-tier cases the original filing asked to list (each one now a line to check, see Design):
  - An object union with no discriminant runs dynamic, with the `scriptc-union-not-discriminated` warning: no single
    member type fits the merged record. On the page today (2026-12-25) in two places: the note under "Compile
    Checks" and the third bullet of "Compiler Limits".
  - A discriminated object union whose shared property has a different type per member
    (`{kind: 'a'; data: bigint} | {kind: 'b'; data: Date}`): its JSON decoders stay untyped, since typing it needs
    new emitted code. Not on the page today.
  - A formatted object (`TF.FormattedObject`): its JSON decoders build an untyped result, since a typed result
    through its brand runs dynamic. Not on the page today.
  Parts 3b and 3d plan to type all three. If they did, the case is not listed and is recorded as gone; if one is still
  dynamic, it is listed. Never dropped without that check.

### The page today (2026-12-30)

`container/website/content/02.runtypes/02.guide/06.native-scriptc.md`, sections in order:

- **Building a Native Binary**: setup, option table, a `::warning` "The strict build does not pass yet for most
  programs" linking to `#compiler-limits`, a `::tip` on what the strict build refuses and `// scriptc-allow <code>`.
- **Generated Typed Output** + **Metadata Removal Limits**: the `t/`, `w/`, `c/`, `pf/` module table; brands removed
  only from project sources; packages in `node_modules`, aliases needing an import, builder-inferred types (mion's
  collection brand becomes `unknown` under scriptc), non-metadata intersections.
- **Native Fast Path**: the typed steps table, including "Typed boundaries" (validate and parse take `unknown` by
  default, so the strict build reports them) and "Typed-input validation".
- **Compile Checks**: two refused patterns (`marker-scriptc-mutate-strategy`, `marker-scriptc-any-or-unknown`) and
  the note on unions with no discriminant.
- **scriptc Build Errors**: the five error codes by where scriptc found the error.
- **Converting Untrusted Input**: `createJsonParseFn` then a `{typedInput: true}` validator; says
  `createJsonParseFn` does not pass the strict build yet.
- **Compiler Limits**: "With `scriptc 0.5.1`, the strict build fails on" four bullets (untyped generated code,
  `v.constructor === Object` / `Object.getPrototypeOf`, object unions without discriminant / compact object unions /
  an optional property named like an `Object` method, and helpers "on the slower dynamic path by design":
  `checkUnknowns` key checks and `uniqueItems` on `unknown` / `any` / index signature / class items). Then "For a flat
  object type ... pass the strict build", a paragraph on the non-strict build passing the suites, and a table by area
  (dynamic code, built-ins, index signatures, classes and methods, mocks, JSON and parse).
- **Native Mock Limits** (new with the generated mocks): the types whose mock throws, 11 rows of "Type", "Example that
  throws" and "What to do", plus the error text. `features/scriptcMockGaps` tests these rows.
- **Waiting on scriptc Fixes**: 9 rows, "Fails today" + "Workaround".

The bullet "helpers ... by design" contradicts the owner rule above: after the feature it is either gone (typed by a
part) or a scriptc bug row in the waiting table.

Every scriptc diagnostic code is named on the page today: the five `marker-scriptc-*` codes, the six
`scriptc-*` / `internal-scriptc-*` codes (re-check: list the code constants of the scriptc diagnostics file and the
`marker-scriptc-*` ones in the Go diagnostics package, then search the page for each).

Other pages that state a scriptc limit or behaviour (search the content tree for "scriptc"): the configuration page
(`target` row: "It stops the build if you use `strategy: 'mutate'`, or `any` or `unknown` in a user type", and the
"Building with scriptc" section naming "`scriptc 0.5.1` limits"), the JSON round trip guide (class must be exported
and not generic, decoders return a data copy), the parse guide (a native binary throws the same parse error), the
CLI page (links `native-scriptc#building-a-native-binary`), the RunTypes about page, and four benchmark pages
(scriptc, typed validation, JSON round trip, parse).

### The waiting table is tied to the registry

- The scriptc workaround registry (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`) is the upstream bug list:
  one entry per scriptc limit mion works around. Fields that matter here: `bug` (the repro number, 0 for a scriptc
  design limit), `why`, `fixed` (set once a scriptc release fixes it, turns the workaround off), `issue` (upstream url
  once filed), `guide` (the "Fails today" cell of the page's waiting table, empty "when users cannot hit it").
- The devtools contract test over the registry already checks that every `guide` text is a row of "Waiting on
  scriptc Fixes" and every row belongs to an entry (it reads the cell before the first ` | `). So a row is never
  edited on the page alone: the entry's `guide` text changes in the same commit, or the test fails.
- Today (2026-12-30): 47 entries. 9 are capability-only design entries with no bug number (`static-class-handlers`,
  `data-only-values`, `mock-holds-no-wrong-value`, `typed-union-arms`, `typed-decode-delegates`,
  `slow-constructor-compare`, `typed-unique-items`, `dynamic-roots`, `mutate-typed-structs`); 30 have a bug number (1
  to 21, 30 to 38); 8 have none (`typed-entry-copy`, `own-key-test-on-element`, `untyped-list-length`,
  `mock-arm-its-type-lacks`, `object-keys-of-a-fixed-tuple`, `mock-count-of-a-dropped-key`,
  `value-of-another-object-type`, `undefined-cast-to-a-member-type`). 10 entries carry a `guide`, 9 distinct
  texts (the spread tuple and optional / rest tuple entries share one), matching the 9 rows. No entry is `fixed` and
  none has an `issue` yet.
- Numbered entries with no `guide` today, each to classify: 2 (tuple-branded strings, "only hand-written scriptc code
  or a value-first builder type meets it"), 3 (object literal typed as a recursive JSON union throws), 5 (generic
  mapped type inside a generic body), 7 (recursive union with a Set or Map arm, SC2009, "nothing works around it
  yet"), 8 (Date method on an array element), 9 (typed Set of a recursive union passed from untyped code throws),
  12 (JSON.stringify of data an optional function member flowed into, SC3001), 15 (Record union literal then
  `typeof` segfaults, "nothing works around it"), 18 (`new Date(s)` dynamic after narrowing), 19 (undefined arm not
  narrowed, "mion never converts it"), 20 (`typeof` over a cast read matching several arms), 30 (one computed-key
  write anywhere makes every class method call dynamic), 31 (an `as const` list of 11+ items read by a variable
  index returns the wrong item), 32 (a cast to a type with a `never` slot throws), 37 (an added integer-like key is
  listed last), 38 (a narrowed union keeps its whole type, some reads crash). Plus the unnumbered ones.
- **Entries a user meets through "Native Mock Limits"**: 33 (`Map` or `Set` of a type that holds itself, or of a class
  with a private member), 35 (`undefined` or `RegExp` as a `Set` item or `Map` key), 36 (a `Set` or `Map` a rule turns
  into another type), `mock-arm-its-type-lacks`, `mock-count-of-a-dropped-key` and `mock-holds-no-wrong-value`. 34 (a
  promise rejects with an `Error` only) has a workaround in the mock. That section already says them, so they get no
  `guide` and no waiting row: a fact stands once. The sheet records the section instead.
- **Re-count before classifying.** The census above is of 2026-12-30 and changes before this part runs. Part 7 adds
  entries for a spread that loses a field, `URL` and Temporal; part 7b1 resolves `typed-entry-copy` and part 7c resolves
  `own-key-test-on-element` and `untyped-list-length` (each gets a bug number and repro, or goes), part 7c removes
  `typed-unique-items` with its capability (unique items keyed by type), and parts 5, 6, 7b1 and 7c add or delete
  entries from their probes. Re-count every group (capability-only, numbered, unnumbered, with `guide`) from the
  registry on main, and classify that list, not this one.
- The scriptc pin is `"scriptc": "0.5.1"` in the root `package.json`. The page, its table header and the
  configuration page all say `scriptc 0.5.1`.

### Where gotchas come from

- The done specs of the scriptc work, in the done folder: names starting `scriptc-`, `native-`, `typed-`, `wire-`,
  `purefn-`, plus the done specs on class serializer wire types, `uniqueItems` semantics, encoder wire
  inconsistencies, JSON parse security, typed-input validation and type generators per wire form (about 55 files,
  about 7,500 lines on 2026-12-25), and the done folders of the generated mock functions and of the generated code
  optimisation. The ones the original filing named on purpose: the typed pure functions, typed
  `uniqueItems`, class serializer registration, wrong-shape JSON and typed-inner (no loose fallback) specs. Useful
  sections: "What shipped", "Shipped", "Deviations", "Limits", "Left", "Status", "Resolution".
- The part todos 1a to 9 of this feature, by then in the done folder of this feature, and any flat scriptc follow-up
  of the umbrella that merged before this part.
- The registry above.
- The skip reasons the scriptc suites keep: `noCompileReason` per suite and the per-case `no-run` / `no-compile`
  reasons in `scripts/core/scriptc-suites.mjs`, the JS-only file list with its reasons, and the strict pins
  (`strictDiagnostics`). A run of the lane prints them grouped ("no-run by reason", "no-compile by reason"). Today:
  317 suite rows, 140 with a non-zero skip count, 17 strict rows with pinned scriptc codes, 3 marked `plainBuild`. After
  part 8a it is one list.
- Part 2's coverage test gap list: after part 4 it holds only gaps naming a listed scriptc bug.

### Gotchas found while planning, not on the page (2026-12-25)

Each is a line for the audit to check, not a decided page edit: parts 1a to 9 may remove some, and the mocks work may
have added one since.

- `createRemoveUnknownKeysFn` copies under scriptc leave function and symbol members out (from the typed-inner
  spec's deviations).
- Under scriptc a typed record decoder throws on a wire key no index signature admits, where Node copies it for
  validation to refuse (same source).
- Union decoders drop the tuple length check under scriptc, since scriptc reads no `length` on a union of tuples
  (same source). Check whether a wrong-length tuple inside a union now decodes differently from Node.
- `createRemoveUnknownKeysFn` on an unregistered class returns plain `T_<id>` data under scriptc (from the native
  class instances spec). The page's class row says this only for JSON decoders.
- Under typed union arms, a value carrying a sibling member's key is refused by scriptc at build time (SC2003),
  where Node writes both keys (from the encoder wire inconsistencies spec).
- A per-binary lowering limit: 4 or more distinct branded `Date` or tuple-param string formats in return positions
  give SC2009; the test lane works around it by sharding (from the format suites spec). Brands are now stripped from
  user code, so it may be gone for users: check with a probe of 4 such formats in one entry.
- The `h/<id>` class handler module that `target: 'scriptc'` writes is not in the "Generated Typed Output" table,
  which lists `t/`, `w/`, `c/` and `pf/`. Check whether a user sees it in their gen dir after optimise part 7.

Already handled, recorded so nobody redoes them: the `uniqueItems` by-value rule is on the collections page; an
optional property set to `undefined` counting as missing under scriptc is no longer a difference (Node agrees since
the `uniqueItems` semantics work, which also removed it from this page); the error collectors passed untyped are the
existing bug 1 row.

### What the prerequisites and earlier parts change under this plan

- **Already on main**: the generated code optimisation, the visitor contract test and the generated mock functions.
  The census above includes the entries they added.
- **Part 7** changes three things on the page: the built-ins row (`URL` members work, `URL[]` does not), the index
  signature row (whether mocking still crashes) and the `invalid: true` mock row.
- **Parts 3a to 5** each remove their own limits from the page in their own PR (umbrella Docs). This part does not
  trust that: it re-checks every line.
- **Part 4** makes a node that still cannot be typed fail the build with a marker naming the scriptc bug, only if such
  a gap is left (owner, 2026-12-25): then a new diagnostic, to be on the page ("Compile Checks" or "scriptc Build
  Errors") with its catalog link. Part 4 also refuses, under target scriptc, a class registration stating an `any` /
  `unknown` wire (owner, 2026-12-25): the "Generated Typed Output" `W_<id>` sentence and "Compile Checks" change.
- **Part 3g** keeps the mutate refusal and widens it to every pick (a call's `strategy`, a router's or route's
  `parser`): the "Compile Checks" row and the configuration `target` clause stay true; check their wording against
  the diagnostic's catalog text after part 3g.
- **Part 5** changes "Typed boundaries", "Converting Untrusted Input" and its `typedInput` note.
- **Parts 8 and 9** put every suite and benchmark shard on the strict build; the skip reasons and pins left are
  then the full list of real limits. Part 9 owns the benchmark numbers and pages; this part checks only the limit
  statements on those pages.
- Re-check where to look, from 2026-12-25 on: `git log` over the registry JSON, the Go diagnostics package (scriptc
  and `marker-scriptc-*` codes), `scripts/core/scriptc-suites.mjs`, the guide page and its example file
  (`packages/private-examples/src/guide/native-scriptc.ts`), and the root `package.json` scriptc pin.

## Blockers

- **Order.** The page content depends on what every other part removed. Solution: this part builds last, after
  parts 1a to 9 and the two prerequisite features are merged (owner, 2026-12-25). Rejected: running it early as a
  docs PR, every typing part would make it stale again.
- **The waiting table cannot change on the page alone.** The contract test pins each row to a registry `guide`.
  Solution: every added, reworded or dropped row changes the entry's `guide` in the same commit. Rejected: loosening
  the test, it is what keeps the table honest when a scriptc fix lands.
- **Rows of "Native Mock Limits" have no test tying them to the page.** Solution: stage 3 checks each row against
  `scriptcMockGaps` and its registry entry, and probes a row that has neither. A row whose bug is `fixed` goes.
- **Rows for fixed bugs.** Nothing stops an entry marked `fixed` from keeping its `guide`, so a row could outlive
  the fix. Solution: one more assertion in the same contract test, an entry with `fixed: true` has no `guide`; the
  audit drops the matching rows. Rejected: a new registry field recording "user can hit it" per entry, the `why`
  line already says how a user meets it, and a field adds a decision nobody reads.
- **Which scriptc bugs belong on mion's page (owner decision, 10a, 2026-12-25).** Several entries (5, 8, 30, 31, the
  three unnumbered ones) can be met in a user's own hand-written code, not through mion. Decided as recommended: list
  a scriptc bug only when a user meets it through mion (generated code, a mion function, or a type passed to mion),
  the rule the registry's `guide` comment already states; bugs met only in hand-written code are scriptc's to
  document. Bug 10 (template-keyed record) stays, since it is a type the user passes to mion. No exception for silent
  wrong results in plain code: the owner was asked with bug 31 (an `as const` list of 11+ items returning the wrong
  item) as the example and chose "only through mion", so bug 31 and `untyped-list-length` stay off the page.
- **A page line needs proof, not a reading.** Solution: each line is checked with one of, in this order: the
  registry entry (still there, not `fixed`), part 2's gap list, a suite skip reason or strict pin, or a tiny probe
  built with `mion compile --target scriptc` and `--scriptc-entry` (the strict build) on a bootstrapped host. The
  three seed dynamic cases each get a probe unless a strict suite row already covers them.
- **Renamed headings change anchors.** The page links `#compiler-limits` from its own warning and "Converting
  Untrusted Input"; the CLI page links `#building-a-native-binary`. Solution: keep titles that stay true; a renamed
  one gets every link updated (search the content tree for the old slug). `website-links.test.ts` fails on a dead one.
- **Each fact once.** The configuration page repeats the compile checks. Solution: details live on the guide page
  only; the configuration `target` row keeps one short clause and the link.
- **Diagnostics text is generated.** The catalog page comes from the Go code rows. If a scriptc diagnostic's
  summary turns false (the union warning says "They still work. Add a literal field"), fix the row and regenerate
  (`pnpm miondevx core codegen all`); if part 3d deleted the code, the page note goes with no trace of it.
- **Never format the website tree.** Hand-edit only; the registry JSON is not in the format scope either.
- None found beyond these. Checked: the guide example compiles under the root typecheck; no Go or JS test reads the
  page besides the registry contract test and the website link test.

## Design

### End state

- Every behaviour difference, limit and workaround a user can meet under `--target scriptc` is on the guide page or
  recorded as gone with how it was checked.
- "Compiler Limits" holds only what is still true after the feature: scriptc design limits (dynamic code, built-ins such
  as `Temporal`, `URL` as a value or in a list, `Int8Array`, `Set<void>`, if still so), the refused user `any` /
  `unknown` root, behaviour differences that remain (class instances, wrong-typed values through `any`, the list above),
  each with the scriptc version it was measured on. No "by design" wording for anything mion could type.
- "Waiting on scriptc Fixes" has one row per user-reachable registry entry that is not `fixed` and not already said in
  "Native Mock Limits", and no other row.
- "Native Mock Limits" lists every type whose mock still throws natively, and no other.
- The `::warning` "does not pass yet for most programs", "For a flat object type ..." and the non-strict paragraph
  are rewritten to what part 9 measured (likely dropped).
- Other pages state no scriptc limit the guide page contradicts; each links to the guide section.
- The audit record (source item, result: page section or gone + the check) goes into this todo's "What shipped"
  when it moves to the done folder: history lives there, never on the page.

### Stages

1. **Re-check.** Read the umbrella, the done part todos 1a to 9 and the prerequisites' done parts. Diff the files
   listed under "What the prerequisites and earlier parts change". The page lists only bugs met through mion (10a).
2. **Collect.** Build the audit sheet from every source under "Where gotchas come from": one line per gotcha, its
   source, its claim, the check to run. Seed it with the three dynamic cases, the planning list above, every page
   line and every registry entry.
3. **Check.** Run each line's check (Blockers, "A page line needs proof"). Record the result.
4. **Waiting table.** Per registry entry: user-reachable and not fixed → its `guide` holds the row text and the
   workaround cell says what mion does; met only through a mock → a row of "Native Mock Limits", empty `guide`; not
   reachable → empty `guide`, reason in the sheet; `fixed` → no `guide`, no row. Add the contract test assertion for
   `fixed` entries.
5. **Page edits.** Add missing gotchas in the section whose job they fit (website "Where a change goes": a new
   value of a covered limit is a table row or one sentence, never a new section unless it is a new job). Drop false
   ones. Then apply the merge / rewrite / split check to every changed section; a shrunk "Compiler Limits" likely
   merges its bullets into the table. Update the scriptc version wherever it is named if the pin moved.
6. **Other pages.** Configuration `target` row and "Building with scriptc", JSON round trip, parse, CLI, about
   page, the limit statements of the four benchmark pages: true, once, linked.
7. **Simplify-docs pass**, its own commit; simplify-comments on the contract test edit.
8. The PR ticks the umbrella's line 10 `done (#PR)`, moves this todo and `feature.md` to
   `docs/done/feature-scriptc-strict-everywhere/`. Flat follow-ups still open stay in `docs/todos/`.

## Tests

- The registry contract test (devtools): guide rows ↔ registry, plus the new assertion that a `fixed` entry has no
  `guide`. Pin it by a temporary local edit (set one entry `fixed` with a guide, see it fail), not a committed case.
- The website link test and `pnpm miondevx website check --docs` (code imports and twoslash render) after the edits.
- The root typecheck compiles the guide example, if this part edits it.
- No scriptc suite change: probes used for checks are throwaway, unless a check finds a bug (then a real test with
  its fix).

## Docs

The native scriptc guide page, existing sections "Building a Native Binary", "Generated Typed Output", "Metadata Removal
Limits", "Native Fast Path", "Compile Checks", "scriptc Build Errors", "Converting Untrusted Input", "Compiler Limits",
"Native Mock Limits" and "Waiting on scriptc Fixes". The configuration page, existing row `target` and section "Building
with scriptc"; the JSON round trip, parse, CLI and about pages where they state a scriptc behaviour; the limit
statements of the scriptc, typed validation, JSON round trip and parse benchmark pages. A Node-side difference found on
the way goes to its format page.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None: a docs audit has no random input.

## Out of scope

- Typing anything or removing a limit in code: parts 1a to 9. A real bug found here is fixed in this PR (repo rule).
- Benchmark numbers and benchmark page refresh: part 9.
- Filing scriptc bugs upstream, the class union member index parity, the collection brand parity, the wire type
  leftovers and router batch `inputFrom`: the flat follow-ups listed in the umbrella. Their limits stay on the page
  while true; each follow-up's own PR updates the page.

## Limits

- The page describes scriptc at the pinned version. A later scriptc release that fixes a bug needs the registry
  entry set `fixed`; the new assertion then forces the row out, but nothing finds the fix by itself.
- Gotchas met only in hand-written code are not listed (owner, 2026-12-25).

## Done when

- Every gotcha from the done scriptc specs, the part todos, the registry and the suite skip reasons is on the page
  or recorded as no longer true, with its check, in this todo's done record.
- The three dynamic cases (undiscriminated object unions with the warning, discriminated unions with a per-member
  shared property type, formatted objects) are each listed if still dynamic, else recorded as gone.
- The waiting table has one row per user-reachable, unfixed registry entry that "Native Mock Limits" does not say; the
  contract test passes with the new `fixed` assertion.
- No page says a limit is kept "by design" unless it is a scriptc design limit.
- Other pages agree with the guide page and link to it; no dead anchor.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
- The umbrella's line 10 is ticked and `feature.md` moved to the done folder with this todo.
