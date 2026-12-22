---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 5c2: type module names are reference nodes

## Size

`complex`, and it stayed so. It crosses three areas (the emitters in `cachegen/typefunctions`, the disk cache record,
the resolver's type module pass), converts the signature table and 47 places that write a type name, and raises
`FormatVersion` once.

## Status

Part 5c2 of the `feature-generated-code-ast` umbrella (phase B). Came after 5a2; 5e comes after it and reuses its walk
and its cache record.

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

## What a name could be missed or doubled by

- **Names also sit in values.** `(v as T_x)` is one flat leaf, an accessor. A cast on a value holds the node it was
  printed from (`Accessor.Cast`), and the walk follows the steps a value spells: base and index, never the origin of a
  local, whose own line says it.
- **`__rtcs_<id>` is JS code**, not a TypeScript span (`__rtcs_x.ser(v)`), so the walk covers the whole tree.
- **Code built and then dropped** is not in the printed tree, so its names add nothing. This is why the names are
  gathered from the tree and not on a list kept by the walker.
- **User text.** The old scan also read the user's strings and names in the entry. `v.text === 'T_<live id>'` imported a
  type nothing used, which fails `noUnusedLocals`. That import is gone (C22), the one accepted output change.
- **What is never cached:** entries of a program with registered classes, option variants, always-throw entries, typed
  delegates and redirects. So a stored record never holds a `D_` or `__rtcs_` name.

## Decisions that bound this part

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
- **Store an index into `NodeRefs` instead of prefix + hash.** An index needs a range check, and a reordered or edited
  list would point at another type without anyone noticing. A hash that is not in `NodeRefs` is a miss.

## Design

- **A type name node** (`codenode/typename.go`): a leaf of kind `KindTypeName` holding its `TypeModule` (value, wire,
  compact, class data, class handler) and printing `<prefix><id>`. `Named` with no id is no node.
- **TypeScript spans with a name are nodes.** `tsSpan` glues text and nodes between the two marks and gives no node in an
  untyped walk. Spans with no name (`!`, `: RTUtils`) stay `tsAnn` text. Where untyped code asks whether a name
  exists (`wireNameOf`), it gets the `TypeName` and not a node, so the JS cannot change.
- **Signature rows** hold each type as a text and a slot (`rowType`). `typeRefs` fills a slot with a name node, or with
  the tuple `placeholderRefs` built. The questions once asked of the printed type are asked of the row: `TakesUnknown`
  (the scriptc report's hint), `neverWire`, the JSON composite's swapped lookup result, a loose decoder that returns its
  class.
- **Stored local types are nodes** (`localVarTypes`), dropped with the walk's other nodes.
- **One collection per entry.** `factory.slots` walks the tree it just printed (`codenode.TypeNames`), typed output only.
  Every builder of a factory goes through it: the walker entry, the JSON composite, the typed delegate, the redirect.
- **The entry carries the names** (`entrymodules.Entry.TypeNames`), cold or warm; `addTypeModules` reads that one list
  with one switch on the module. Same filters, same queues, same diagnostics as before.
- **The caches store them** as prefix + hash (`diskcache.TypeNameRef`), in both write paths. `FormatVersion` 32.

### Found on the way, fixed here

- scriptc's report told a user of a `typedInput` validator that it "takes `unknown` input", because the hint read the
  plain signature. It asks the variant's own row now and stays silent.

### Stages

1. **Todo check** against main, and the old signature texts pinned in a table for every family.
2. **The name leaf**, the collect walk and casts on values.
3. **Signatures, lookups, stored local types, body writers**; the names gathered at print and kept in both caches.
4. **The resolver reads the record**; the scanners and their helpers go.
5. **The scriptc hint**.
6. **Specs** that named what went.

## Tests

- `TestTypeNames_*` and the kind rows (`codenode`): the walk over every kind of node and step, each kind with a row.
- `signature_text_test.go`: every family's types, pinned on the old code, unchanged after.
- `checkTypeNames` in the tree check: on every factory the package's tests build, no text of a node or a value spells a
  type name. `TestTreeCheck_FailsOnATypeNameSpelledAsText` shows it fail.
- `TestDiskCache_TypeNamesReplayAsWritten`, `TestDiskCache_TypeNameRecordEdited`: warm equals cold; an unknown prefix, a
  class prefix, a hash that is no `NodeRef` is a miss; reordered `NodeRefs` still name the right types.
- `TestDiskCacheDrift_TupleStrategies_*`: warm equals cold for every JSON strategy, short and fixed tuples.
- `TestDiskCacheDrift_TypedBuildCachesWhatAnUntypedOneDoes`: no entry drops out of the cache over a name.
- `TestScriptcClassReg_NeverUsesTheDiskCache_*`: a program with a registered class neither writes nor reads an entry, so no
  stored record ever needs a class name.
- `TestDiskCacheDrift_EveryNamedTypeIsRecordedAndANodeRef`: what a cached text names (read with the TypeScript parser) is
  exactly its record.
- `TestFunctionTypeImports_AreTheNamesUsed_*`: each function module imports the names its code uses and no other (so code
  built and then dropped adds none), all five kinds, both ways of asking for a type.
  `TestFunctionTypeImports_IgnoreUserText_*` failed on the old code.
- `TestReport_TypedInputValidatorGetsNoHint`: failed on the old code.
- Twelve planted mistakes (a cast, a signature or a handler spelled as text, a step or a line not walked, a name not
  written, a stored name taken without its node, …): each fails a test.

No marker API change, so no new `getRunTypeId` pair is required; the import tests ask both ways anyway.

## Docs

None: no user-facing behaviour changes, and no page describes the scan.

## Fuzzing

None new: the comparison tool and the TypeScript parser are the oracles.

## Out of scope

- The run-types names of a typed module (`RTUtils`, `FnTypeEntry`, …) and the word scan in `withTypedHeader`: 5e.
- Types as node fields, the marks and `TsText` / `JsText`: parts 6 to 8.
- Type modules and the class handler module, which are not function code: parts 9 and 7h.

## Result

- Output comparison against main at 9a641e4: SAME on all 32 runs. No input of the corpus held such user text.
- The old scanners ran beside the new record, outside the repo: 68,622 functions and 98,256 names over the corpus, cold and
  warm, 0 differences; 1,561 functions and 3,964 names over the Go suite, where only the new test for user text
  differs.
- Cost: untyped render 5.3% fewer allocations and 14.9% fewer bytes. Typed render 2.0% more allocations, 0.4% fewer bytes:
  a name in a signature or a cast is a node of its own where one joined text stood.

## Done when

- No text search decides which type modules a function imports; the five scanners are gone.
- A warm build imports exactly what a cold one does.
- All Go and JS tests pass. Same bytes, so scriptc gets nothing new to compile.
- The output comparison is SAME after the final rebase, but for imports that only user text caused.
