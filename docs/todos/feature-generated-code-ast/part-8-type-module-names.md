---
type: chore
spec: guidelines
size: complex
status: blocked
created: 2026-12-16
---

# Type modules print their children's names directly

## Size

complex: crosses the type printer, the data-only and wire generators and the resolver, and changes how a generator
reports its dependencies.

## Status

Part 8 of the `feature-generated-code-ast` umbrella, independent of the other parts. Waits for the owner's
go-ahead. Before any build, the implementer investigates in depth and settles every open question with the owner.

## Intent

Typed output gives each type its own module: `t/<id>` exports `T_<id>`, `w/<id>` exports `W_<id>`, `c/<id>` exports
`C_<id>`. A module names each child type by the child's module name:

```ts
import type {T_q0KSFHF} from 'rtmod:/t/q0KSFHF.js';
export type T_EQsnFdC = {items: T_q0KSFHF; name: string; when: Date};
```

Those modules stay: they print each type once, many functions share them, and a type can name itself across
modules. What goes is how the name gets there. Today the printers write a hidden placeholder, and the resolver scans
the text for placeholders and replaces them. The name is known when the child is printed, so the printer should
write it and record the dependency at that moment.

## Findings (context for the implementer)

Measured on main at 4b9c4b8, paths under `ts-go-runtypes/pkg/` unless named.

- **Placeholder**: `typeprint.ModuleRef` (`typeprint/helpers.go:84`) returns `DeclRef(key)` (`:13`), the text
  `\x00t:<id>\x00` (or `w:` / `c:`). The data-only generator (`convert/dataonlygen.go`) and the wire generators
  (`cachegen/typefunctions/json_wire_type.go`, `json_compact_wire_type.go`) use it.
- **Scan and replace**: `addTypeModules` (`compiler/resolver/typemodules.go:73`) reads the placeholders back with
  `DeclRefKeys` to queue child modules and fill import lists (`:226`, `:263`, `:291`, `:327`, and in
  `wirePrinter.allReachable` `:56`), then turns them into names with `ReplaceDeclRefs` (`:232`, `:269`, `:297`,
  `:333`).
- **Equality by rewriting**: to decide `W_<id> = T_<id>` and `C_<id> = W_<id>`, `wireEqualsValue` (`:170`) and
  `compactEqualsWire` (`:190`) rewrite every `w:` placeholder into `t:` (or `c:` into `w:`) and compare strings.
  Printing the wire form with value names for its children and comparing gives the same answer with no rewrite.
- **Plain (bare) types from #814**: merged as a `bare` field on the data-only printer context
  (`convert/printdecl.go:77`, `convert/print.go:51`), set from `Profile.BareTypeModules()` in `typemodules.go:75`,
  and checked inside the generator's own arms (`convert/dataonlygen.go:11`, `:171`, `convert/printtype.go:237`).
  The repo's visitor rule ([ts-go-runtypes/AGENTS.md](../../../ts-go-runtypes/AGENTS.md)) says an output is its own
  `typeprint.Generator` and never a flag picking another output inside an arm. The bare print should become its own
  generator (or the type module generator's own choice), fixed in this work.
- **Placeholders that stay**: `convert` source conversion and `compiler/apitypes/outside.go` choose the final name
  per output file (import aliases, `MakeUniqueName`), so the name really is not known at print time there.
  `DeclRef`, `ReplaceDeclRefs` and `DeclRefKeys` keep serving them.
- **Recursion** needs nothing new: a module-worthy child is always its own module, so a cycle crosses modules by
  name, and type-only imports may cycle.
- **Cache**: type modules are not in the disk cache; no format change.
- **Behavior to keep in `addTypeModules`**: a type the printer cannot spell is reported once
  (`CodeWireTypeUnprintable`, `CodeValueTypeUnprintable`); a registered class's `T_` is the class itself; a class
  with `serialize` owns its wire (`ClassWires`: the stated `W`, or `any` when that cannot be printed, and its `C_`
  reuses the `W_`); a registered class gets a `d/<id>` data type and an `h/<id>` handler module.
- **Proof**: while in review, keep the placeholder path in a test only and assert both paths print the same modules
  with the same import lists. Delete it before merge.
- Work unifying the visitor pattern across `typeprint.Generator` overlaps here: align with it first.

## Out of scope

- Function bodies and how they name types: separate work on generated code nodes.
- Module layout: no files merge.

## Docs

None, because generated output and every user-facing behavior stay the same.

## Done when

- The type module path writes no placeholder and runs no `DeclRefKeys` / `ReplaceDeclRefs`; each generator records
  its children as it prints them.
- The bare print is a generator choice, not a flag read inside arms, with the visitor coverage test.
- Every type module is byte-identical, in every emit mode and target, bare and not.
- The scriptc strict lane passes with no pin raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
