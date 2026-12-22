---
type: chore
spec: full-plan
size: complex
final-size: complex
status: done
created: 2026-12-20
---

# Generated code as nodes, part 6: a typed node surface and the two-mode render

## Size

`complex`, and it stayed so: one area (`cachegen/typefunctions`), two abstractions every later phase C part builds on
(node kinds one visitor prints as JS or as TypeScript, and a small TypeScript type model with its own printer), and the
shared signature table as their first user. No family body touched.

## Status

Part 6 of the `feature-generated-code-ast` umbrella, the first part of phase C. Came after all of phase B. Parts 7a, 7h,
7d1, 7d2 and 7f (one or more families each) follow the recipe below; 8a and 8b remove what is left.

## Todo check (main at 5eb8a40)

Every fact was checked again on main with phase B merged. Scope, size and decisions stay; these changed the design.

- **Glue is a list of pieces, not a function.** Phase B turned the glue node into texts and children, so no glue print
  function takes a mode: the mode lives in the printer.
- **Type modules and run-types names are one thing**, `codenode.TypeName` (module and id), with one walk
  (`codenode.TypeNames`), the one the disk cache record is made from. The type model has one name kind, and that walk
  reads types too.
- **Most casts sit on values.** `(v.a as T_x)` is a `codenode.Accessor` whose text holds the cast, so a cast and a `!`
  exist both for a node and for a value.
- **`JsText`, `TsText` and `tsMark` have one production reader**, `factory.slots`.
- **An added path parameter carried its mark in untyped output too.** It is a typed parameter now, built only when
  typed.

## Problem

Typed output (emitMode `ts`) and plain JS come from one string. Every TypeScript-only fragment is text between two mark
bytes (`tsMark`, `\x02`), written by `tsAnn` and its siblings. `factory.slots` drops the marked spans for the JS string
(`JsText`), keeps their content for the typed one (`TsText`), then re-parses the typed factory to add the `any`s and `_`
prefixes no emitter wrote (`tsannotate.EmittedFunction`).

```text
function A0Qb_inner(v\x02: T_inner\x02)\x02: W_inner\x02{return {name:v.name}}
JS: function A0Qb_inner(v){return {name:v.name}}
TS: function A0Qb_inner(v: T_inner): W_inner{return {name:v.name}}
```

The umbrella's end state: a node holds its type as a field, one tree prints as JS (types skipped) or TypeScript (types
written). Families move there one at a time, so this part had to let marked text and typed nodes live in one tree.

## Design

Paths under `ts-go-runtypes/pkg/cachegen/typefunctions/`.

### One tree, three prints

`codenode.printer` holds a mode and has one visitor over node kinds (`nodeVisitor`):

| Mode | Who | A typed construct writes |
| --- | --- | --- |
| `Marked` | `Src()`, production, kept as before | its TypeScript text between marks |
| `JS` | `codenode.PrintAs(root, codenode.JS)`, tests only | no type |
| `TS` | `codenode.PrintAs(root, codenode.TS)`, tests only | its type, no mark |

`PrintAs` keeps nothing and also returns the type names it wrote. A family's own marked text is printed as is in every
mode, so the checks compare through `JsText` / `TsText` until 8b.

### The typed constructs (`codenode/typed.go`)

| Constructor | JS | TypeScript |
| --- | --- | --- |
| `Annotation(of, optional)` | nothing | `: T`, `?: T` |
| `Cast(child, of, form)` | child | `e as T`; `InParens`: `(e as T)`; `GroupsChild`: `(e) as T`; `ThroughUnknown`: `e as unknown as T` |
| `NonNull(child)` | child | `e!` |
| `Unread(name)`, or a `Param`'s `Unread` | the name | `_name`: nothing reads it |
| `TypeArguments(types...)` | nothing | `<A, B>` |
| `Function(FunctionCode{Name, Params, Result, Body, Returns})` | `function n(a,b){…}` | each `Param`'s type and the result |

On a value of the walk: `Accessor.As(of, form)` and `Accessor.NonNull(typed)` do the same and stay values.

### The type model (`codenode/tstype.go`)

`TSType` is immutable data. Kinds and constructors:

| Constructor | Spelling |
| --- | --- |
| `NameType(TypeName)` | `T_x`, `W_x`, `RTUtils`: a name the module must import |
| `WordType(word)` | `any`, `string`, or a name the module has already |
| `NumberType(-1)` | `-1` |
| `of.At(2)`, `of.Items()`, `of.Array()`, `of.Parens()` | `T[2]`, `T[number]`, `T[]`, `(T)` |
| `UnionType(arms...)`, `TupleType(TSItem...)` | `A \| B`, `[A, B?, ...C[]]` |
| `FunctionType(result, params...)` | `(v: A, w?: B, ...rest: C[]) => R` |
| `ConstructorType`, `AbstractConstructorType(instance, params...)` | `new () => T`, `abstract new (…) => T` |
| `PredicateType("v", of)` | `v is T` |
| `GenericType(name, arguments...)` | `Exclude<A, B>`, `new Map<A, B>` through `TypeArguments` |
| `ObjectType(TSItem...)` | `{a?: A; b: B}`, and `{[k: string]: V}` with a member named `[k: string]` |
| `CodeType(node)` | a type a family still writes as a node; 8b removes it |

- The printer adds no space and no parenthesis of its own: `Parens` is explicit.
- **A nil type is no type, and every constructor given one returns nil.** So an untyped walk that starts from nil builds
  nothing, and a construct given nil returns its child, or no node.
- A type outlives its walk, so it holds no node (`CodeType` aside, which only a walk's own local types use).

### Gating (`tsonly.go`)

`w.ts()` is a `tsOnly`: `only(type)` and `nonNull(child)`. In untyped output
each hands back what it was given or nil. The shared words are there too: `typeAny`, `typeUnknown`, `typeNull`, ….

### First users

- **Signature rows**: a row's type is a `rowType`, one entry of a list, and `typeRefs.typeOf` is the one switch that
  says which `TSType` it is. `tsSignature.fnType`, `closureTypes` and `placeholderRefs` return types.
- **Shared sites**: the inner function (`innerParams`, `innerResultType`), hoisted functions (`typeCtxFn`,
  `addedParamType`), the factory header and its return cast (`newFactory`), the dependency lookup (`rtLookup`), the pure
  fn fetch (`pureFnFetch`, one form for walkers and composites) and the `!` on a read (`EmitContext.nonNull`).
- **Local types**: `Walker.setLocalType(name, type)`. `setLocalVarType` takes a node and wraps it in `CodeType`, for the
  families that still write one.

### Checks (test only, `render_check_test.go`)

On every tree the package tests build:

- the JS print equals `JsText` of the kept one, the TypeScript print equals `TsText` of it, and the names written equal
  `codenode.TypeNames`;
- untyped output holds no mark (the composites, the redirect and the delegate have no walker, so their own tests look);
- for a family on the `typesOnNodes` list: no marked text, and `tsannotate.EmittedFunction` finds nothing to type inside
  the inner function's body.

`TestSharedSites_WriteNoMarkedText` holds the shared sites to the first half of that. `typesOnNodes` starts with
`jsonSchema`, which has no type of its own to move. Growing it is how a 7x part proves it is complete.

## The per-family recipe

For parts 7a, 7h, 7d1, 7d2 and 7f. Nothing here needs a new kind, mode or check; a type shape that seems missing is
almost surely a combination of the table above.

1. **Inventory.** gopls references of `tsAnn`, `tsAnnIf`, `tsSpan`, `tsSpanIf`, `named`, `valueRef`, `setLocalVarType`,
   `Accessor.View` and `Accessor.Cast`, limited to the part's files. For the `any`s nobody writes, add the family's
   registry key to `typesOnNodes` and run the package tests: each panic names one spot.

2. **Name types through the walker**, so untyped output builds none. The first 7x adds this helper beside `only`:

   ```go
   func (ts tsOnly) name(name codenode.TypeName) *codenode.TSType { // nil in untyped output, nothing built
       if !ts || name.ID == "" {
           return nil
       }
       return codenode.NameType(name)
   }
   value := ctx.walker.ts().name(valueName(rt.ID))   // T_x
   wire := ctx.walker.ts().name(wireNameOf(ref, ctx)) // W_x or C_x
   ```

   Everything built on a nil type is nil, so no further `if typed` is needed.

3. **Swap each span.**

   | Today | Becomes |
   | --- | --- |
   | `"const r", w.tsAnn(": any"), " = …"` | `"const r", codenode.Annotation(w.ts().only(typeAny), false), " = …"` |
   | `w.tsSpan(": ", w.valueRef(id), "[number][]")` | `codenode.Annotation(value.Items().Array(), false)` |
   | `w.tsSpan(": null \| ", w.valueRef(id))` | `codenode.Annotation(codenode.UnionType(typeNull, value), false)` |
   | `w.tsAnn("("), node, w.tsSpan(") as ", ref)` | `codenode.Cast(node, value, codenode.GroupsChild)` |
   | `w.tsAnn("("), node, w.tsSpan(" as ", ref, ")")` | `codenode.Cast(node, value, codenode.InParens)` |
   | `w.tsSpan(" as unknown as ", ref)` after a node | `codenode.Cast(node, value, codenode.ThroughUnknown)` |
   | `v.View(w.tsAnn("("), w.tsAnn(" as any)"))` | `v.As(w.ts().only(typeAny), codenode.InParens)` |
   | `v.Cast("", w.tsSpan(" as ", w.named(name)))` | `v.As(w.ts().name(name), 0)` |
   | `node, w.tsAnn("!")` | `w.ts().nonNull(node)`; a value: `ctx.nonNull(v)` |
   | `"new Map", w.tsSpan("<", args, ">"), "()"` | `"new Map", codenode.TypeArguments(key, value), "()"` |
   | `"function(e0){return ", body, "}"` | `codenode.Function(FunctionCode{Params: …, Body: body, Returns: true})` |
   | `w.setLocalVarType(name, node)` | `w.setLocalType(name, type)` |

   - The shared words (`typeNull`, `typeAny`) are never nil. `UnionType(typeNull, value)` is still nil in untyped
     output, since one nil arm makes it so; a type made of words alone needs `only`.
   - `v.View("(", w.tsAnn(" as any")+")")` has **real** parentheses, printed in JS too: keep them as code,
     `v.As(w.ts().only(typeAny), 0).View("(", ")")`.
   - A `let` or `const` inside a longer text needs its own piece: end the text after the name, add the annotation, go
     on.
   - A cast that is a value must stay a value (`As`), or the accessor facts (`isDirectRead`, paths) are lost.
   - `CodeType` is not a way out: a listed family may not use it.

4. **Write what the parser adds inside the body**, exactly as it does, or the output moves. Measured over the comparison
   corpus (typed, scriptc and fixed-tuples runs of run-types, typed run of the router):

   | Family | Adds | Where |
   | --- | --- | --- |
   | validate | `?: any` | arrows called in place, `((dtp) => …)(v)`, `((s) => …)(v)` |
   | | `: any` | locals with no value in a longer `let`, `let i = 0, start = 0, pos, name;` |
   | | `_` | `for (const item0 of …)`, `for (const entry0 of …)` |
   | validation errors | the same three | the same helpers |
   | unknown keys | `?: any`, `: any` | `.map(function(e0){…})`; `const _r = {}` |
   | JSON keyed prepare | `: any[]` | `const ml0 = []` |
   | JSON keyed restore, format transform, `jsonSchema` | nothing | |
   | JSON clone prepare, compact prepare | `: any`, `_` | `const _r = {…}`; `for (const e0 of v)`, `function(e0: T_x)` |
   | JSON clone restore, compact restore | `: any`, `: any[]` | `const r0 = {…}`; `const t0 = []` |
   | parse, every row | `: any` | `const r0 = {…}`, `const src0 = {…}` |

   - `: any` goes on a local with no value or an object literal, `: any[]` on an empty list, `?: any` on a closure's
     parameter: `codenode.Annotation(typeAny, true)` after an arrow's name, or `Param{Type: typeAny, Optional: true}`.
   - `_` goes before a name nothing reads, in typed output only. Ask the body, not its text:
     `unread := bool(w.ts()) && !codenode.ReadsLocal(body, e0)`, then `Param.Unread` on a closure's parameter, or
     `codenode.Unread(e0.Node())` for the name in a loop's head.
   - Leave the inner function's, the hoisted functions' and the factory's parameters to 8a. A hoisted function whose
     parameter the family types itself (`hoistBoolPredicateFn`): let `createFnInContext` take `codenode.Param`s and have
     `typeCtxFn` keep a type already set.

5. **Shared helpers.** The first part that reaches one changes it to return the typed construct, under its own name. Its
   callers in families not yet moved compile unchanged when the helper already returned a node or an accessor: a typed
   construct prints the same marked text there. Only a helper that returns a **string** needs a one-line wrapper, and
   the part removing its last caller deletes it. Never edit a sibling family's call site. A helper that must now answer
   `any` where it answered nothing takes that answer from its caller, so the unmoved callers keep nothing.

   Tried on the format transform family outside the repo: the two rows for `(v as string)` and `(expr) as T_x`, the
   helper of step 2 and the key in `typesOnNodes`; every check and expected string passed as it was.

6. **List the family** in `typesOnNodes` by registry key and keep the list growing: a key joins in the change that moves
   its last span.

7. **Prove it.** Package tests green with the keys listed; put one `tsAnn` back and see the list check fail; the output
   comparison `SAME` on every run, cold and warm. `signatureTexts` and every other expected string stay as they are.

8. **Kept for later.** Each odd output or node shape kept only for sameness gets a line in the umbrella's list (O5).

### Marked text left, by part

Calls of `tsAnn`, `tsAnnIf`, `tsSpan`, `tsSpanIf`, and local types still set as nodes (`setLocalVarType`):

| Part | Files |
| --- | --- |
| 7a | `validate.go` 1, `unique_key.go` (its `ann` alias, `tsSpan` 1), `remove_unknown_keys.go` 1 and 1 local type, `kinds.go` 1, `json_prepare_clone.go` 4 (`cloneTypeAnn`, `buildSafeObjectCloneCode`), `wire_model.go` 2, `class_serializer.go` 1, `emitter.go` 1 (`formatValExpr`), `castTS`, `valueSpan` and `setTypeLocal` in `typed_wire.go` |
| 7h | `formattransform.go` 4, `json_composite.go` 4, the text types of `class_handler.go` |
| 7d1 | `json_prepare_clone.go` 14, `kinds.go` 2 (`rawKeyCopy`) |
| 7d2 | `json_restore_clone.go` 3, the rest of `typed_wire.go` with 2 local types, `typed_wire_union.go` 3 and 1 local type, then `setLocalVarType` and `CodeType` |
| 7f | `parse.go` 2, `parse_union.go` 1, `parse_union_group.go` 1 |
| 8a | `override.go` 6, `typed_delegate.go` 4 |
| 8b | the four writers, `JsText`, `TsText`, `Marked`, `Mark` |

## Limits

- Production still prints one marked string and splits it (`factory.slots`) until 8b; the JS and TypeScript prints run
  in tests.
- A value keeps its marked text beside the parts it prints from, so a cast on a value is spelled twice in memory until
  8b.
- `signatureForVariant` has no row for a JSON composite with a validate option. No scan makes one, so its lookup, which
  only a test builds, writes no type arguments (`utl.getRT(…)`) where it wrote the broken `utl.getRT<() => >(…)`.

## Decided (coordinator C23, C32, owner delegated)

1. Signature templates move whole here, not per family: the table is one structure read by shared code.
2. Body-level `any`s go with each family, function and factory level with 8a.
3. The number literal, constructor and object type kinds are here, though parts 7 are their first users.
4. The factory header and its return cast are typed nodes here (approved with the plan); 8a still removes the parser.

## Tests

- **Node kinds** (`TestKindWalks_KnowEveryKind`): a row per kind with its marked, JS and TypeScript text, children,
  names and reads. **Type kinds** (`TestTypeWalks_KnowEveryKind`): a row per kind with its text and names.
  Both fail on a kind with no row, seen with a row removed.
- **Nil types build nothing** (`TestTypes_NoTypeBuildsNothing`), **equal types** (`TestSameType_ReadsEveryField`), every
  cast form on a node and on a value (`TestCast_WritesItsForm`).
- **Signatures**: `TestTypeOf_KnowsEveryRow`; the pinned texts of `signatureTexts` did not change.
- **Checks**: `TestSharedSites_WriteNoMarkedText`, and one test per tree check assertion that shows it failing.
- **scriptc hint** (`TestRootHint_NamesTheTypedEntry`): one check per branch, over every function variant.
- **Lifetime**: `TestSharedTypes_HoldNoNode`, `TestLocalTypes_FreedAfterCompile_WalkerKeptAlive`; the family rows watch
  the nodes a type holds as they watch any child.
- Outside the repo: 2,199 lines of old and new signature text compared (every tag, typed input or not, plain and never
  written wires, 24 placeholder tuples, every lookup key), no difference; the print check over every tree of the
  comparison corpus.

## Docs

None: output and user-facing behaviour stay the same, and no page describes the generated code form.

## Fuzzing

None new: output is byte-identical, the comparison tool is the oracle, and the tree check runs on every tree a test
builds.

## Out of scope

- Every family body, its shared helpers and its body-level `any`s: 7a to 7f, by the recipe.
- The override redirect, the typed delegate, `_utl` and `_v`, and the parser: 8a. Two production prints and the end of
  the marks: 8b. The redirect's outer cast and the delegate's factory types did move, since `fnType` returns a type now.

## Result

Ten interleaved rounds against main, medians: allocations -2.7% in an untyped render, -4.3% in a typed one, -1.5% to
-4.5% in scans with modules; bytes -0.1% to -1.0%; time and peak live memory show no clear change. A node stays 48
bytes, a value 96, a type is 64.

## Done when

- Every node and type kind is in one switch per walk, with its coverage row.
- The signature table, lookups and refs hold types; no row holds type text.
- The shared sites are typed nodes; the tree check proves the JS and the TypeScript print of every tree.
- The comparison tool says `SAME`, cold and warm; all Go and JS tests pass.
- The scriptc suites pass in CI with no pin raised; the benchmark table is in the PR.
- The five family parts can follow the recipe with no new kind, mode or check.
