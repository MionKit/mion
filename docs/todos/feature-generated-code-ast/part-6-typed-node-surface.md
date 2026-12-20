---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 6: a typed node surface and the two-mode render

## Size

`complex`: one PR in one area (`cachegen/typefunctions`, plus one read in `scriptcbuild`), but it adds two
abstractions every later phase C part builds on (node kinds with one render visitor in three modes, and a small
TypeScript type model with its own printer visitor), each with the coverage test the repo's visitor rule requires,
and it moves the shared signature machinery (the `%T` templates) onto the type model as its first user. About part
2's size: a new surface plus one real user, no family body touched.

## Status

Part 6 of the `feature-generated-code-ast` umbrella, the first part of phase C. Waits for all of phase B to be merged
(5a1, 5c1a, 5c1b, 5c1c, 5b1a to 5b1e, 5b2, 5a2, 5c2, 5e, plus 5d and 5f, which run beside part 3), and so for part 4
and every part 3 before it. The parts it really leans on: 5a1 and 5a2 (fields a parent reads, the trailing `!` among
them), 5b1a to 5b1e and 5b2 (accessor values, ctx fns as nodes with parameters from values), 5c1a to 5c1c (context
items as declaration and reference nodes, the factory level as one tree), 5c2 (type modules as reference nodes, their
names stored in the disk cache), 5e (run-types names such as `RTUtils` as references in the same record). Must not run
beside any 7x part or part 8: they edit the same node file, signature table and tree check. The coordinator settled
this part's three questions (C23, 2026-12-20; see "Decided"). Parts 7a to 7k (one per family) and 8 (text tools gone)
come after it, and follow the recipe in this todo (section "The per-family recipe").

## Problem

Typed output (emitMode `ts`) and plain JS come from one string today. Every TypeScript-only fragment is text wrapped
in a mark byte (`tsMark`, `\x02`) by `tsAnn`; at the very end `fnSlots` drops the marked spans for the JS `code`
string (`JsText`) and keeps their content for the typed `createRTFn` (`TsText`), then re-parses the typed factory
with the TypeScript parser to add the `any`s and `_` prefixes the emitters never wrote
(`tsannotate.EmittedFunction`). Types are spelled by hand as text everywhere: about 96 `tsAnn` calls in 17 emitter
files, about 25 `tsAnnIf` calls at factory level, and a signature table of `%T` / `%W` / `%C` / `%I` / `%O` / `%P`
templates filled by string replace (`withRefs`).

Example of today's text, one string for both outputs:

```text
function A0Qb_inner(v\x02: T_inner\x02)\x02: W_inner\x02{return {name:v.name}}
JS: function A0Qb_inner(v){return {name:v.name}}
TS: function A0Qb_inner(v: T_inner): W_inner{return {name:v.name}}
```

The umbrella's end state: a node carries its type as a field, one tree renders JS (types skipped) or TypeScript
(types written), nothing scans or patches text to find or add a type. Eleven families have to move there one at a
time (7a to 7k), each proven byte-identical in typed output and in plain JS. Nothing in the node today can hold a
type, and the render has one mode. This part adds the surface the families move onto, the render modes, the proofs
every family move reuses, and moves the shared, family-less typed code (signatures) as the first user.

## Context

### How the tree works after phase A and B (plan against this; re-check at start, Design stage 1)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/` unless named.

- **The node** (`codenode/codenode.go`, package `codenode`): plain text, or a print function plus the children it
  prints, and its kept first print. `textNode("")` is nil, so empty means no node. Every glued node comes from one
  builder (`codenode.Builder`, and `codenode.Wrap` around one child; in `typefunctions`, `codeBuilder` and `wrapped`
  over `RTCode`); outside tests only `Builder.Done` calls `codenode.Glue`, and every part 3 draft plans its arms on
  the builder. Re-check: find references of `codenode.Glue`.
- **`RTCode`** after part 4 is `{Type, Node}`; `Src()` prints, `IsEmpty()` is a nil check.
- **Phase B** adds facts to nodes: accessor values with a path (5b1a to 5b1e, 5b2), ctx fns as nodes whose
  parameters come from those values (5b1a to 5b1e) with types from the local kinds (5b2), uses of context items as
  reference nodes (5c1a to 5c1c) and of type modules as reference nodes collected from the printed tree and stored
  in the disk cache (5c2), and fields a parent reads (5a1: noop, ends with a statement, guard apart from body; 5a2:
  plain path, trailing `!`). The exact shape (a kind field, extra struct fields, separate node types)
  is phase B's call and is not known while this todo is written; stage 1 re-checks it.
- **The production print** happens once per function, in `Walker.Compile` (`printResult`), and the tree is dropped
  right after (the lifetime rule, tested with weak pointers). From there on the body is text: circular guard
  prefix, the inner function wrap (`fmt.Sprintf("function %s(%s)%s{%s}", …)`), context lines, `WrapClosure`, then
  `fnSlots`. Phase B may move some of these onto nodes; stage 1 re-checks which are still text.
- **Kept print.** A node keeps its first print, so a build-time read (`Src()` while building) and the final print
  share one walk. Phase B removes the build-time reads; any left still read marked text.

### Where TypeScript text comes from today (main at eff0b4c)

- **`tsAnn` / `tsAnnIf`** (`tsmark.go`): return `\x02text\x02` when the walker is typed (`Walker.Typed`, set from
  `EmitMode.EmitsTypes()` in `renderEntryWithDeps`), `""` otherwise. So an untyped build never holds a mark.
  `JsText` drops marked spans, `TsText` drops the marks. `quoteJS` escapes every C0 control, so a user literal never
  carries a raw mark (`TestTsMarks_QuotedLiteralNeverHoldsAMark`).
- **The shapes the spans take** (every `tsAnn` call, read one by one):
  - annotation after a declared name or a parameter list: `: T`, `?: T`, `: unknown[]`, `: any`;
  - cast after an expression: ` as T`, ` as unknown as T`, and with TypeScript-only parentheses around the
    expression: `(` + expr + ` as T)`;
  - non-null after an expression: `!`;
  - type arguments after a callee or constructor: `utl.getRT<…>(`, `utl.getPureFn<…>(`, `new Map<A, B>()`;
  - the type text inside them: module names (`T_x`, `W_x`, `C_x`, plus `D_` and `__rtcs_` in the class serializer),
    narrowed by position (`T_x[number]`, `T_x[0]`), arrays (`T_x[]`, `T_x[number][]`), unions (`null | T_x`,
    `object | null`), tuples (`[T_a, T_b]`, and under `fixedTuples` `[null | T_x[0], ...(T_x[2])[]]` with optional
    `(…)?` slots), function types (`(v: T_x) => W_x`, `(v: any, ...rest: any[]) => R`), the predicate `v is T_x`,
    generics (`Exclude<T, string | number | boolean | null>`, `Record<string, unknown>`), an index signature object
    (`{[k: K]: W}`), a template literal (`` `${number}` ``), keywords and runtime names (`any`, `unknown`, `string`,
    `RTUtils`, `RTValidationError[]`, `JsonSchemaDoc`, `PureFnId`).
  - Re-check: list every `tsAnn(` / `tsAnnIf(` call (gopls references) and sort each into one of these shapes.
- **Per file** (non-test `tsAnn` calls, main at eff0b4c): `json_prepare_clone.go` 23, `typed_wire.go` 19,
  `walker.go` 6, `emitter.go` 5, `typed_wire_union.go` 5, `parse.go` 4, `unique_key.go` 4, `formattransform.go` 3,
  `json_restore_clone.go` 3, `kinds.go` 3, `remove_unknown_keys.go` 3, and one each in `class_serializer.go`,
  `parse_union.go`, `parse_union_group.go`, `validate.go`, `wire_model.go`. `tsAnnIf`: `json_composite.go` 8,
  `override.go` 4 lines, `typed_delegate.go` (its own `ann` alias), `emitter.go` (pure fn fetch), `walker.go` and
  `tsmark.go` (closure types).
- **Signatures** (`tsmark.go`): 18 `tsSignature` values (outer params, inner arg types by position, result, `loose`,
  the ctx fn return annotation), a map from about 45 family tags to them, a typed-input override switch, and
  `withRefs` filling `%T` / `%W` / `%C` / `%I` / `%O` / `%P` by `strings.ReplaceAll`. Readers: `argsList` and
  `innerResultAnn` (the inner function), `createFnInContext` (ctx fn parameters and return), `closureTypesFor` and
  `Walker.ClosureTypes` (factory `utl` type, result type, return cast), `KeyLookupType` / `NeverWireLookupType`
  (dependency lookups), `FnType` (override factory, and `scriptcbuild/report.go`).
- **Typed choices made today when code is built**, which stay choices made when the node is built:
  - loose bodies (`Walker.useLooseInner`): argument 0 typed `any`, inner result `: any`, a return cast;
  - lookups that are not the plain signature: the mutate families (`looseLookupTags`), the error collectors under
    a scriptc workaround (`errorCollectorTags`, `UntypedErrorCollectors()`), a never-written wire
    (`NeverWireLookupType`);
  - `fixedTuples` encoders whose input and wires differ from `T_` / `W_` / `C_` (`placeholderRefs`,
    `json_shared.go`), which builds tuple type text with a `%X` stand-in replaced afterwards;
  - scriptc workarounds read a `Profile` capability, never the target or the emit mode (typefunctions AGENTS.md).
- **Text reads on type text** (each one goes with this part, since this part types its input):
  - `NeverWireLookupType` cuts `"(v: %W"` / `"(v: %C"` off a template to learn whether the first parameter is the
    wire;
  - `scriptcbuild/report.go` (`rootHint`) checks whether `FnType(tag, "id")` starts with `"(v: unknown)"` to pick a
    hint. Outside `typefunctions`, same fact.
- **Local variable types for ctx fn parameters**: families record a local's type as text
  (`setLocalVarType(name, text)`: `json_prepare_clone.go`, `remove_unknown_keys.go`, `typed_wire.go` three times,
  `typed_wire_union.go`); the shared ctx fn hoist reads it back to type that parameter, else falls back to
  `number` / `string` by the name's prefix (`ctxFnLocalParamType`).

### What `tsannotate.EmittedFunction` adds today (measured)

A scratch test (deleted) rendered every registry family over the nested-containers fixture (`{obj, arr, map, set,
tup}` of `{name: Lowercase}`) for every container and string root, emit mode `ts`, plain and scriptc profile:
354 typed factories, every one holding marks, 172 changed by `EmittedFunction`. Insertions found: `_` prefixes
(most: the factory's unused `utl` becomes `_utl`, an unused inner `v` becomes `_v`), `?: any` on untyped parameters
(closure parameters `function(e0?: any)`, ctx fn parameters), `: any` on object-literal locals in loose bodies
(`const r0: any = {name: v[0]}`). To re-check: in a scratch test, build a walker per family with `Typed` set,
`Compile`, `WrapClosure`, and compare `TsText(decl)` with `tsannotate.EmittedFunction(TsText(decl))`.
`EmittedFunction` only inserts where nothing is written, so a node that writes the same `any` itself leaves its
output unchanged: this is what lets families take those over one at a time.

### Decisions from the umbrella that bind this part

- A node keeps its children; logic stays in the emitters: every decision (local names, context items, which type,
  loose or not) is taken when the node is built, in today's order. A print only joins.
- `src` is a string or a function that returns the string (owner, phase A). Kept here: the glue print function
  takes the render mode as a parameter (Design).
- The same function that builds a node's code builds its type, so code and type cannot drift.
- JS and TypeScript come from one tree, rendered once per mode; no re-walk of the type graph.
- A node's type names a module (`W_x`, narrowed by position like `W_x[number]`) or spells a small atomic type inline.
  Body annotations and the `W_` / `T_` module declarations keep reading the same wire model (`wire_model.go`).
- Imports: the render collects the type names it actually printed; built-then-dropped text never adds an import. A
  warm build imports what a cold one does.
- Loose bodies need explicit `any` once `tsannotate` goes; lookup types stay typed choices made at build time.
- The repo's visitor rule applies to any pass over node kinds: one switch, one arm per kind, a coverage test that
  fails on a kind with no row (umbrella: "the join pass itself is not a per-kind walk while `src` is a function";
  once nodes have kinds, the render is one).
- Output byte for byte the same in every emit mode and target, proven by the part 1 comparison tool after the final
  rebase. Code mion generates is never read back (code-style rule).

## Blockers

- **Phase B's node shape is not known yet.** It decides where node kinds live and whether ctx fns, context items and
  the circular guard are nodes. Solution: stage 1 re-checks the merged shape and folds it into this todo before any
  code; the design below is written so it holds either way (a site still text gets a typed node printed into its
  text, a site already a node gets the typed field). If phase B added a kind field, this part reuses it; if it
  added none, this part adds it. Not merged → stop and report.
- **Families move one at a time, typed output and JS byte-identical at each step.** Unmoved families keep writing
  marked text inside text pieces, moved ones write typed nodes, and both sit in one tree (a shared helper, a
  cross-family inline). Solution: the production print stays one string in a **marked** mode: a typed node prints
  its TypeScript-only text wrapped in `tsMark`, exactly where `tsAnn` put it, and prints nothing on an untyped
  walker (it is not even built there). `JsText` / `TsText` / `fnSlots` stay untouched until part 8, so byte identity
  holds by construction. The two real modes (JS, TS) render the same tree, unkept, and the tree check proves on
  every compiled tree that `JsText(marked) == JsText(js)` and `TsText(marked) == TsText(ts)`. Part 8 switches
  production to them. Rejected: rendering JS and TS in production now (the tree dies in `Compile`; the circular
  guard, inner wrap, context lines and factory are still text, so every one of those steps would run twice on two
  strings, and the factory spans (part 8) would still need the marks anyway).
- **An untyped build must stay mark-free.** Solution: typed constructs are built only on a typed walker; on an
  untyped walker the constructor returns the plain child, or no node, the same answer `tsAnn` gives (`""`).
- **Mark grouping.** `tsAnn("(") + v + tsAnn(" as T") + tsAnn(")")` writes three spans; a cast node may write two.
  After the split the text is the same. Solution: allowed, as long as nothing reads marked text in between. Stage 1
  re-checks that `JsText` / `TsText` / `tsMark` have no reader left but `fnSlots` (phase B removes
  `json_prepare_clone`'s `TsText(v)` and the parse path pass's `JsText`); a reader still there keeps today's
  grouping for the spans it reads, and the recipe says so.
- **Type imports must stay complete.** After 5c2, the type modules a typed function imports come from what the tree
  records, stored in the disk cache. A type held in a typed node's field is not a child node, so a plain walk of
  children would miss it, and a missing import fails the typed module's compile. Solution: the type model has a
  walk that yields every module a type names (`eachTypeModule`, a visitor over type kinds with its coverage row),
  and 5c2's collection gets a row for each typed node kind that runs it. The transitional raw type (below) carries
  its module list from its builder, the way 5c2 records modules for a `tsAnn` span (re-check how 5c2 does it: reuse
  the same record, never a scan). Run-types names (`RTUtils`, `RTValidationError`, `JsonSchemaDoc`, `PureFnId`, …)
  are 5e's references in the same record: the type model's run-types name kind feeds it the same way. Proof in the
  tree check: the modules the TS render printed equal the modules the
  tree records (both structural: the type printer reports each module it prints).
- **Shared typed sites are fed text by unmoved families.** `setLocalVarType` takes text from four families;
  dependency lookups and the pure fn fetch are built in shared code but also copied in `json_composite.go`.
  Solution: one transitional type kind, **raw type text** with its module list, so a shared site can take typed
  values now and text from unmoved families; the old string setters stay one-line wrappers that wrap their text
  (the coordinator's C2 rule from phase A, carried over). Each 7x removes its family's raw uses; part 8 deletes the
  kind and the wrappers. Rejected: converting the four families' `setLocalVarType` calls here (edits sibling
  families ahead of their part).
- **Text reads on signature text.** `NeverWireLookupType`'s prefix cut and `scriptcbuild`'s `"(v: unknown)"`
  prefix test read printed type text. Solution: with typed signatures both are field reads (the first parameter's
  slot is the wire; the first parameter's type is `unknown`). Related, so fixed here (repo rule), each with a test.
- **`placeholderRefs` builds tuple type text with a stand-in.** It writes `%X[0]` and replaces `%X` with `W_x` or
  `C_x` afterwards. Solution: build the typed tuple twice from one slot list (wire form `W` and `C`), no stand-in.
  The spelling stays byte for byte (`null | T_x[0]`, `...(T_x[2])[]`, `(T_x[1])?`, `(null | W_x[2][number])[]`):
  the type model has an explicit parenthesis kind, and the printer adds no parenthesis or space of its own.
- **The visitor rule.** A render that switches on node kind, and a printer that switches on type kind, are walks
  over kinds. Solution: one `renderVisitor` and one type printer visitor, every kind listed, no `default`,
  `panic("unreachable")` after, each with a coverage test that loops every kind and fails on one with no row (copy
  `TestNonDataAgreement_EveryKindHasARow`); seen failing with one row removed.
- **Kept prints in three modes would triple memory.** Solution: only the marked (production) print is kept, as
  today; JS and TS renders are not kept and never touch the kept text. They run only in tests in this part. After
  phase B no build-time read should remain, so part 8 decides keeping for its two production modes on measured
  numbers.
- **Speed.** The production print gains a kind switch and a mode argument. Solution: measure with part 2's harness
  (`BenchmarkRender` `all` and `validate`, `BenchmarkRenderParallel`), 10 interleaved rounds, benchstat; report, no
  threshold (the owner's standing rule for these numbers).
- **The umbrella assigns "signature templates" to 7a to 7k.** The signature table is one shared table read by shared
  walker code that no family owns; moving it row by row would need a dual-form reader (template or typed) for no
  safety gain, since the comparison tool proves every row at once. Solution: this part moves the whole table and
  `withRefs` goes here; 7x keep only their family's body spans and helpers. Decided (C23, see "Decided").

No other blocker found. Checked: the disk cache and entry graph store rendered text (no format change: this part
adds no stored field; 5c2 already stores the type module names); no marker API change (no paired `getRunTypeId`
tests); no docs page describes the generated code form; the JSON composite and factory-level text (override, typed
delegate, always-throw, `WrapClosure`) keep their spans until 7k and 8.

## Design

### End state of this part

**Node kinds and the render visitor.**

- Every node has a kind. Kinds after this part: text, glue (the builder's), the kinds phase B added (re-check), and
  the typed constructs below.
- One `renderVisitor(node, mode)`: one switch on the kind, every kind listed, no `default`, `panic("unreachable")`
  after. Modes:
  - **marked**: production. Plain code as today; a typed construct writes its TypeScript-only text inside `tsMark`.
    `Src()` is the marked render, kept on first print exactly as today (the first-print hook and the tree check
    keep working).
  - **js**: typed constructs write no type. Not kept.
  - **ts**: typed constructs write their type, no mark. Not kept.
- The glue print function takes the mode (`func(mode) string`); the builder's join is still the only one. In marked
  mode it reads children through `Src()` (kept), in the other two through the visitor with the same mode. Text in a
  text piece is printed as is in every mode, marks of unmoved families included (hence `JsText` / `TsText` in the
  equivalence checks, until part 8).

**The typed constructs** (node kinds; built only on a typed walker; on an untyped walker the constructor returns
the plain child or no node):

| Construct | Holds | js | ts | marked |
| --- | --- | --- | --- | --- |
| annotation | type, optional | nothing | `: T` or `?: T` | the same, inside marks |
| cast | expression child, type, TS-only parens, through `unknown` | the expression | `e as T`, `(e as T)`, `e as unknown as T` | the TS-only pieces inside marks |
| non-null | expression child | the expression | `e!` | `!` inside marks |
| type arguments | types | nothing | `<A, B>` | the same, inside marks |
| function | name or none, parameters (name, type or none, optional, default text), result type or none, body child | `function name(a,b){…}` | with `: T` / `?: T` per parameter and `: R` after | each type inside marks |

- The annotation is a separate piece because it follows a name written as text (`const r0`) or a parameter list;
  where the 5b1 pieces made the name a local value, the recipe may give that node the type instead (same print).
- If 5a2's "trailing `!`" fact prints a marked `!`, it becomes the non-null construct (one way to say it).

**The type model** (a small value tree, not code nodes, in its own file):

- Kinds: module (which module: `T`, `W`, `C`, `D`, class handler; and the type id), keyword (`any`, `unknown`,
  `string`, `null`, …), run-types name (`RTUtils`, `RTValidationError`, `RTValidationErrorPathSegment`,
  `JsonSchemaDoc`, `PureFnId`: names the typed module imports from run-types, 5e's references), index (base and a
  position or `number`), array, union, tuple (elements with optional and rest flags), parenthesis, function type
  (parameters with optional and rest, result), predicate (`v is T`), generic (name and arguments: `Exclude<…>`,
  `Record<…>`, `Map<…>`), index signature object (`{[k: K]: V}`), template literal, and the transitional **raw** text
  with its module list.
- The kinds cover the whole inventory in Context, so 7x never add one; a shape the re-check finds uncovered gets a
  kind here, with its rows.
- Three more kinds the part 7 plans need (C32): number literal (`-1` in `Extract<W_u, [-1, unknown]>[1]`), constructor
  type (`abstract new (...args: never[]) => T`), object type with named, optionally optional members
  (`{serialize?: F; deserialize: F}`).
- One printer visitor (TypeScript text, byte for byte today's spelling: the printer adds no space or parenthesis the
  emitters did not write; parentheses are an explicit kind). One `eachTypeModule` walk (a visitor too) yielding every
  type module and run-types name a type names; the printer reports each one it prints, so the tree check can
  compare.
- Module names come from one place: the existing `TypeRef` / `WireTypeRef` / `CompactTypeRef` spellings and the
  class serializer's `D_` / `__rtcs_` names; the wire model (`wire_model.go`) keeps deciding which module and which
  narrowing a wire position has.

**Typed signatures** (the first user, shared code no family owns):

- Each signature row holds typed values: outer parameters, inner argument types by position, the result (a type or
  a predicate), `loose`, the ctx fn return type. The `%` stand-ins become slots (root type, wire, compact, encoder
  input, clone wire, compact wire), filled from typed refs (the root's module types, or `placeholderRefs`' typed
  tuples under `fixedTuples`). `withRefs`, `withType` and every `%` template are gone.
- `FnType`, `KeyLookupType`, `NeverWireLookupType`, `innerArgType`, `innerResultFor`, `closureTypesFor`,
  `returnCast` return typed values. Callers that still build text (the factory types in `WrapClosure`,
  `override.go`, `typed_delegate.go`, `json_composite.go`) print them through the type printer into today's marked
  text: one-line wrappers, deleted by 7k and 8.
- The loosening choices stay where they are and pick typed values: the mutate families' `(v: any, ...rest: any[])`,
  the error collectors' `(v: unknown | T, ...rest: any[])` under `UntypedErrorCollectors()`, a never-written wire's
  `unknown` first parameter (now "the first parameter's slot is the wire", no prefix cut).
- `scriptcbuild`'s hint asks the typed signature whether the first parameter is `unknown`.
- The hand-kept list of run-types names per signature row that 5e adds ("until phase C, the names in signatures are
  recorded from a hand-kept list per signature row") goes: the names come from the typed row through
  `eachTypeModule`, into 5e's record.

**Shared sites that build typed nodes:**

- The inner function declaration `Compile` returns is a function node (name, typed parameters from `argsList`'s
  choices, result from `innerResultAnn`'s, body child: the root, or a text node of the body if phase B left it text).
  Printed in marked mode: the same string as today's `fmt.Sprintf`.
- The ctx fn declaration (5c1a's declaration node with 5b1a's value params) types its parameters and its return
  through the function construct. Its parameter types come from the signature, a typed local variable map, or the
  local's kind (5b2 replaced the prefix fallback), in today's order. The local variable map holds typed values; the
  string setter stays as a wrapper that stores raw text, for the four families until their 7x.
- The dependency lookup (`const <key> = utl.getRT<lookup>(<key>)!`) and the pure fn fetch (`utl.getPureFn<binding>(id
  as PureFnId)!`) are built with type arguments, cast and non-null. The pure fn fetch string form stays a wrapper for
  `json_composite.go` until 7k.
- What stays marked text here: every family body span (7a to 7k), the shared body helpers (`depValExpr`,
  `formatValExpr`, `indexKey` / `indexRead` / `rawKeyCopy`, the typed-wire builders, the wire model guards: the
  first 7x that reaches each), the factory level (8), the JSON composite (7k).

**Tests and test-only bookkeeping** (Tests below): the coverage tests, the tree check's equivalence and import
checks, and a test-only list of what has moved ("types on nodes"), which starts with this part's shared sites and
which each 7x extends with its family. For a listed family, the tree check also asserts no mark in its JS and TS
renders, and no implicit `any` left inside its nodes.

### The per-family recipe (what 7a to 7k follow)

Each 7x is one family (the umbrella's list), `complex` at most, after this part and in the order the 7x planning
sets. Its PR:

1. **Inventory** the family's TypeScript text: every `tsAnn` / `tsAnnIf` call in its files; every string type it
   hands to a shared typed site (`setLocalVarType`, a lookup, raw type text); every type spelled by concatenation
   (`TypeRef(id) + "[number][]"`, `"null | " + ref`); every closure or local the typed factory reads as an implicit
   `any` (the measurement method in Context, filtered to the family's nodes).
2. **Replace each span with a typed construct** holding a type-model value: annotation, cast, non-null, type
   arguments, function. No TypeScript written as text: every type goes through the model. The type is decided when
   the node is built, by the same function that builds the code, from the wire model where a wire type is meant.
   Typed choices (loose, scriptc capability, `fixedTuples`) stay where they are and pick typed values.
3. **Write the `any`s `tsannotate` adds inside the family's nodes**: `: any` on object-literal or uninitialised locals
   it inserts today, `?: any` on untyped closure parameters, `_` on unused loop variables (a TypeScript-only prefix
   piece decided when the node is built: the emitter knows whether it reads the name). Not the inner function's or
   the factory's parameters: those are shared, part 8. Because `tsannotate` only inserts where nothing is written,
   this is byte-identical before part 8 removes it.
4. **Shared helpers**: a helper several families call converts with the first family whose part reaches it: it gets
   the typed form, and its string form stays a one-line wrapper that prints the marked text, for families not yet
   moved. Never edit a sibling family's call sites. Known shared helpers: the typed-wire builders (`typed_wire.go`,
   `typed_wire_union.go`, used by parse, JSON restore and compact), `kinds.go`'s index key helpers, `depValExpr` /
   `formatValExpr`, the class serializer, `wireModel` guards, `pureFnFetch` (json composite). Part 8 deletes the
   wrappers.
5. **Drop the family's raw type text**: its `setLocalVarType` calls and any raw type it built pass typed values.
6. **Add the family to the test-only "types on nodes" list.** The tree check then fails on any mark in its JS or TS
   render, and on any implicit `any` inside its nodes, so a missed span cannot pass.
7. **Prove**: the part 1 comparison tool after the final rebase, every emit mode (`ts` is where a slip shows) and
   target, warm equal to cold (imports). The family's existing typed tests (`tsmark_test.go`,
   `module_typed_lookups_test.go`, `typed_wire_test.go`, `fixed_flip_test.go` and the like) pass unchanged; the
   scriptc strict lane passes with no pin raised. Seen failing once: put one `tsAnn` span back and watch the "types
   on nodes" check fail.
8. **Out of scope for a 7x**: the factory level, the inner function and ctx fn parameters, deleting `tsMark` and the
   text tools (part 8); another family's spans.

Sizing hint for the 7x planners (spans in the family's main files on main at eff0b4c, before shared helpers):
JSON clone prepare 23 plus the typed-wire builders it shares, parse with the typed-wire builders (19 in
`typed_wire.go`, 5 in `typed_wire_union.go`), the rest under 6 each. The family that takes the typed-wire builders
first carries them; the 7x planning picks which.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check.** Re-check every "re-check" in Context on merged main: phase B's node shape (kinds, ctx fns and
   context items as nodes, what is still text between `printResult` and `fnSlots`), how 5c2 records type modules
   for a `tsAnn` span, how 5e records run-types names (its per-row list for signatures), 5a2's trailing `!` fact,
   `codenode.Glue` only inside the builder, the readers of `JsText` / `TsText` /
   `tsMark` (expect only `fnSlots`), the `tsAnn` inventory. Fold the differences into this todo.
2. **Node kinds and the render visitor**, three modes, glue print taking the mode, `Src()` the kept marked render;
   the node kind coverage test; the tree check's equivalence check (JS and TS renders against `JsText` / `TsText` of
   the kept print) on every compiled tree. No typed node yet, so the equivalence is trivially met: this stage proves
   the render refactor alone.
3. **The type model**: kinds, printer visitor, `eachTypeModule`, raw text with modules; the type kind coverage test.
   Then the typed constructs as node kinds with their render rows, walker-gated constructors, their coverage rows,
   and their rows in 5c2's collection. The tree check's import comparison.
4. **Typed signatures**: rows and refs typed, `placeholderRefs` without the stand-in, the readers return typed values
   (text wrappers for the factory-level callers), `withRefs` / `withType` gone, `NeverWireLookupType` and
   `scriptcbuild`'s hint read fields. Signature tests updated to the typed rows, expected strings unchanged.
5. **Shared typed nodes**: the inner function and ctx fn declarations as function nodes, the typed local variable map
   (string setter as wrapper), the dependency lookup and pure fn fetch as typed constructs. The test-only "types on
   nodes" list with its checks, starting with these shared sites.
6. **Proof**: the comparison tool after the final rebase (full run, every emit mode and target, warm equal to cold);
   the benchmark run; the PR description carries both and the recipe pointer.

### On merge

Part 6 is ticked `done (#PR)` in the umbrella, its part 7 line points at this todo's recipe section (in
`docs/done/`), and this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`. The umbrella's part
7 line already drops "and signature templates" and part 8's list already drops `withRefs` (C23).

## Tests

- **Node kind coverage** (Go, new): loops every node kind and fails on a kind with no row. A row builds a sample node
  of that kind on a typed walker and gives its expected marked, js and ts render (for the typed constructs: the
  table in Design, parenthesised cast and `as unknown as` included). Seen failing with one row removed and with one
  construct printing its type in js mode.
- **Type kind coverage** (Go, new): loops every type kind; a row is a sample and its exact TypeScript spelling, and
  the modules `eachTypeModule` yields. Cases pinned byte for byte from today's output: `null | T_x[0]`,
  `...(T_x[2])[]`, `(T_x[1])?`, `(null | W_x[2][number])[]`, `(v: any, ...rest: any[]) => R`, `v is T_x`,
  `Exclude<T_x, string | number | boolean | null>`, `{[k: string]: W_x}`, `` `${number}` ``. Seen failing with one
  row removed.
- **Untyped walker** (Go, new): every typed construct constructor on an untyped walker returns the plain child or no
  node; a whole untyped render holds no mark (per family, over the nested-containers fixture).
- **Kept print** (Go, new): js and ts renders never set or read the kept text; `Src()` still prints once.
- **Tree check** (Go, existing hook, extended): on every compiled tree and every function node, `JsText(kept) ==
  JsText(js render)` and `TsText(kept) == TsText(ts render)`; the modules the ts render printed equal the modules
  the tree records (5c2's record); for a family or site on the "types on nodes" list, no mark in its js or ts render
  and no implicit `any` inside its nodes (`tsannotate.EmittedFunction` over the ts render of the node wrapped in a
  parameterless function changes nothing; test-only use of an existing parser, no text search). Seen failing on
  purpose for each assertion.
- **Signatures** (Go, existing, updated): `TestTsSignature_EveryFamilyHasARow`,
  `TestTsSignature_InScopeRowsAreNotLoose`, `TestKeyLookupType`, `TestNeverWireLookupType_CompactDecoder`,
  `TestTypedInput_SignaturesAndCtxFn`, `TestFixedTuplesNullPlaceholder_TypedRestAndEncoder`,
  `TestPlaceholderRefs_OnlyNullFreeRootTupleSlots` keep their expected strings (printed from the typed values). New:
  the never-wire first parameter is read from the slot, not text (a compact decoder row and a keyed one).
- **scriptc hint** (Go, `scriptcbuild`): the hint for a `(v: unknown)` family is unchanged, now from the typed
  signature; one row per hint branch.
- **Lifetime test** (existing): passes; the typed constructs are nodes in the tree, so they are watched. The function
  node is dropped with the tree.
- `TestTsMarks_*` stay (the marks live until part 8). Every `typefunctions`, resolver and `scriptcbuild` Go test
  passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); the JS suites pass on a bootstrapped host (`pnpm test`);
  the scriptc strict lane passes with no pin raised.
- The part 1 comparison tool: `SAME`, every emit mode and target, warm equal to cold, after the final rebase.
- No marker API change, so no paired `getRunTypeId` tests. Run the add-diagnostic checklist before editing
  `typefunctions/` (emit arms change shape, not behaviour).

## Docs

None, because generated output and every user-facing behaviour stay the same, and no page or agent doc describes the
internal code form. The visitor rule in `ts-go-runtypes/AGENTS.md` already covers the two new visitors; its
"Copy one" list may gain the node kind coverage test if the reviewer finds it a better model (agent doc, not a page).

## Fuzzing

None new: output is byte-identical and the comparison tool is the oracle. The equivalence check in the tree check is
itself an oracle over every tree the package tests build (marked render split vs the two real modes).

## Out of scope

- Each family's body spans, its shared helpers' typed forms, its raw type text and its body-level `any`s: parts 7a
  to 7k, by the recipe above.
- The factory level (`WrapClosure`'s types, `override.go`, `typed_delegate.go`, the always-throw factory),
  production rendering in js and ts modes (the tree living until `fnSlots`), the inner function's and ctx fns'
  explicit `?: any` / `_` and the factory's `_utl`, deleting `tsannotate.EmittedFunction`, `tsMark`, `JsText`,
  `TsText`, `tsAnn`, `tsAnnIf`, the marked mode, the raw type kind and every string wrapper: part 8. Part 8 may need
  to split (factory level as nodes, then the deletions); its planning decides.
- The JSON composite's own factory text and its `" => "` cut on lookup text: 7k.
- Deriving `W_` modules from encoder nodes: nobody (the umbrella's out of scope).
- Making kept prints smaller: not planned; part 8 decides keeping for the two production modes.

## Limits

- Until part 8, production still prints one marked string and splits it in `fnSlots`; the js and ts renders run
  only in tests. A bug in them shows in the tree check, not in shipped output.
- Until the last 7x, unmoved families keep marked text inside text pieces, and the "types on nodes" checks cover only
  listed families and the shared sites.
- Phase B's shape is assumed (Context); stage 1 may move pieces of this design between "already a node" and "typed
  node printed into text", without changing the surface or the recipe.

## Decided (coordinator C23, owner delegated, 2026-12-20)

1. **Signature templates move whole in part 6, not in 7a to 7k.** The table is one shared structure read by shared
   walker code; moving it per family would need a dual-form reader. Part 6 moves the whole table and deletes
   `withRefs`; 7x move body spans only. The umbrella's part 7 line no longer says "and signature templates" and part
   8's list no longer names `withRefs`.
2. **Body-level `any`s in each 7x, function and factory level in part 8** (recipe step 3): the family that writes a
   local knows its type, and the "types on nodes" check makes it complete per family.
3. **Keep the glue print function, taking the render mode as a parameter**, rather than turn glue into a list of text
   pieces and children read by the visitor: the owner chose "string or function" in phase A and nothing here needs
   the change.

## Done when

- Every node has a kind; one `renderVisitor` lists every kind and renders marked, js and ts; `Src()` is the kept
  marked render; the node kind coverage test passes and was seen failing with a row removed.
- The type model exists with its printer and module walk, both visitors, with a coverage test seen failing with a
  row removed; the typed constructs (annotation, cast, non-null, type arguments, function) are built only on typed
  walkers.
- The signature table, lookups and refs are typed; `withRefs`, `withType` and every `%` template are gone; no read of
  printed type text remains in `NeverWireLookupType` or `scriptcbuild`.
- The inner function and ctx fn declarations, the dependency lookup and the pure fn fetch are typed nodes; the local
  variable map is typed, its string setter a wrapper.
- The tree check proves, on every compiled tree, js and ts renders equal to the split marked print and the printed
  modules equal to the recorded ones; the "types on nodes" list exists with the shared sites on it; each check seen
  failing once.
- The comparison tool, full run after the final rebase, says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc strict lane passes with no pin raised; the benchmark table is in the PR
  description.
- The C23 decisions are applied; the umbrella is updated on merge (part 6 ticked, the part 7 line points at the
  recipe), this todo is in `docs/done/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
