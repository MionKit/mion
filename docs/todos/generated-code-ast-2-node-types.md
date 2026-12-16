---
type: chore
spec: guidelines
size: feature
status: blocked
created: 2026-12-16
---

# Types on generated code nodes

## Size

feature: every emitter family gives its nodes a type, one family per PR, then the text tools that patch types in
afterward go.

## Status

Blocked until generated function bodies are a node tree (nodes carrying only their source text) and the owner gives
the go-ahead. Before any build, the implementer investigates in depth and settles every open question with the owner.

## Intent

Each node gets an optional type. The same function that builds a node's code builds its type, so code and type
cannot drift. One render prints JS (types skipped) or TypeScript (types written). Nothing scans, rewrites or
re-parses the text afterward to find or add types.

## Findings (context for the implementer)

Measured on main at 4b9c4b8, paths under `ts-go-runtypes/pkg/cachegen/typefunctions/` unless named.

Where types come from today in a typed function module (emitMode `ts`):

```ts
import type {T_lBumV4u} from 'rtmod:/t/lBumV4u.js';
createRTFn: function g_A0Qb_EQsnFdC(utl: RTUtils): (v: T_EQsnFdC) => W_EQsnFdC {
  const A0Qb_lBumV4u = utl.getRT<(v: T_lBumV4u) => W_lBumV4u>('A0Qb_lBumV4u')!;
  ... items: v.items.map(function(e0: T_lBumV4u){ ... })
```

- **Signatures** (`(v: T_x) => W_x`, the inner function's parameters and result, the `utl.getRT<...>` lookup type):
  `tsSignature` templates with `%T`, `%W`, `%C`, `%I`, `%O`, `%P` filled by string replace (`withRefs`,
  `tsmark.go:230`). With nodes, a function node holds each parameter's type and its result type as fields.
- **Types inside bodies** (`e0: T_x`, `as T_x`, `!`, `: T_x[number][]`): about 130 `tsAnn` calls in about 20 files
  write TypeScript-only text wrapped in `tsMark` (`tsmark.go:17`). `fnSlots` (`module.go:1177`) strips the marks
  for the JS `code` string and keeps their content for `createRTFn`. With nodes, the type is a node field the JS
  render skips.
- **Annotations patched in by a parser**: in emitMode `ts`, `fnSlots` runs `tsannotate.EmittedFunction`
  (`module.go:1184`), which parses mion's own emitted factory with the TypeScript parser and inserts `?: any`,
  `: any` and `_` prefixes. The emitters know every parameter they write, so nodes can carry this directly.
  `tsannotate.Function` and `TypedFunction` on user pure fns stay: mion did not write that code.
- **Imports found by scanning text**: `addTypeModules` (`compiler/resolver/typemodules.go:73`) joins each entry's
  args and searches them for `T_`, `W_`, `C_`, `D_`, `__rtcs_` prefixes (`TypeRefsIn` `tsmark.go:68` and siblings,
  `ClassHandlerRefsIn` / `ClassDataRefsIn` in `class_serializer.go`) to decide which type modules a function
  imports. With nodes, the render collects the type names it actually printed, so text that was built and then
  dropped (a `tsAnn` span in untyped mode, a pruned declaration, an elided child) never adds an import. An unused
  type-only import fails `noUnusedLocals`.
- **Cache**: `diskcache.RTEntry` (`diskcache/format.go:97`) stores only the rendered text, so on a cache hit the scan
  is the only record of which types a function uses. Once the scan goes, the collected names are stored beside
  `ChildRefs` / `PureFnRefs` and `FormatVersion` (now 30) goes up once. A warm build must import exactly what a cold
  one does.
- **Where type text comes from**: body annotations and the `W_` / `T_` module declarations read the same wire model
  (`wire_model.go`), so they agree. Keep that: a node's type names a module (`W_x`, narrowed by position like
  `W_x[number]`) or spells a small atomic type inline.
- **Wire types do not come from the encoder's code.** An experiment (2026-12-13, flat object, nested Map/Set,
  discriminated union) replaced the printed `W_` with `ReturnType<typeof encoder>`: it failed to compile, since
  bodies annotate their own locals with `W_`, and no body infers a union's merged wire shape. Deriving `W_` modules
  from encoder nodes would change output and needs its own decision with that evidence.
- **Rendering twice**: JS and TypeScript come from one tree, rendered once per mode; no re-walk of the type graph.
  `tsMark` exists today only so one render gives both outputs; the tree makes it unnecessary.
- **Loose bodies need explicit `any`.** When `Walker.useLooseInner` (`walker.go:781`) fires, argument 0 is typed
  `any`, closure parameters stay untyped and `tsannotate` fills the implicit `any`s (`v?: any`, `const r0: any = {}`).
  Without `tsannotate`, those nodes must say `any` themselves, byte for byte. Separate scriptc work shrinks that gate;
  keep the two in step.
- **Lookup types are not the plain signature.** `KeyLookupType` / `NeverWireLookupType` (`tsmark.go`) loosen a
  dependency lookup for the mutate families (`looseLookupTags` `:332`) and for the error collectors under a scriptc
  workaround (`errorCollectorTags` `:337`). Under `fixedTuples` an encoder's input and wires differ from
  `T_` / `W_` / `C_` (`placeholderRefs`, `json_shared.go:68`). Each stays a typed choice made when the node is built.
- **Decisions read from emitted type text**: `json_prepare_clone.go:947` checks `TsText(v)` for a trailing `!`. With
  typed nodes that is a node field.
- **scriptc workarounds** read a `Profile` capability, never the target or the emit mode
  ([typefunctions/AGENTS.md](../../ts-go-runtypes/pkg/cachegen/typefunctions/AGENTS.md)). Node types follow the same
  rule.
- **Proof the new import record is complete**: while each part is in review, keep the old scanner in a test only,
  run it over every emitted entry and assert it finds exactly the names the render collected. Delete it before merge.

## Parts

1. A typed node surface and the two-mode render, with the visitor coverage test the repo requires
   ([ts-go-runtypes/AGENTS.md](../../ts-go-runtypes/AGENTS.md)). `complex`. open
2. Families move their `tsAnn` spans and signature templates to node types, one PR each, typed output
   byte-identical, plain JS byte-identical. The implementer sizes and orders them, each `complex` at most. open
3. Text tools gone: `tsMark`, `JsText`, `TsText`, `tsAnn`, the `*RefsIn` scanners and `withRefs`,
   `tsannotate.EmittedFunction`; collected type names stored in the disk cache. `complex`. open

## Out of scope

- Type modules (`t/`, `w/`, `c/`, `d/`, `h/`) stay separate files: many functions share them and a type can name
  itself across modules. How those modules name their children is separate work.
- Module layout: no files merge.

## Docs

None, because generated output and every user-facing behavior stay the same.

## Done when

- No emitter writes TypeScript text by hand; types are node fields.
- No scan, rewrite or re-parse of emitted text decides a type or an import.
- Every emitted module is byte-identical in every emit mode and target, and a warm build imports what a cold one does.
- The scriptc strict lane passes with no pin raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
