---
type: chore
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-16
---

# Type modules print their children's names directly

## Size

complex: crosses the type printer, the data-only and wire printers and the resolver, and changes how a printer
reports its dependencies.

Final: complex, as planned: four packages, one new resolver test file, and a before/after dump to prove the output.

## Status

Done. Part 9 of the `feature-generated-code-ast` umbrella, independent of the other parts.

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
  `\x00t:<id>\x00` (or `w:` / `c:`). The data-only printer (`convert/dataonlyprinter.go`) and the wire printers
  (`cachegen/typefunctions/json_wire_type.go`, `json_compact_wire_type.go`) use it.
- **Scan and replace**: `addTypeModules` (`compiler/resolver/typemodules.go:73`) reads the placeholders back with
  `DeclRefKeys` to queue child modules and fill import lists (`:225`, `:262`, `:290`, `:325`, and in
  `wirePrinter.allReachable` `:56`), then turns them into names with `ReplaceDeclRefs` (`:231`, `:268`, `:296`,
  `:331`).
- **Equality by rewriting**: to decide `W_<id> = T_<id>` and `C_<id> = W_<id>`, `wireEqualsValue` (`:169`) and
  `compactEqualsWire` (`:189`) rewrite every `w:` placeholder into `t:` (or `c:` into `w:`) and compare strings.
  Printing the wire form with value names for its children and comparing gives the same answer with no rewrite.
- **Plain types**: the data-only printer has one form, plain, with no option: its `Format` hook spells no brand,
  its `Meta` hook returns the base, and its array, object and class cases skip the `TF.Formatted*` wrapper
  (`convert/dataonlyprinter.go`). Keep it that way.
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
- **Two text decisions see the placeholder, not the name** (checked 2026-12-19 on main's Go suite): union arms are
  sorted on their text, and a placeholder starts with `\x00`, so module names always sort first; `WrapForSuffix`
  skips parens only for a plain name, so an array of a union prints `(T_x)[]`. Printing the name moves both:
  `T_BZl8cq8 | T_KTWRGx0 | Date | string` becomes `Date | T_BZl8cq8 | T_KTWRGx0 | string`, `(T_tjWyHMW)[]` becomes
  `T_tjWyHMW[]`. A type module's imports follow its text order today, so they move too; they get sorted by id.
  The owner accepted these three kinds of byte change on 2026-12-19: same types, typed output only.
- **Proof**: a before/after dump of every `t/`, `w/`, `c/`, `d/` module (text and import lists) and every function's
  import lists, over the Go suite and the run-types suites in emit mode `ts`. Each difference falls into one of the
  three accepted kinds, with none left over. A test-only placeholder path cannot run: the data-only printer has no
  option, so nothing prints placeholders any more.
- Each type printer is a `typeprint.Printer` (four hooks plus one `PrintVisitor` switch): re-check this plan
  against `Printer` + `PrintVisitor`.

## Out of scope

- Function bodies and how they name types: separate work on generated code nodes.
- Module layout: no files merge.

## Docs

None: typed output changes only in the three accepted byte kinds, and no user-facing behavior changes.

## Done when

- The type module path writes no placeholder and runs no `DeclRefKeys` / `ReplaceDeclRefs`; each printer records
  its children as it prints them.
- The data-only printer stays plain, with no option.
- Every type module means the same type, in every emit mode and target. The only byte changes are union arm order,
  no parens around a bare module name, and import lines sorted by id (the owner's call, 2026-12-19), pinned by tests.
- The scriptc strict lane passes with no pin raised.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan (approved 2026-12-19)

Todo check: no commit since this todo (a0d09fb) touches typeprint, convert, `typemodules.go`, the wire printers,
entrymodules or apitypes; no part merged yet. The facts hold; line numbers moved by one.

1. `typeprint`: `ModuleRef(w, n, prefix)` returns `prefix + id` for a nested module-worthy node and records the id on
   the walk; `Walk.Modules()` lists them, deduped, in first-use order. `TypeModuleKey` / `ID`, `WireModuleKey` / `ID`
   and `CompactModuleKey` / `ID` go. `DeclRef`, `ReplaceDeclRefs` and `DeclRefKeys` stay for `convert` and `apitypes`.
2. Data-only printer: `Reference` spells `T_`, no option. `TypeModuleText` returns the text and the recorded modules.
3. Wire printers: each takes its child prefix at construction, read only in `Reference`; `Text` returns the text and
   the modules. One helper builds the shared encoder context, so the compact printer holds no clone printer.
4. `addTypeModules`: four cached printers (`W_`, `W_` printed with `T_` names, `C_`, `C_` printed with `W_` names).
   The alias checks compare printed texts, no rewrite. Import lists are the recorded modules, sorted by id.
5. Every place that adds parens before `[]` or `?` and can run in a type module gets a pin: `ArrayText`,
   `TupleMemberText` (optional, rest), and the wire slot (array, Set, long tuple rest; a short tuple rest shows as
   `W_<id> = T_<id>`). Three cannot run: `SetItemText`'s wrap (its only caller passes `false`), `UnionText`'s
   function-arm wrap (the data-only printer drops function arms first, the wire printers do not use `UnionText`),
   and a wire optional member (short tuples print `(x | null)?`, fixed tuples `x | Absent`, neither through the
   wire slot).
6. No printer drops printed text that names a module, so nothing unused is imported. A lasting test parses every
   type module with the TypeScript parser and checks its `import type` names equal the module names its type uses.

## Shipped

The plan above, as written. Proof: the before/after dump, each difference read back with the TypeScript parser and
sorted into the three accepted kinds. Nothing left over in any run; no function's import list and no `d/` module
changed.

| Run (emit mode `ts`)                                     | Distinct records | Changed | Arm order | Parens (t / w / c) | Imports sorted (t / w / c) |
| -------------------------------------------------------- | ---------------- | ------- | --------- | ------------------ | -------------------------- |
| Go suite (`./pkg/... ./cmd/...`)                         | 895              | 35      | 5         | 9 / 7 / 2          | 6 / 5 / 5                  |
| run-types vitest, `vitest.ts-emit.config.ts`             | 11122            | 150     | 12        | 28 / 16 / 4        | 32 / 35 / 23               |
| scriptc suites (short, fixed tuples, `--target scriptc`) | 11897            | 179     | 13        | 33 / 16 / 4        | 49 / 43 / 21               |

A record can change in more than one way, so the kind columns can add up to more than the changed count.

The scriptc strict lane ran on both sides: every "strict build fails within its pin" line is the same before and
after, and no pin is raised.
