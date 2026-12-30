---
type: chore
spec: full-plan
size: complex
status: blocked
created: 2026-12-25
---

# scriptc strict everywhere, part 2: the coverage test, every kind in every family, a gap list that only shrinks

## Size

`complex`: one PR, Go only, across four areas: the code node package (one read-only walk over the types a tree
writes), the type functions tests (the matrix and its gap list), the resolver's type module tests (the declarations
check) and the shared Go test fixtures (the rows both read). It adds a test abstraction every later part edits. No
emitter, printer or generated output changes.

## Problem

Nothing in the Go suite says, per node kind and per family, whether generated code still writes `any` / `unknown`.
Today's signals are partial:

- The strict scriptc suites find it end to end, but slowly, in JS, per suite, as SC6107 / SC6101 counts, not per kind
  and family, and only for the shapes a suite holds.
- Unit tests pin the loose gate's answer per shape (`useLooseInner = true / false` rows), not what the code writes.
- The tree check (Go tests only) proves every type is a node, never that a type is not `any`.

Parts 3a to 3g need a per-kind checklist that shrinks as they land; part 4 needs proof that only input gaps are left;
the umbrella's done-when needs "the coverage test passes with an empty gap list, or only gaps naming a listed scriptc
bug with a repro".

Tiny example, a validator of `string` today (shape of the typed print, shortened):

```ts
function g_Eq2V_s(_utl) {
  function Eq2V_s(v: any): v is T_s {return typeof v === 'string'}
  return Eq2V_s;
}
```

It writes `any` (inner parameter), and a caller that looks it up writes `(v: unknown) => v is T_s`; no Go test names
either. After this part the test lists the cell (profile, row `string`, family `validate`, reason "untrusted input") in
its gap list, fails when a new `any` / `unknown` appears in any cell, and fails when a listed one is gone but still
listed.

## Context

### The part as the umbrella first wrote it (kept whole)

- "A Go test over every node kind × every family that fails when generated code holds `any` or `unknown`
  (signature, inlined functions, locals, casts), like `TestWireTypePrinters_PrintsOrRefusesEachKind`. It starts with
  a pinned list of today's gaps; each later part shrinks the list."
- Umbrella done-when: "The coverage test passes with an empty gap list, or only gaps naming a listed scriptc bug with
  a repro."
- Seam: parts 1a (printers answer type nodes) and 1b (audit and contract) come before; parts 3a to 3g shrink the list
  per kind; part 4 deletes the loose path and needs the list holding only input gaps (marked for part 5) or bug-named
  gaps.

### Owner rules this part enforces

- **Generated code has no `any` or `unknown`, inputs included** (owner, 2026-12-15). Untrusted input still gets full
  structural checks on every target.
- **Nothing stays on the dynamic tier by choice** (2026-12-15): no gap is "parked", "kept dynamic" or "by design".
- **The only allowed exception is a real scriptc bug**: an entry in the scriptc workaround registry
  (`ts-go-runtypes/pkg/target/scriptc_workarounds.json`) with `bug` set, its minimal repro under
  `target/testdata/scriptc-bugs/` and the scriptc version.
- **Pins only go down** (2026-12-15). The gap list is a pin: no part adds an entry. A part that finds a new gap types
  it in the same PR or stops and asks the owner.
- **Order** (owner, 2026-12-25): no scriptc part starts before the generated code optimisation, the visitor contract
  test and the generated mocks are fully merged. They are. This part waits for parts 1a and 1b only.

### How generated types are built today

- Each generated function is one factory tree of code nodes, printed once as JS and once as TypeScript. A type is a
  node value of its own (a `TSType`: word, name, suffix, union, tuple, function, generic, object...) held by a typed
  construct: an annotation (`: T`), a cast (` as T`, ` as unknown as T`, with or without TypeScript-only parentheses),
  type arguments (`<A, B>`), a function's parameter and result types, or a hoisted declaration's type.
- A type is never text. The tree check runs on every factory any test in the type functions package builds (a hook
  installed by the package's `TestMain`, `factoryTreeHook`, nil in production) and fails when "the JS print is not
  plain JavaScript": a type written as text breaks the JS print. Pinned per family by
  `TestTreeCheck_FailsOnATypeLeftAsTextInEveryFamily`. Type arguments written as text parse in JS as comparisons, which
  the check's "the two prints are different programs" should catch (reasoned from the check's code, not probed).
- Implicit `any` is caught too: the tree check fails on a typed factory's parameter with no type and on a variable
  declared with no initializer or with `{}` / `[]` (an evolving `any`), "the variable r0 has no type".
- So every `any` / `unknown` a typed factory spells is a type value on a node. That is what this part reads.
- Where nodes hide types: a cast on a value of the walk is an accessor step whose cast node lives inside the accessor
  leaf, not among the node's children; a declaration's type is a private field; annotation, cast and type argument
  types are private. The package exports read-only walks already (`Children`, `OwnPieces`, `FunctionCode`), none that
  yields the types.
- The model test to copy: `TestWireTypePrinters_PrintsOrRefusesEachKind` loops over every reflection kind
  (`KindNever` up to `NumKinds`), fails "kind N has no row", and each row either builds a run type or says the kind
  never reaches a printer ("refused"). It runs both printers under the plain and the scriptc profile.
- Families: 27 type-walking families (`Families`, `mk` included) plus 14 JSON composite tags (3 encoders, 3 decoders, 8
  parsers): 41 tags, each with a signature row (`TestTsSignature_EveryFamilyHasARow` pins it). 13 tags also have a
  typed-input variant (validators, error collectors, the wire restores and parses). Override redirects wrap a family's
  lookup; under scriptc a plain wire decoder renders as a typed delegate to its typed-input sibling
  (`typed-decode-delegates`).
- A per-kind root table exists (`kindRoot`, one builder per kind, with `gridShapes` beside it); the family grid and the
  non-data agreement test both render it.
- Profiles: a test builds the scriptc profile (`target scriptc`, emit `ts`, fixed tuples on) or the plain typed one
  (`target js`, emit `ts`). The scriptc suites build three ways: plain typed, plain typed with `--fixed-tuples`, and
  `--target scriptc` for the strict pass.
- The registry: 47 entries, 30 with a `bug` (1 to 21, 30 to 38), each with its repro, checked both ways by
  `TestRegistry_EveryBugHasItsReproAndBack`. A workaround reaches Go code only through its Profile capability; many bugs
  have none (only non-Go code works around them). `Profile.WithFixed(id)` treats one entry as fixed upstream for a test,
  so its capability turns off.
- User-written `any` / `unknown` are data, accepted at every position in every family (architecture rule). Under
  scriptc a site whose type is or holds one is refused (`dynamic-roots`, `RefusesDynamicRoots`), in the resolver, not
  in the type functions: a type functions test renders them anyway.
- Type declarations (`T_x`, `W_x`, `C_x`, `D_x`, and the mock settings `V_x`) are text, built by the resolver's type
  module step from the module printers. A `V_x` answers a function member with `MockAnswer<unknown>`. One generator
  `any` lives there today: a registered class whose `serialize` states no printable wire type prints `W_x = any` (the
  "class wire" fallback, owned by part 3f; a user-stated `W = any` is part 4's refusal question). A user's empty object
  prints `{}`, which scriptc runs dynamic (umbrella probe: `const o: {} = {}` gives SC6107, `Record<string, never>` is
  static), owned by part 3b.

### What parts 1a and 1b hand this part

- From part 1b: a closed list of type positions: outer parameter and result (the entry's fn type and each dependency
  lookup's), inner parameter and result, hoisted function parameter and result, local, literal (object, list, `new
  Array`), dependency call, cast, hoisted constant (skeleton, class slot).
- **A gap type node**: every `any` / `unknown` the generator invents becomes a gap node holding one reason from a closed
  list, printing exactly today's text. Only the contract builds it; a Go source check forbids emitters to build the
  words. Each reason names its owner (a part) or a scriptc registry id (bugs 1, 3, 4, 11, 13, 14, 17, 30, 34 today).
- User-typed `any` / `unknown` is answered with the plain word and no reason: not a gap.
- From part 1a: the type printers answer type nodes, each with its row tests (1a widened the shared printer interface,
  so there are no separate body type visitors and no agreement test with the module printers).
- Part 1b states this part reads the gap nodes "through the tree check hook". If part 1b settled another carrier for
  the reason, read that: the rule is the reason comes from the tree, never from printed text.

### Measured on 2026-12-25 (before the header types and the return cast left): re-measure at the start

The two `unknown` rows of the table are stale: the factory header and the return cast are gone. Read the table for its
shape, not its numbers.

Method, to re-check: a throwaway test added through `go test -overlay` (no repo file touched) rendering the 36 roots of
the per-kind root table under the then 26 families, the root demanded by one call site, the factory trees captured
through the hook, each TypeScript print parsed with the TypeScript parser and its `any` / `unknown` keyword nodes
counted by enclosing construct. Measuring only: the shipped test reads nodes (Design).

| | scriptc profile, fixed tuples | plain typed profile |
| --- | --- | --- |
| renders, time (tree check included) | 936, about 70 ms | 936, about 50 ms |
| factories, holding an `any` / `unknown` | 519, 318 | 415, 356 |
| `unknown` in the outer fn type (factory header) | 282 | 282 |
| `unknown` in a cast (`as unknown as`) | 168 | 416 |
| `any` / `unknown` inner or named fn parameter | 177 / 105 | 320 / 0 |
| `any` fn result | 102 | 245 |

- Every factory of the 6 validator and error collector families holds one (input), as do the JSON schema builder
  (bug 3) and the mutate families. Under scriptc the clone and compact encoders and the three unknown-keys families
  hold none at these roots; on the plain typed profile the unknown-keys families do (15 of 18 factories): the scriptc
  only capabilities (`data-only-values`, `typed-union-arms`, `static-class-handlers`) keep those bodies typed.
- Under scriptc each plain parse root renders two factories (the typed delegate and its typed-input sibling): 38
  instead of 19, half holding `unknown` (the delegate's input).
- **Harness facts.** Without a call site, a family collect renders every node of the dump as a root, member nodes
  included, and 25 renders per profile trip the tree check (an error collector rendered for a lone property leaves
  `pth` unread without `_`; a fixture id holding `_`, `root_pp`, breaks the type name check, which assumes no id holds
  `_`). With one site demanding the root: 0. So rows render through a site on their root, and row ids hold no `_`.
- The matrix is cheap: about 0.07 ms per render. The full matrix below (about 70 rows, 54 family variants, 3 profiles)
  is about 11,000 renders, a second or two.
- Router corpus (umbrella evidence, re-check with `pnpm miondevx core output-compare --variant rpc-router/ts --variant
  rpc-router/scriptc --keep`): 451 of 1,123 typed factories loose on the `ts` run, 47 of 960 on the `scriptc` run
  (2026-12-24). Context for the row list, not a pin.

### What landed under this plan (2026-12-30, main `ce9995ede`)

- **A kind × family grid is on main.** `TestFamilyEmitters_EveryKindHasARow` renders one root per kind (`kindRoot`) plus
  shapes a kind hides (`gridShapes`: record, Map, Set, class, unions, ...) through every emitter's base variant and pins
  `code`, `identity`, `unsupported` or the refusal. It says nothing about types. This part starts from those two tables,
  it does not build its own per-kind roots.
- **Types said once.** A factory writes no header result type, no `utl` annotation and no return cast. A cast is one
  node carrying its form. The format helpers write no `any`. The tuple trim helper keeps an `any` tuple parameter on
  purpose (a gap, arrays and tuples group). The mutate lookup is `(v: any) => …`.
- **Nodes for text.** Arrows are function nodes, so an arrow's parameter is a function parameter. The `h/<id>` class
  handler module is a node tree with an `id?: unknown` parameter and must be walked too. The class slot is a `let` with
  its type on the slot (`any` today).
- **Visitor contract test.** Every Go kind switch carries `//mion:visitor <RowTest>`, `//mion:every-kind <RowTest>` or
  `//mion:kind-subset`; every `..._EveryKindHasARow` test must be named by a label; every function named `...Visitor`
  needs one. Look at: the test's name, the new walk's labels (Design, "Fit with the visitor contract test").
- **Generated mocks.** One more family, `mk`, with a settings type module `V_x`. It prints no `any` / `unknown` at 26
  probed types; its few gaps have rows below.
- **Parts 1a and 1b, still to come:** the gap node, its reasons and owners, the position list (1b); the printers' type
  node answers and their row tests (1a). Look at: the walk's carrier of the reason, the reason list as the row
  checklist, which reasons name a bug.

## Blockers

- **Blocked by the order of the feature: parts 1a and 1b merge first.** Solution: stage 1 re-checks this todo against
  what they landed. The feature's own prerequisites are done.
- **The node package hides the types.** Annotation, cast, type argument and declaration types are private, and an
  accessor's cast sits inside the leaf. Solution: one exported read-only walk in the code node package that visits
  every type a tree writes, with the construct holding it and the enclosing function, descending into accessor casts
  and declarations; plus one question on a type: the gap reasons it holds, and the plain `any` / `unknown` words it
  holds outside a gap (inside unions, tuples, generic arguments, function types, object members; a type name is not
  looked into). Rejected: a test-only export (Go's `export_test.go` only reaches the package's own tests); copying the
  print and parsing it (below).
- **User-typed `any` / `unknown` is not a gap.** Solution: count gap nodes only. A plain word is allowed only in a row
  whose type holds a user `any` / `unknown`; anywhere else it is a contract leak and fails (part 1b's source check
  should make it impossible; this is the tree-level backstop). Declarations of types that hold a user `any` /
  `unknown` are skipped.
- **Positions and reasons.** Keying cells by position would churn (the optimisation work removed header positions and
  turned annotations into parameters; later parts will move more). Solution: a cell is (profile, row, family variant,
  reason); the failure message also prints where each gap sits (construct and enclosing function). Every position in
  part 1b's list is walked: signature, inner function, inlined functions, locals and literals (through their annotation
  or cast), dependency calls, casts, hoisted constants.
- **A big list.** At kind roots alone 318 of 519 scriptc factories hold a gap; one line per cell would be hundreds of
  lines. Solution: list entries name groups: a family group (by signature row: validators, error collectors, plain
  restores, parses, encoders, decoders, mutate, JSON schema, ...) or tags, a row group (by kind group) or rows, a reason,
  and the profiles. The test expands entries to cells. Rejected: per-cell counts (one string dependency change edits
  dozens of pins; counts track the loose path's internals, which part 4 deletes).
- **The list must stay exact both ways.** Solution: the test fails on a gap in no entry ("type it, or if a listed
  scriptc bug causes it, name the bug") and on an entry cell with no gap ("gone: shrink or delete the entry"). A group
  entry partly typed must be split; accepted, that churn is the checklist working.
- **A bug reason must be honest.** Solution: an entry naming a bug passes only when the registry entry has `bug` set, is
  not `fixed`, has a Profile capability (a bug with none cannot be turned off for the test; bug 34, the promise mock's
  `new Promise<unknown>`, gets its capability in part 1b), applies to that profile, and the cell rendered with
  `Profile.WithFixed(id)` loses that gap. Entries naming a design limit (`bug: 0`, such as `data-only-values`) fail: not
  an exception under the owner rule. `mutate-typed-structs` is no gap entry either: it is the refusal the owner kept
  (2026-12-25), so the scriptc profile has no mutate cells at all (End state 3).
- **Hand-built rows may differ from what the reflector writes.** The package cannot reflect TS source (the resolver
  imports the type functions, so an internal test importing it is a cycle; an external test cannot reach the private
  hook). Solution: rows are hand-built dumps, copying the field sets the package's existing per-shape dumps use; every
  shape row from the umbrella's evidence must show its measured gap in the family the strict build measured it in
  (say each in the PR), else the row is wrong. Rows render through a site on their root, ids hold no `_` (Measured).
- **The rows are needed in two packages** (the matrix in the type functions, the declarations check in the resolver).
  Solution: the rows live in the shared Go test fixtures package, as `MetadataStripRows` already feeds two packages'
  tests. Checked: no internal test of `reflection`, `protocol`, `constants`, `diagnostics` or `importpath` imports the
  fixtures, so the fixtures may import `reflection` and `protocol` without a cycle. The per-kind root table and the grid
  shapes move there too, so the family grid, the non-data agreement test and this matrix read one table.
- **New rows may trip existing checks** (tree check, diagnostics). Each is a finding of this task: fixed in this PR,
  own commit, own test (repo rule). Measured at the kind roots: none once rows render through a site.
- **The plain typed profile.** It has more gaps than scriptc (above), and deleting the loose gate (part 4) means typing
  it too. Decided (owner, 2026-12-25): parts 3a to 3g type their kinds on every typed build. Solution: the matrix
  covers all three profiles. Superseded by that decision: "if the owner says no, the two plain typed profiles leave the
  matrix".
- **Order of parts 4 and 5.** Part 4 runs first and must leave the untrusted input gaps. Solution: the input gaps carry
  part 1b's input reason, so part 4's precondition reads mechanically from the list: only input-reason and bug-named
  entries left.

None other found. Checked: no emitter, printer, wire, cache or marker API change; no JS change; a test-only cost of a
second or two.

## Design

### End state

1. **The walk** (code node package). Visits every type a tree writes: each typed construct (annotation, cast in every
   form, `as unknown as` included, type arguments, function parameter and result types, declaration type), each
   accessor's cast step, the hoisted lines, every function body. Reports the type, the construct and the enclosing
   function (the factory, the inner function it returns, or another). The question on a type: its gap reasons, and its
   plain `any` / `unknown` words outside gaps. Both are one switch each, over the node kinds and over the type kinds,
   every kind listed, no `default` (the visitor rule's form, like the package's print and mark walks). A node-level
   read API, the same kind as `Children` and `FunctionCode`.
2. **The rows** (shared Go test fixtures). One per reflection kind, keyed by kind, from the moved `kindRoot` table,
   looping `KindNever` up to `NumKinds`: a builder, "reached through row X" (property, property signature, parameter,
   tuple member, index signature, method signature), or "never reaches a render" (as the wire printer test decides:
   intersection, enum member, rest, type parameter, infer). A missing kind fails. Then named shape rows, each in a kind
   group, each id free of `_`, each rendered through a site demanding its root. The shapes come from the umbrella's
   evidence and part 1's reason list:
   - arrays and tuples: a short tuple's variadic wire `[A, ...B[]]`, a tuple with optional or rest items (bug 13), a
     rest-not-last tuple `[...string[], number]`, a tuple's rest item and its hoisted item function, a readonly array
     or tuple written in place, a root tuple with batch `null` slots (fixed tuples), the tuple trim helper.
   - objects: an index signature next to a `Date` prop, a `patternProperties` object, a formatted object
     (`TF.FormattedObject`), the empty object `{}`, a mixed index signature (bug 11), an optional member above a
     required one (keyed write order, bug 17), an optional readonly member (parse), an optional member named like an
     `Object.prototype` member, a non-enumerable member.
   - recursive: a recursive index signature, a recursive array, a recursive prop holding `undefined` in a union, a
     recursive union reaching the JSON schema builder (bug 3).
   - unions: `{r: number; at: Date} | {side: number; at: Date}` (undiscriminated), the same in a compact family,
     `type Shelf = {v: Box} | {v: Date}; type Box = {v: Shelf} | {v: Date} | number` (two unions holding each other),
     `{v: string} | {v: Date}` (sub-wrapped merged prop), `{a: Tock[]} | {a: string[]}`, `{} | Date[]`,
     `{a: R} | {a: Date}`, `{next: R | null} | {next: Date}`, a discriminated object union and object-or-null in the
     compact form, a parse union with a try arm, a grouped union predicate, a flat union restore's kind tests.
   - collections and classes: `Map` keyed by a union, a `Set` of a union, a `Map` and a `Set` in the mutate families, a
     registered class with a serializer writing `W_x` (and one stating no printable wire), a class with an index
     signature (`Bag`, in `Bag[] | string[]` and `Bag | Record<string, number>`), a class rebuilt from its data, the
     class handler module of a registered class (rendered directly once it is nodes).
   - mocks: an object with a function member and a `string | (() => void)` union (a value with no data type), an object
     with a key rule on a function member, `object` and `{}` with key rules, a `Promise`, a rule that calls a validator.
   - user-written: `any`, `unknown`, an object holding an `any` member (plain words allowed, no gap expected from them).
3. **Family variants and profiles.** Read from the registries, so a new family or variant joins by itself: every
   family, every typed-input variant the signature table has, every JSON composite tag, the override redirect per
   family tag; under each of the three profiles (scriptc with fixed tuples, plain typed, plain typed with fixed
   tuples). One cut: the mutate families under the scriptc profile. Target scriptc refuses every mutate pick (owner
   exception, 2026-12-25), so those cells are never rendered; the matrix reads the cut from the profile's
   `RefusesMutateStrategy` capability and the operations table's "mutates" test, never from a hand list. A new
   family, variant or kind lands typed, or its PR stops and asks: the list never grows.
4. **The matrix test** (type functions package). Renders every row × variant × profile with the hook capturing every
   factory tree (the tree check still runs: it is cheap), walks each tree, collects the set of cells (profile, row,
   variant, reason) holding a gap, and compares it with the gap list both ways. Name it without the
   `_EveryKindHasARow` suffix, for example `TestTypeCoverage_EveryKindAndFamily` (see the next point). Its failure
   message names each cell, the reason, where the gap sits, and the entry to add, shrink or delete.
5. **The gap list** (a hand-edited Go table beside the test, never generated). Entry: family group or tags, row group
   or rows, reason, profiles, and for a bug entry the registry id. The test also checks: every entry names a known
   group, row, tag and reason; every reason in part 1b's closed list is reached by at least one cell today (the reason
   list is the row checklist: a reason no row reaches means a missing row); a bug entry passes the honesty checks above.
   Group names say kinds and signatures ("unions", "validators"), never a part or a todo (repo rule: no file names a
   todo); the part each group maps to lives in the todos.
6. **The declarations check** (resolver, beside the existing type module tests that build modules from a dump with
   `ClassWires` / `ClassRegistrations`). For every row, build the type modules and parse each declaration's type text
   with the TypeScript parser (a test oracle reading generated code goes through the AST, as the tree check does);
   count `any` / `unknown` keyword nodes and empty object type literals, skipping declarations of types holding a
   user `any` / `unknown`. Its own small list, same rules (today: the class wire fallback, `{}`). If part 1a or a later
   part makes declarations nodes, read those instead.
7. **Self-tests.** The comparison is a pure function (measured cells, list, registry → problems), tested with rows like
   the tree check's own tests: an unlisted gap, a listed cell with no gap, a bug entry whose fixed render keeps the gap,
   a bug entry naming `bug: 0` or a bug with no capability, an unknown group name, an unreached reason, a plain word in
   a row with no user `any`. Plus one end to end: a broken factory with a gap in an unlisted cell fails, per family
   (copy `TestTreeCheck_FailsOnATypeLeftAsTextInEveryFamily`).
8. **Contributor rule** in the type functions `AGENTS.md`, under the scriptc workaround section: typed output is
   checked by the coverage test; its gap list only shrinks; only a listed scriptc bug with a capability may own an
   entry, proven by its fixed render.

### Fit with the visitor contract test

- The matrix test is not one visitor's row test: it crosses every family over every kind. A name ending in
  `_EveryKindHasARow` would demand a visitor naming it, so it does not use that suffix.
- It needs every kind to have a row, as a row test does: the kind loop with "kind N has no row" gives that without a
  switch. Rows carry their kind group as data, so the test has no switch over reflection kinds and needs no label.
- The two new walks switch over code node kinds and type kinds, not reflection kinds. They follow the one-switch form
  and get whatever label and row test the contract gave the package's existing walks of the same kinds (the print and
  mark walks, the type printer walk): if those carry `//mion:visitor`, so do these, each with a row test, one row per
  kind.
- Part 1a's printers keep their row tests (1a widened the shared printer; no separate body visitors, no agreement
  test); this test is the end to end proof that emitters write what those printers answer.

### Who empties which entries

Following part 1b's reason owners: arrays and tuples, part 3a; object shapes, 3b; index signatures, 3c; object unions
(recursive ones included), 3d; union arms (recursive arms included), 3e; collections and classes (with the class wire
declaration), 3f; mutate (plain typed profiles only), 3g; loose signatures, the override redirect and leftover loose
fallbacks, part 4; the mock family's gaps as part 1b's table says (`object` / `{}` with key rules, part 3b; validator
lookups, part 5; narrowing, part 7; values with no data type, a listed exception if the owner agrees to part 1b's
question); untrusted input (validator and error collector inputs, plain restores and parses, the typed delegate's input,
hoisted functions inheriting it), part 5; bug-named entries stay while the registry entry is open. Each part's PR
deletes its entries; part 4 ends with only input and bug entries; part 5 with only bug entries.

### Options rejected

- **Read the printed TypeScript.** A text search for `any` is forbidden (code style: generated code is read through
  the AST, never text) and wrong: a user property named `any` prints `v.any`. Parsing the print with the TypeScript
  parser is allowed for test oracles (the measurement above used it) but loses the reason, which only the node holds,
  and redoes what the nodes know. Kept only for declarations, which are text.
- **A TS source corpus through the resolver.** The factory trees live only during a render behind a private hook; an
  exported hook would be production surface for a test, and a TS program per row is slow.
- **Counting over the router corpus.** Needs a built host, measures text, cannot gate Go CI. Stays the measuring tool.
- **A golden list regenerated by a flag.** Raising a pin would be one flag away; the owner rule says pins only go down.
- **Checking inside the global tree check hook for every test's factories.** Other tests build arbitrary shapes, so
  gaps could not be tied to a row and family, and every test would need pins.
- **Allowing "legitimate" `unknown` positions** (a raw key copy's `Record<string, unknown>`, the stringify helper's
  `(x: unknown) => string`): the owner rule admits only a real scriptc bug, an external spec forcing `unknown` or an
  exception the owner listed (owner note, 2026-12-25), and these are none of them.

### Stages

1. **Spec check.** On main after parts 1a and 1b: re-check the facts above, read part 1b's gap carrier, reason list and
   position list; re-run the kind root measurement.
2. **The walk** with its unit tests. No caller yet.
3. **The rows** in the shared fixtures; the family grid and the non-data agreement test read theirs from there,
   unchanged.
4. **The matrix test with an empty list.** Run it; group what it prints into entries; check each bug candidate with its
   fixed render; cross-check every evidence shape shows its measured gap in the right family (table in the PR).
5. **The declarations check** and its list.
6. **Self-tests, contributor rule, proof:** Go suite, lint, the comparison tool shows no generated output change.

## Tests

- Go, the walk: a row per typed construct (annotation, each cast form, accessor cast, type arguments, function
  parameter and result, declaration type) reports its type and construct; a gap nested in a union, tuple, generic,
  function type or object member is found; a type name is not looked into; an untyped tree reports nothing.
- Go, the comparison: the self-test rows above, each failing with its message.
- Go, the matrix and the declarations check pass with the measured lists; a planted gap in an unlisted cell fails.
- Go, the family grid and the non-data agreement test pass reading the moved tables.
- No marker API change, so no `getRunTypeId` pair is needed. No JS test changes.

## Docs

Website: none, because no user-facing behaviour or page changes. Contributor doc: the type functions `AGENTS.md`
gains the rule of End state 8 (within its size limit).

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

None in this part: the matrix is exhaustive over its rows, and while the list is long a random shape mostly
rediscovers listed loose shapes. Once only input and bug entries are left, random shapes have a cheap oracle (no gap
outside those reasons): part 4.

## Out of scope

- The audit, the contract, the gap node and its reasons: part 1b. The printers answering type nodes: part 1a.
- Typing any kind: parts 3a to 3g. Deleting the loose path and any refusal diagnostic: part 4. Untrusted input:
  part 5.
- Types that flow in from the run-types library (`RTUtils` methods returning `unknown` or `(...args: any[]) => any`):
  part 6 for the entry path; the runtime library's other signatures, part 7b1; the built-in helpers generated code
  calls (the cycle walker, unique items, canonical JSON, the key scan), part 7c; pure function modules writing `any`
  for an author's type, part 7d (owner split, 2026-12-25). Mocking: part 7. The strict builds of every suite and
  benchmark: parts 8 and 9.

## Limits

- The test sees the types generated code writes. It does not see an `any` reaching the code through a run-types
  library signature, the implicit `unknown` of a `catch` binding, or a type scriptc runs dynamic without spelling
  `any` / `unknown` / `{}` (a union scriptc cannot lay out). The strict scriptc builds (parts 8, 9) stay the end to end
  gate.
- A shape no row holds is not covered. A strict build finding with no row gets a row in the PR that finds it, typed in
  the same PR or the owner is asked.
- Pure function modules (the author's signatures) and the typed entry wrapper (run-types' own `FnTypeEntry`) are not
  kind × family output; part 1b's audit lists them.

## Done when

- The matrix test runs every reflection kind (a missing row fails), every family variant from the registries and the
  three typed profiles, reading gap reasons from the nodes, never from printed text.
- Its gap list holds exactly today's gaps, both ways; every bug entry names an open registry bug with its repro and
  capability, and loses its gap when rendered with that entry fixed; every reason of part 1b's list is reached by a row.
- Every shape of the umbrella's evidence shows its measured gap in its family, listed in the PR.
- The declarations check passes with its list (class wire fallback, `{}`).
- The self-tests fail on each broken input they plant.
- The contributor rule is written; the Go suite and lint pass; no generated output changes.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
