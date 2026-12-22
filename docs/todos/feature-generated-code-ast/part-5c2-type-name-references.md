---
type: chore
spec: full-plan
size: complex
status: open
created: 2026-12-20
---

# Generated code as nodes, part 5c2: type module names are reference nodes

## Size

`complex`: one PR across three areas (the emitters in `cachegen/typefunctions`, the disk cache record, the resolver's
type module pass). It adds a node kind and a tree walk (visitor rule), changes the stored cache layout
(`FormatVersion` up once), converts the signature templates and about 45 places that write a type name, and carries a
temporary proof test the reviewer reads.

## Status

Part 5c2 of the `feature-generated-code-ast` umbrella (phase B). Waits for, in order: part 4, 5a1, 5c1, 5b1a,
5b1b, 5b2, 5a2 (phase B order, C37: 5a1 → 5c1 → 5b1a → 5b1b → 5b2 → 5a2 → 5c2 → 5e), and for the separate cache fix "a warm hit can keep a
stale type module name" (a fix todo of its own, being built now in another session). 5e comes after this part.

Must not run beside: 5c1, any 5b1 piece, 5b2, 5a2 (same walker, node and factory files), 5e (same `Entry`
fields, same cache record), the cache fix (same record). 5d and 5f share no file with it and may run beside.

Planned on main at eff0b4c, against the state the earlier parts leave (their todos in this folder). Every fact below
was measured on that main and must be re-checked in stage 1.

## Todo check (main at 9a641e4)

Every fact below was checked again after 5a2 merged. Scope, size and decisions stay; these change the edit list.

- **Names also sit in values.** Three of the 14 `Accessor.View` calls carry a type name: `castTS` (`(v as T_x)`),
  the read of a typed record's index and of a merged union member (` as W_x`). A value is one flat text leaf, so the
  value holds its cast's node, and the walk follows the steps a value spells, as `AppendLocals` does.
- **Writers, counted with gopls:** the five name helpers have 56 production uses: 47 write into a function, 7 write a
  type module or the class handler module (they stay text), one belongs to a scanner, one compares a result type.
- **A signature row needs no list of pieces.** Each of its types is fixed text plus at most one name at its end
  (`v is ` + the root's type), so a row type is a text and a slot.
- **More questions asked of type text than listed**, all answered by the row now: does a loose decoder return its
  class (a compare of result texts), is the first argument `any` (hoisted functions), is an argument optional (a `?`
  prefix), what does a composite's lookup return (a cut at the last ` => `, which 7h had).
- **`isIdentPart` and `isIdentStart`** serve only the scanners, so they go too.
- **The cache record holds prefix + hash per name.** `NodeRefs` already stores the structural id and hash of every
  node a body names and checks them on a hit, so a second structural id would repeat it. A name whose hash is not
  one of the entry's `NodeRefs` is not written, and is a miss when read. So is a class name: a program with registered
  classes never uses these caches.
- **The proof runs outside the repo**, as a Go build overlay (as in 5a2), over the Go suite and the comparison corpus.
  What stays in the repo is a check in the test hook every factory goes through: no text of a node or a value may
  spell a type module name.

## Problem

In typed output (emit mode `ts`) each type function names type modules: `T_<id>` (value type), `W_<id>` (JSON wire),
`C_<id>` (compact wire), `D_<id>` (a registered class's data type) and `__rtcs_<id>` (a registered class's typed
handler, a value). Each name needs an import line in the function's module:

```ts
import type {T_lBumV4u} from 'rtmod:/t/lBumV4u.js';
createRTFn: function g_A0Qb_EQsnFdC(utl: RTUtils): (v: T_EQsnFdC) => W_EQsnFdC {
  const A0Qb_lBumV4u = utl.getRT<(v: T_lBumV4u) => W_lBumV4u>('A0Qb_lBumV4u')!;
```

The emitter knows each name when it writes it, then throws that knowledge away. Later the resolver's type module
pass joins each entry's finished tuple text and scans it for the five prefixes to rebuild the import list. That is a
text search on generated code (the owner's rule forbids it), and it is loose: any word in the entry that looks like
`T_<live id>` (a user's property name, string literal, type name in the name slot, or an always-throw message) adds an
import that nothing uses, which fails `noUnusedLocals`.

The disk cache stores only the tuple text, so on a warm hit the scan is the only record of which types a function
names. Removing the scan therefore needs the names stored in the cache.

## Context

### How it works today (main at eff0b4c)

Paths under `ts-go-runtypes/pkg/` unless named.

- **Writers.** About 45 places in 12 emitter files write a type name, almost all inside TypeScript-only spans
  (`tsAnn`, `tsAnnIf`: text wrapped in the `tsMark` byte, kept for `createRTFn`, dropped from the JS `code` string).
  Counted by name helper calls (`TypeRef`, `WireTypeRef`, `CompactTypeRef`, `ClassDataRef`, `ClassHandlerRef`,
  `familyWireTypeRef`, the walk's `wireTypeRef`, `restoreObjectTypeRef`) per file: `typed_wire.go` 16,
  `json_prepare_clone.go` 11, `tsmark.go` 11 (signature machinery), `json_restore_clone.go` 5, `class_serializer.go` 4,
  `unique_key.go` 4, `class_handler.go` 3 (the `h/` module, not a function), `json_shared.go` 3, `typed_delegate.go` 3,
  `walker.go` 2, and one each in `formattransform.go`, `json_composite.go`, `remove_unknown_keys.go`,
  `typed_wire_union.go`. Re-check: find references of those helpers with gopls.
- **`__rtcs_<id>` is the one name in JS code**, not a TypeScript span: `classSerializeExpr` / `classDeserializeExpr`
  write `__rtcs_<id>.ser(v)` under static class handlers (scriptc). So the collection must walk the whole tree, not
  only TypeScript spans.
- **Signatures.** `familySignatures` (`tsmark.go`) holds one row per family tag; 16 rows hold placeholders (`%T`,
  `%W`, `%C` for the root's three names, `%I`, `%O`, `%P` for an encoder's input and wires). `withRefs` fills them by
  `strings.ReplaceAll` (27 lines of `tsmark.go` carry a placeholder, comments included). They give: the inner
  function's parameter types (`argsList`, `innerArgType`), its result (`innerResultAnn`), the factory's `utl` type,
  result type and loose cast (`ClosureTypes`), the first parameters of a hoisted ctx fn (`createFnInContext`), and
  `FnType` for the override redirect and the scriptc report.
- **Encoder refs under fixedTuples.** `placeholderRefs` (`json_shared.go`) builds `%I`, `%O`, `%P` as text for a
  root tuple with batch `null` slots (`[null | T_x[0], …]`), with its own `%X` fill.
- **Dependency lookup types.** Every `utl.getRT<…>('<key>')` lookup line spells the child's signature:
  `KeyLookupType`, `keyLookupTypeOf` (loosened for the mutate families and the scriptc error collector workaround),
  `NeverWireLookupType` (which reads the template's text with `CutPrefix(sig.params, "(v: %W")`). Written by the
  walker's `registerRTLookup` (`emitter.go`), the typed delegate and the JSON composite.
- **Stored local types.** `setLocalVarType` keeps a type text per local (`localVarTypes`, a string map on the walker);
  `createFnInContext` reads it to type a hoisted ctx fn's parameter. Six writers: `typed_wire.go` 3 (one fills a
  position template `%s` with `strings.Replace`), `typed_wire_union.go`, `json_prepare_clone.go`,
  `remove_unknown_keys.go`.
- **Four builders outside the walker** write names: the JSON composite (`json_composite.go`), the typed delegate
  (`typed_delegate.go`), the override redirect (`override.go`, via `FnType` / `closureTypes`), and the always-throw
  entry (writes none: its `createRTFn` slot is `undefined`).
- **The scan.** `addTypeModules` (`compiler/resolver/typemodules.go`) runs only when the emit mode writes types. For
  each `KindTypeFn` entry it joins `Args` and runs five scanners: `ClassHandlerRefsIn`, `ClassDataRefsIn` (both
  `class_serializer.go`), `TypeRefsIn`, `WireTypeRefsIn`, `CompactTypeRefsIn` (`tsmark.go`). All five sit on two text
  helpers, `prefixedRefsIn` and `spellsIdentifier`. Then it filters per kind and fills five import fields on
  `entrymodules.Entry` (`TypeImports`, `WireTypeImports`, `CompactTypeImports`, `DataTypeImports`,
  `HandlerImports`) and queues the type modules to build:
  - `T_`: kept if `resolve(id)` finds the node;
  - `W_` / `C_`: kept if the node resolves and its wire prints; an unprintable one is reported once
    (`CodeWireTypeUnprintable`) and dropped;
  - `D_` / `__rtcs_`: kept only for a registered class (`opts.ClassRegistrations`); `D_` also queues a `d/` module.
- **Order does not matter.** The import writer (`writeImportLines`, `entrymodules.go`) sorts and dedupes ids and skips
  ids with no module in the graph; the graph is a map iterated in random order already. So only the set of names per
  kind decides the output. Re-check: read `writeImportLines` and `typeImportLines` / `classImportLines`.
- **`TypeRefsIn`'s deps loop adds nothing.** It re-adds the entry's own and its deps' ids when `spellsIdentifier`
  finds `T_<id>`; ids are identifier characters only, so `prefixedRefsIn` has already found every such name.
  Re-check: the id alphabet (`runtype` hashing) and `isIdentPart`.
- **Nothing rewrites the TypeScript text after render.** `DropUnrenderedLookups` rewrites only the dependency-keys
  slot (no type names); `holeifyArgs` only holes default slots; `tsannotate.EmittedFunction` adds `: any`, `?: any`
  and `_` prefixes, never removes or adds a type module name. So the names the render prints are exactly the names
  the scan finds today, except user text (next point).
- **Where the scan and the render can differ:** the scan also reads user text in the tuple (the type name slot, quoted
  property names and string literals inside the `code` string and `createRTFn`, an always-throw message). It finds a
  name there only if that text spells a prefix plus a live type id as a standalone word. Type ids are short hashes, so
  no fixture is known to do it; the proof test (Tests) shows it on the whole corpus.
- **Caches.** `diskcache.RTEntry` (`cachegen/diskcache/format.go`, `FormatVersion` 31 on main) stores `Args` and the
  refs that let a hit rebuild the entry: `ChildRefs` (same-family deps as structural id + hash), `ElidedRefs`,
  `CrossFamilyRefs` (prefix + structural id + hash), `PureFnRefs`, `NodeRefs`, diagnostics. A hit is a miss when any
  stored hash no longer matches the live one. The JSON composite cache (`tryReadCachedCompositeEntry`) uses the same
  record type with `Args` and its root's NodeRef; every name a composite writes is about its own type id.
- **What is never cached:** entries of a program with class registrations or class wires (both caches are off then,
  so `D_` and `__rtcs_` names are never stored, only collected), option variants, the armed circular variant,
  always-throw entries, typed delegates, override redirects, composites with a cast stringify. The fingerprint
  includes the emit mode, so a `code` build never serves a `ts` build's entry.
- **NodeRefs (shipped).** Every node the walk pushed or an emitter resolved is stored as (structural id, hash, type
  name); a hit misses when a live hash or `TypeName` differs, and a build that minted a collision placeholder writes
  no entry. Every type name a cached body spells is one of its NodeRefs (a resolver test checks it), so this part
  can take a stored name's (structural id, hash) from them instead of adding its own drift check.

### The state this part starts from (after part 4, 5a1, 5c1, 5b1a, 5b1b, 5b2, 5a2)

Re-check each against the merged code; differences change the edit list, not the design.

- Every emitter returns nodes; `RTCode` is `{Type, Node}`.
- 5c1: hoisted declarations are declaration nodes, their uses are reference nodes and liveness comes from the
  references in the printed tree (no text scan is left, `EmitDependencyCall`'s leaf is a reference node). 5c1 also
  converts the factory level to nodes (coordinator decisions C19, C29): the walker entry's hoisted lines and body
  assembly, the override redirect, the typed delegate and the JSON composite's hoisted lines; the always-throw
  factory had nothing to convert (the runtime builds it). So an entry's whole factory is one tree when it is printed,
  and nothing printed in it is pasted text (5b2 removed 5c1's text-leaf fallback for parse pieces). 5c1 adds the
  node kinds and the one node-kind switch this part adds a row to.
- 5c1 left the signatures as text: C19 gives them to this part. The signature strings (`ClosureTypes`,
  argument list, inner result annotation, lookup types, ctx fn parameter types) still glue type names as text into
  those nodes.
- 5b1a, 5b1b / 5b2: accessor values and ctx fn nodes; ctx fn parameters come from the values, their types from
  the local kinds (5b2). `localVarTypes` may have
  moved onto the local's value: follow it wherever it lives.
- 5a2: `spellsIdentifier`'s other callers (the Map arm's dead-binding checks) are gone; 5c1 removed the liveness one.
  `TypeRefsIn` should be its last caller.
- Still text on purpose until phase C: `tsMark`, `tsAnn`, `JsText`, `TsText`, `withRefs` (part 8 deletes them), and
  every TypeScript-only span without a type module name.

### Decisions that bind this part

- Umbrella: "A use of a context item or a type module is a reference node. Live context items and imports come from
  the references in the printed tree. Code built and then dropped drops its references with it, which a record kept
  on the walker could not do."
- Umbrella: once the scan goes, the collected names are stored beside `ChildRefs` / `PureFnRefs`, `FormatVersion`
  goes up once, and a warm build imports exactly what a cold one does.
- Umbrella: while in review, keep the old scanner in a test only, run it over every emitted entry and assert it finds
  exactly the names the render collected; delete it before merge.
- Rejected by the owner (2026-12-19): passing facts down by hand (a `TypeRefs` list on `RTCode` merged at every glue
  line, or a record on the walker): as much work as the tree, and a missed merge fails silently.
- Phase B rule: output byte for byte the same, proven by the part 1 comparison tool after the final rebase.
- Coordinator C12: 5c2 stays in phase B; 5e after it. C19: 5c2 converts the signatures (the `%T` / `%W` / `%C`
  templates) along with the type names; 5c1 did the rest of the factory.
- Coordinator C22: unused imports the old scan found only in user text may be dropped, each named in the PR (as
  C17 for 5e). This is the only accepted output change in this part.
- Coordinator C17 (5e): 5e reuses this part's collection and cache record for the run-types names
  (`RTUtils`, `FnTypeEntry`, …), with its own format bump.
- Owner rule: never a regex or text search to read or change source code, generated or handwritten.

### Options rejected

- **Keep the scan, run it at store time only.** Still a text search on generated code, and still loose.
- **A side list on the walker** (`w.typeNames = append(…)` at each writer). The owner's rejection above; it also
  keeps names of text built and dropped (a pruned declaration, an elided child).
- **Collect on print** (a reference node records itself when its `Src` runs). Kept prints and build-time reads print
  subtrees that may be dropped, so print side effects over-collect. A walk over the final tree does not.
- **Fill the import fields directly at render** (`TypeImports` and friends hold unfiltered names, the resolver
  filters in place). It mixes "named" and "imported" in one field; a separate field keeps today's filter code as is.
- **Make the signature templates function nodes with typed parameters now.** That is phase C (part 6's typed node
  surface, 7a–7k per family). This part only stops filling them by text replace.
- **Fill templates by scanning for `%` markers.** A text read of hand-written template strings, the owner's rule.
- **Collect only inside TypeScript spans.** `__rtcs_<id>` is written in JS code.

## Blockers

- **The cache fix must be merged first.** Both change the same record and the same two cache paths. Solution: wait;
  stage 1 reads what it stored. Expected: one list of (structural id, hash) per entry, without the name kind, filled
  by the scanners at store time, plus a composite cache check. This part gives each pair its kind and fills it from
  the render. If the fix already stored kinds in this part's shape, re-judge the bump with the rule beside
  `FormatVersion` (layout and bytes unchanged → no bump) and say so in the PR.
- **A name the tree walk does not reach goes missing**, and a missing import fails the typed build (`Cannot find name
  'T_x'`). Risk: a name still glued as text somewhere 5c1 or this part did not convert. Solutions: every
  writer in the list above becomes a reference node (no type name is ever written as plain text, checked by the proof
  test); the proof test compares against the old scanner over the whole corpus; 5c1's tree-reach check (C13) runs
  first.
- **The tree must live until the factory is printed.** After 5c1 it already does (the factory is one tree). The walk
  runs right before that print, then the tree is dropped as today. The lifetime test keeps passing; re-check it.
- **Byte identity versus the scan's user-text hits** (Context). If the proof test finds a scan name that the render
  did not collect, it comes from user text and the old import was unused. Decided (C22): drop it, name it in the PR.
- **Visitor rule.** The collect walk is a walk over node kinds: one switch, every kind listed, no default arm
  (`panic("unreachable")` after it), with the coverage test the repo requires.

No other blocker found. Checked: `RTCode` and node types never leave the package; the five import fields keep their
meaning and their readers (`entrymodules`) do not change; type modules (`t/`, `w/`, `c/`, `d/`, `h/`) are built from
the type printers and are untouched (part 9); no marker API change (no paired `getRunTypeId` tests); no docs page
describes the scan.

## Decided (coordinator, C22)

The scan can find a name in user text (a property `T_<live id>`, a string literal, a type name); the render does
not. Such an import was always unused (it fails `noUnusedLocals`). If the proof test finds any, they go, each named
in the PR, as C17 allows for 5e's word scan. Expected count: zero.

## Design

### End state

- **A type name node.** A leaf node kind that names a type module: its kind (value, wire, compact, class data, class
  handler) and the type id. It prints `<prefix><id>`, the same text as today's helpers. The name helpers that the
  emitters call get node forms; the string forms stay only where the text is not generated code (`ClassRef` for the
  registration rewrite, the type module pass's `TypeText`, `entrymodules` import lines).
- **TypeScript spans with a name are nodes.** A node form of `tsAnn` glues text pieces and child nodes between the two
  marks, and returns no node in an untyped walk (so nothing is collected there, as today nothing is printed). Each of
  the ~45 writers builds its span with the name as a child. Helpers that return a span with a name
  (`typedTargetAnn`, `bindWireLocal`, `wireTypeRefOf`, `restoreObjectTypeRef`, `iterableTypeArgs`, …)
  return nodes; callers glue them as children. Spans with no module name (`: any`, `!`, `: RTUtils`) may stay text.
- **Signatures as pieces.** Each `familySignatures` row is written as a short list of pieces (text, or a slot: root
  value, root wire, root compact, encoder input, clone wire, compact wire). The fill walks the pieces and returns a
  node: text plus type name nodes, or the encoder refs' nodes. No `strings.ReplaceAll`, no `CutPrefix` on a template:
  `NeverWireLookupType` asks whether the first parameter's slot is a wire slot. The encoder refs (`typeRefs`) hold
  nodes; `placeholderRefs` builds its `[null | T_x[0], …]` forms as nodes (its `%X` fill goes the same way). Every
  reader of the signature (argument list, inner result, closure types, ctx fn parameters, lookup types, `FnType` for
  the redirect) glues the node. `FnType`'s one caller outside the package (the scriptc report reads whether it starts
  with `(v: unknown)`) asks the row's first parameter instead, or prints the node: pick the smaller change.
- **Stored local types are nodes.** The per-local type a hoisted ctx fn parameter reads is a node (the position
  template in `setWireLocalType` becomes a small builder per position).
- **One collection per entry.** Right before an entry's factory tree is printed, one walk over it gathers every type
  name node, deduped per kind in first-reach order. It runs in every builder that prints a factory: the walker's
  render, the JSON composite, the typed delegate, the override redirect (the always-throw factory names none; the
  noop short form has no factory). A text that is dropped before the print is not in the tree, so it adds nothing.
- **The entry carries the names.** `entryRender` and `entrymodules.Entry` get one field: the type names the entry's
  text spells, five id lists (one per kind), unfiltered. It is set on every rendered entry, cold or warm.
- **The caches store them.** The cache record's list (from the fix) holds, per name, its kind, the type's structural
  id and hash (the `CrossFamilyRef` shape: prefix + structural id + hash). Written from the collected names in both
  write paths (runtime fn and composite). A reader rebuilds the five lists with the live hashes; an unknown kind, an
  unknown structural id or a hash drift is a miss (the fix's rule). A write that cannot resolve a structural id
  aborts, like `cachedChildRefs`. `FormatVersion` up once, history line: "v<N> stores the type module names an entry
  spells, collected at render: the scan that rebuilt them from Args is gone."
- **`addTypeModules` reads the field.** Same five loops, same filters, same queues and diagnostics, each over the
  entry's list instead of a scanner's result. The five `*RefsIn` scanners, `prefixedRefsIn` and `spellsIdentifier`
  are gone (if a caller of `spellsIdentifier` or `isIdentPart` outside the scan survives, keep that one and name it in
  the PR). The deps argument and `entry.Deps` / `SoftDeps` reads in that loop go with `TypeRefsIn`.
- **Comments** that say the resolver scans the text (`Entry.TypeImports` doc, `ClassHandlerRefsIn` area, the
  `addTypeModules` doc) say what happens now.

### Stages (commits; each leaves the tree green and the output unchanged)

1. **Spec check.** Re-check every fact in Context on the merged main: the writer list, the signature rows, the stored
   local types, 5c1's factory nodes, 5c1's node-kind switch, what the cache fix stored, the callers of
   `spellsIdentifier` and `isIdentPart`. Fold differences into this todo.
2. **Type name node and collect walk.** The node kind, its row in every node-kind switch, the collect walk with its
   coverage test. Nothing uses it yet.
3. **Signatures and lookups.** Piece rows, node fill, encoder refs, lookup types, closure types, argument list, inner
   result, ctx fn parameters, stored local types. Output unchanged (the existing signature and lookup tests).
4. **Body writers.** The ~45 sites, file by file (one commit per family file is fine), plus `__rtcs_` in JS code.
5. **Collection and the entry field.** Each factory printer collects; the entry carries the names. Add the temporary
   proof test (Tests) here: from now until review ends it checks the scan and the field agree.
6. **Cache.** Both write paths store the names with kinds; both read paths rebuild them; `FormatVersion` up with its
   history line; warm equals cold test.
7. **Resolver reads the field.** `addTypeModules` loops over the entry's lists; the scanners and the two text helpers
   go. The proof test keeps its own private copy of the old scanner.
8. **Proof.** Comparison tool after the final rebase, every emit mode and target, cold and warm: `SAME`. Proof test
   result in the PR (corpus size, entries, names per kind, differences: expected none). Once review ends, delete the
   proof test (own commit), then the simplify-comments pass.

## Tests

- **Proof test, temporary** (Go, resolver level): renders the Go fixtures in emit mode `ts` (all families, typed
  input variants, fixedTuples, scriptc profile, a class registration fixture), and for every `KindTypeFn` entry runs a
  private copy of today's five scanners over its args and asserts the found ids, per kind, equal the collected field.
  Lives only while the PR is in review; deleted before merge (umbrella rule). Also run once over the run-types
  typed suites (the comparison tool's `ts` lane renders them) and report the numbers in the PR.
- **Dropped text adds nothing** (Go): a type whose walk builds a lookup or a span and then drops it (an elided noop
  child, a declaration 5c1's liveness prunes as dead) collects no name for it; the import list matches.
- **Untyped walk collects no type-only name** (Go): in emit mode `code`, the field holds no `T_` / `W_` / `C_` / `D_`.
- **Warm equals cold** (Go, disk cache): a live walker entry, a typed input variant that is cached, a JSON composite
  (each strategy), a fixedTuples encoder: cold render, warm render from the same store, equal field and equal module
  bytes, import lines included. With class registrations nothing is written (existing pin, re-checked).
- **Drift** (Go): the cache fix's test still passes with the new record (a changed type hash is a miss).
- **Record** (Go, `diskcache`): an unknown kind reads as a miss.
- **Collect walk coverage** (Go): one row per node kind; fails on a kind with no row (visitor rule).
- **Signature rows** (Go, existing `TestTsSignature_EveryFamilyHasARow` and the lookup type tests): the same text per
  tag, typed input and loose variants; one test that `NeverWireLookupType` gives today's text for a wire and a compact
  child.
- Every Go test passes (`go -C ts-go-runtypes test ./pkg/... ./cmd/...`); `pnpm test` on a bootstrapped host; the
  scriptc strict lane with no pin raised. No marker API change, so no paired `getRunTypeId` tests. Run the
  add-diagnostic checklist before editing `typefunctions/` (emit arms change shape, not behaviour).

## Docs

None, because typed output, imports and every user-facing behaviour stay the same, and no page describes the scan.

## Fuzzing

None new: the oracle is the old scanner (proof test) and the comparison tool.

## Out of scope

- The run-types names (`RTUtils`, `FnTypeEntry`, …) and the word scan in `withTypedHeader`: part 5e, which reuses
  this part's collect walk and cache record (its own format bump).
- Hoisted declarations, liveness, the factory nodes and `EmitDependencyCall`'s leaf: part 5c1 (done before
  this).
- Type modules' own names (`t/`, `w/`, `c/`, `d/`, `h/`): part 9 (done); `ClassRef` and `TypeText` stay strings.
- Signatures as function nodes with typed parameters, type spans as node fields: parts 6 and 7a–7k.
- `tsMark`, `tsAnn`, `JsText`, `TsText`, `withRefs`, `tsannotate.EmittedFunction`: part 8.
- Import path placeholders (`rtmod:`): part 5f.

## Limits

- TypeScript spans with no module name stay marked text until phase C; only names are nodes.
- The proof covers the corpus the Go fixtures and the run-types suites render; a name path no fixture reaches is
  covered by construction only (no writer writes a name as text).

## Done when

- No code reads an entry's text to find a type module name: the five `*RefsIn` scanners, `prefixedRefsIn` and
  `spellsIdentifier` are gone, and `addTypeModules` reads the entry's collected names.
- Every type module name in a function is a type name node; the signature rows are pieces, filled without text
  replace or prefix checks.
- Both disk caches store the names with kind, structural id and hash; `FormatVersion` is up once with its history
  line; a warm build renders and imports exactly what a cold one does (tests above).
- The proof test ran in review and found no difference (or each one is a user-text import dropped and named in the
  PR, C22), then was deleted before merge.
- The comparison tool, after the final rebase, says `SAME` in every emit mode and target, cold and warm, apart from
  the C22 drops named in the PR; all Go and JS
  tests pass; the scriptc strict lane raises no pin.
- The umbrella's part 5c2 line is ticked `done (#PR)` and this todo is in `docs/done/feature-generated-code-ast/`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
