---
type: chore
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-18
---

# Emitted data types are always plain: no format brands, no user metadata

## Size

medium: one PR in the Go resolver (type printer, target profile, type module builder) plus tests and todo text.
It removes an option and adds nothing. Generated output stays byte-identical.

Final: as sized.

## Problem

Generated code types its values with `T_<id>` modules, one per type, written only in typed builds
(`emitMode: 'ts'`, which `--target scriptc` turns on). Today they print plain types:

```ts
// user type
interface User { email: TF.Email; name: TF.String<{maxLength: 20}>; weight: number & {unit?: ['kg']} }
interface Cart { skus: TF.FormattedArray<string[], {minItems: 1}>; tags: TF.FormattedSet<Set<TF.Lowercase>, {maxItems: 5}> }
// emitted today
export type T_User = {email: string; name: string; weight: number};
export type T_Cart = {skus: string[]; tags: Set<string>};
```

The plain print is not our own rule, though. It is a switch wired to an entry of the scriptc bug registry
(`tuple-branded-string-members`). Change that entry and brands come back into every `T_`:

```ts
export type T_User = {email: TF.String<{mockSamples: ['a']}>; weight: number & T_meta; ...};
```

A Go test even pins that brands come back. Plain emitted types must be mion's own rule, with no link to scriptc
or any of its bugs.

## Context

**Owner rule:** emitted code never carries metadata. Metadata is data in the run types cache: format params,
`mockSamples`, user metadata. Generated code reads it as values (the validator bakes in `maxLength: 20`, the email
regex), never from a type. Reflection keeps working because the cache is untouched. Only the printed type text
drops it. Owner's words: "the only thing that matters for that to work is the type of the runtype structures in
the cache that holds all data." And: "we should not rely on scriptc fixing the bug."

**How the type printers work today:**

- One shared walk prints a run type as TypeScript text. Each output plugs in its own printer, with two hooks that
  matter here: one spells a format brand in place of the base kind, one adds the user metadata intersection.
- **Wire types (`W_<id>`, `C_<id>`)**: always plain. Both hooks return the base.
- **Data types (`T_<id>`)**, the data-only printer: plain only while its `bare` option is on. The option also
  makes the collection step skip the `TF.FormattedArray` / `FormattedSet` / `FormattedMap` / `FormattedObject`
  wrapper. One switch covers primitives and collections.
- The `bare` option is set in one place, the type module builder, from the target profile capability
  `BareTypeModules`. That capability reads the scriptc registry entry, scope `typed`, so it is on for every typed
  build, Node included.
- Function bodies hold no brand text anywhere: `T_` modules are the only place.
- **User-facing printers keep brands on purpose**: the API types package for clients (declaration printer) and
  `mion convert` (source printer). A client reflects on those types again, so they must keep the same type ids.
- Confirmed by compiling a demo with `mion compile --emit-mode ts` on the Node target: every `T_` and `W_` module
  was plain. The user's own source, copied to the output, keeps `TF.Email` as written.

**History and rejected ideas:**

- The plain print shipped on 2026-12-16 as a scriptc workaround. This todo makes it permanent and owned by mion.
- The earlier plan was two PRs, one for primitives and one for collections. Dropped: one switch already covers
  both.
- Spelling `mockSamples` as `string[]` in emitted code: not needed, because emitted code prints `string` with no
  params at all. Spelling it as `string[]` in the library's format types: rejected, because the resolver reads the
  sample values from the literal tuple type, and `string[]` erases them.
- Under the visitor work, the owner decided "bare printing is an option field, not its own printer." With one form
  left there is no variant, so no option. The decision is not overturned: its subject goes away.

**What this does not cover:** hand-written code typed with a format, like a user's `const e: TF.Email` or mion's
own tests typed with `TF.Email`. Those use the library's format types, not emitted ones. The registry entry stays
to describe them.

**Order with other work:**

- No open work edits these files now. The visitor printer rework (`Generator` to one `PrintVisitor` per printer)
  waits on the type module naming rework, which waits on the owner.
- This lands first and leaves those two plans one option lighter.

## Blockers

None found. Checked:

- **Other users of the branded `T_` print:** none in production. The type module builder is the only caller, and
  only tests build the printer with `bare` off.
- **Cache fingerprint:** the profile key lists the active registry entries. The entry stays, same scope, so the
  key and every disk cache path stay the same.
- **Registry rules:** an entry may have no capability (13 of 32 already do). The test that every capability is a
  profile method, and back, passes once the method and the field both go. The JS contract test (guide row, sites,
  pins) is unaffected: the entry keeps its guide text and its site.
- **Wire equals data:** the builder writes `W_<id> = T_<id>` when both print the same. Plain `T_` is what makes
  that hold for formatted types today. Permanent plain keeps it.
- **Registered classes:** their data type (`d/<id>`) uses the same printer, so it is plain too. It already is today.
- **Docs:** the scriptc guide already says `T_` holds no format brands or metadata. Its bug table row ("Generated
  format code reads such a value as a plain string") stays true.

## Design

**End state:**

- The data-only printer has one form, plain. Its format hook never spells a brand. Its metadata hook returns the
  base. The collection step skips the `TF.Formatted*` wrapper whenever the data-only printer asks. The
  declaration and source printers keep the shared brand, metadata and wrapper steps unchanged.
- The type module printer takes no `bare` argument. The print context loses its `bare` field.
- The `BareTypeModules` capability is gone. The registry entry stays with no capability: its why, guide row and
  site describe hand-written code only. Nothing in the registry can change emitted types any more.
- How the collection step knows to skip the wrapper is up to the implementer, inside the visitor rule: the
  data-only printer's own `case` answers the base text, or the shared step asks the printer. Never a type test on
  the printer, never a new option.

**Rejected:**

- Keep the option and always pass `true`: leaves a branded `T_` path nothing uses.
- Keep the capability but mark it "never fixed": the plain print is a mion rule, not a scriptc workaround.
- Print `StripRunTypeMeta<T>` / `DataOnly<T>` in emitted code: scriptc cannot evaluate a mapped or conditional
  type statically, and `T_` modules never import user types.

**Stages**, each leaving the tree green:

1. The data-only printer prints plain always. The option, the capability and its registry field go. The type
   module builder stops reading the profile for it.
2. Tests move to the new rule (below).
3. The todos that describe the bare option or tie the plain print to the registry entry are updated: the visitor
   printer part, the type module naming part, and the typed `TF.Email` test values todo.

## Plan amendments (approved 2026-12-18)

Plan review asked for these; they shipped:

- **No format imports from the type module printer.** With plain printing nothing on the data-only path sets an
  import need (only the brand and wrapper steps do), so `TypeModuleText` returns just the text. The type module
  builder's two `FormatImports` assignments and the `W_ = T_` check on them went. The `FormatImports` field stays:
  registered classes set it.
- **One native class switch.** `nativeClassBase` spells a native class and names the wrapper a Map / Set may take.
  `nativeClassText` wraps that through the shared collection step for the declaration and source printers. The
  data-only printer's class case calls the base; its array and object cases call `typeprint.ArrayText` /
  `typeprint.ObjectText` directly.
- **Registry `why` keeps only what scriptc does.** The sentence tying plain `T_` modules to the entry went.
- **The plain printer test file is `printdecl_plain_test.go`.**
- **Umbrella text too.** The visitor umbrella's variant example and owner decision named bare printing: updated.


All Go unit tests. No marker API change, so the paired `getRunTypeId` call shapes do not apply.

- **Type module printer:** over every format family and metadata shape, no `T_` holds a brand, a `&`, a metadata
  key or a format import (the existing plain test, now with no switch).
- **User-facing printers:** the declaration and source printers keep every brand. The coverage half that checks
  every format family has a member stays. The half that printed branded `T_` modules goes.
- **Type module builder:** `T_` is plain on the scriptc target, on a Node TS emit, and with every registry entry
  treated as fixed. That last case is the new pin: no registry change can bring brands back. It replaces the test
  that pins brands coming back.
- **Print coverage per kind:** one type module column instead of a branded and a bare one.
- **Registry:** existing tests pass unchanged.
- **Byte-identical output:** `gen/types` of a TS emit (Node and scriptc) is the same before and after, and the
  strict scriptc lane raises no pin.

## Docs

None, because the scriptc guide already describes `T_` as plain, and user-facing behavior does not change.

## Out of scope

- Hand-written code typed with a format (`const e: TF.Email`) under scriptc: library format types, separate work.
- The collection brand workaround in the run-types package (`#collection-brand`): library types, not emitted code.
- The `as string` casts on typed format reads: they exist for union narrowing, not brands.
- The visitor printer rework and the type module naming rework: they rebase on this.

## Done when

- `T_` modules print plain on every target with no switch, and stay plain with every registry entry treated as
  fixed.
- No `bare` option, no `BareTypeModules` capability. The registry entry has no capability.
- Declaration and source printers keep every brand.
- Generated output and the cache fingerprint are byte-identical on Node and scriptc. No scriptc pin raised.
- The todos that described the bare option or tied it to the registry entry are updated.
- The simplify-comments pass ran on every touched source file, committed on its own (no pages touched, so no
  simplify-docs pass).
