---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 7f: types on nodes in parse and JSON compact

## Size

`complex`: one PR in `cachegen/typefunctions`: parse's own spans and its typed parse walk (about 13 spans, the restore
object `any`s in the parse object builders), the ten parse and compact registry rows, the call-site switches compact
needs, and the deletion of every typed-wire wrapper 7d2 left. Merged from the umbrella's 7f (parse) and 7e (JSON
compact) under the owner's balance rule (O1): compact has no span of its own once the clone parts have typed its
helpers (two call sites, one restore object line), too small for its own review.

## Status

Part 7f of the `feature-generated-code-ast` umbrella, phase C. Folds the umbrella's 7e (JSON compact).

- Waits for part 6, 7a, 7h (typed `classRebuild` is 7a's; 7h only to keep the order), 7d1 (typed
  typed clone accumulator through 7a) and 7d2 (typed typed-wire builders and restore object helpers).
- Last of the part 7 PRs. Order: 7a → 7h → 7d1 → 7d2 → 7f, then 8a → 8b. 7h may run beside it if it has not merged
  yet (no shared source file); 8a waits for both.
- Must not run beside part 6, 7a, 7d1, 7d2, 8a, 8b.

## Problem

Same as every 7x (part 6's todo, Problem). Parse (eight registry rows: clone, mutate and compact strategies, with
strict and union-keys variants) annotates its result arrays and union locals, and under typed input runs the typed
parse walk (class parse, map parse, union parse arms). JSON compact (`compactForJson`, `compactFromJson`) annotates
through helpers the clone parts own, plus one restore object line of its own.

## Context

### What parts 6, 7a, 7d1 and 7d2 leave (plan against it; stage 1 re-checks)

Part 6's typed node surface, type model, typed signatures (ctx fn parameters as a function construct) and "types on
nodes" list (part 6's todo, Design and "The per-family recipe"). Typed helpers with string wrappers still called by
parse and compact: from 7a (`castTS`, `asTypeOfCode`, `typedTargetAnn`, `indexKey`, `cloneTypeAnn`,
`classRebuild`), 7d1 (`rawKeyCopy`, the wire type ref), 7d2 (the typed-wire builders, the restore
object annotation and init cast). This part is the last caller of most of those wrappers.

### Inventory (main at 191f505, non-test call sites on the Go AST; re-count in stage 1)

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

Parse's own spans (6):

- array and tuple results `const r: unknown[]` (4, in the array and tuple parse);
- the union try arm's `let el: any` (a member that rebuilds its value reassigns a narrowed local);
- the union group's hoisted boolean predicate passes its ctx fn parameter as text `name: any`: it becomes a typed
  parameter of part 6's ctx fn construct.

The typed parse walk (7): ` as T_x` on the parsed root, ` as string` in class parse, `!` in map parse, the bare object
wire binding `: Exclude<W_x, string | number | boolean | null>`, the required read accessor (` as W_x[…]`, `!`), the
union parse arms' `: T_x`.

Calls to the 7d2 builders and to the restore object helpers from the parse files and the typed parse walk (`brandValue`
8 calls in parse alone, the wire local binding, tuple builders, restore object annotation and cast in the parse object
builders): switch to the typed forms.

JSON compact: no span of its own. Encode calls `cloneTypeAnn` (switch to the typed form);
decode's typed restore and typed parse (`typed_wire_compact.go`) call the restore object helpers, `brandValue` and the
wire local binding (switch); decode's keyed rebuild writes `const r = {…}` with no annotation (its own restore object
line).

Body-level `any`s (the deleted scratch measurement described in part 7a's Context):

- parse: `: any` on object result locals (`const r0`, 8 to 22 per row over that fixture, most in the mutate strategy)
  where the restore object annotation is empty, and on the compact strategy's `const src0` (8 per compact row);
- compact restore: `: any` on its restore object local (30 over the fixture), `: any[]` on an empty list
  (`const t0 = []`, seen by part 6 in the comparison corpus);
- compact encode: `: any` on the loose `const _r` accumulator (4), from the clone accumulator path, and `_` on a loop
  variable or a closure parameter nothing reads (`for (const e0 of v)`, `function(e0: T_x)`, corpus).

## Blockers

- **The wrappers' last callers are here.** Solution: after the switches, every string wrapper of the typed-wire
  builders, the restore object helpers, `brandValue`, `cloneTypeAnn`, `castTS`, `asTypeOfCode`,
  `typedTargetAnn`, `indexKey`, `rawKeyCopy` and the wire type ref that has no caller left is deleted
  here (C16). Part 8b deletes whatever is still left (it should be none; stage 1 lists them).
- **Object result `any`s in parse and compact.** The parser adds `: any` where the restore object annotation is
  empty, and on compact's untyped source local. Solution: the same typed `any` answer 7d2 gave restore clone, now for
  these callers; compact's own restore object line and the source local write their annotation construct. Re-check
  each path against the parser's rule; the "types on nodes" check proves it per render.
- **The hoisted predicate's parameter is text today.** Solution: `createFnInContext` takes `codenode.Param`s
  and `typeCtxFn` keeps a type already set; the predicate passes one typed `any`.
- **Mark grouping, typed choices**: as in every 7x (allowed while `factory.slots` is the only reader; typed input, the
  compact strategy and scriptc capabilities pick typed values where they are).

None other found. Checked: no marker API change, no cache or wire change, no docs page. Parse's error paths are
values since 5b2 and carry no type text.

## Design

### End state

- Parse's spans and the typed parse walk's spans are constructs; the hoisted predicate's parameter is typed.
- Compact calls only typed helpers; its restore object, list and source locals write their `any`, its unread names their
  `_`.
- No string wrapper of a typed helper is left in the typed-wire, clone, index key or accessor helpers (listed in the
  PR if one survives, with its caller).
- The eight parse rows and the two compact rows are on the "types on nodes" list. After this part every walker family
  is listed.

### Stages

1. **Spec check.** Re-count, re-measure the body-level `any`s on the corpus shapes, list the wrappers and their
   callers. Fold differences in.
2. **Typed parse walk.** Constructs; switch its builder calls.
3. **Parse's own spans and the hoisted predicate.** Constructs; the parse object builders' `any`s; list the eight
   rows.
4. **Compact.** Switch its call sites; its own `any`s; list the two rows.
5. **Delete the wrappers with no caller.**
6. **Proof.** Seen failing once with a span put back; the comparison tool full run after the final rebase.

## Tests

- Existing, expected strings unchanged: the parse tests (`parse_*_test.go`), `TestTypedWireParse_BreaksNonRootObjectCycle`,
  `typed_wire_test.go` parse and compact rows, `json_compact_wire_type_test.go`, `union_flat_compact_test.go`,
  `wire_compact_keyed_test.go`, `TestSignatureText_EveryFamily`, `TestRenderTypedDepLookups_NestedContainers`
  (`parseClone` row), `TestRepeatedIndexSignatureSweepsOnce` (compact rows), `fixed_flip_test.go`.
- New: an untyped parse object result and a compact restore object write `: any` from the node; the hoisted predicate
  renders its typed parameter.
- The "types on nodes" check covers all ten rows; seen failing once.
- Go and JS suites as usual; the comparison tool, full run after the final rebase, `SAME` in every emit mode and
  target, warm equal to cold; the scriptc suites (full run and `--fixed-tuples`) with no skip count or pin raised.

## Docs

None, because output and user-facing behaviour stay the same and no page describes the generated code form.

## Fuzzing

None new: byte-identical output, the comparison tool is the oracle.

## Out of scope

- The other families: 7a, 7h, 7d1, 7d2.
- The factory and function level (`_utl`, `_v`, `?: any` on the inner function's and ctx fns' parameters), the
  override redirect and typed delegate, deleting `tsannotate.EmittedFunction`: part 8a. `tsMark`, the text tools, the
  marked mode and any wrapper still left: part 8b.

## Limits

- Until 8b, production still prints marked text and splits it.

## Done when

- Every span in the inventory is a construct; parse's and compact's untyped locals write `any`; the wrappers with no
  caller are gone.
- All ten rows are on the "types on nodes" list; the check was seen failing once.
- The comparison tool's full run after the final rebase says `SAME` in every emit mode and target, warm equal to
  cold; all Go and JS tests pass; the scriptc suites pass with no pin raised.
- The umbrella is updated on merge, this todo moves to `docs/done/feature-generated-code-ast/` with `final-size`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
