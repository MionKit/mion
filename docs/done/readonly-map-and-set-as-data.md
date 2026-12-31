---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-31
---

# `ReadonlyMap` and `ReadonlySet` are not treated as data

## Size

`complex`: one more spelling of two known kinds, but every function follows it. Breaking.
Final: as sized.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

`ReadonlyMap<string, number>` is a `Map` nobody may change. Every function must treat it as one.

## Context

Each example was run on `main`, 2026-12-30.

```ts
type Stock = {m: ReadonlyMap<string, number>};
createValidateFn<Stock>()({m: 5}); // true
createJsonEncoderFn<Stock>()({m: new Map([['a', 1]])}); // '{}', the Map is gone
createValidateFn<ReadonlySet<string>>(); // build error: no data to check
```

- `readonly string[]` already works as a list.
- Owner, 2026-12-31: they are data like `Map` and `Set`, in **all** functions.

## Direction

Read the two names as the `Map` and `Set` kinds, only when they come from the standard library. `DataOnly<T>` must
agree. Decoders give a real `Map` or `Set`. Decide the type id with the plan: the same id as `Map` is the least code,
if the printed types still fit a `ReadonlyMap`. Check mocks, `FormattedMap` / `FormattedSet` and the native build too.
No cache version change: every read-only type gets a new id. The implementer plans the details.

## Docs

The supported types page: the two names next to `Map` and `Set`.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- Both types work at the root, in a property, a list and a union, in every function family, in JavaScript and in a
  scriptc build, through both call shapes.
- The release notes name the change.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: read-only collections as the Map and Set kinds (approved 2026-12-31)

Conditions set at approval:

- A union of `Map` and `ReadonlyMap` keeps two members, as lists do.
- No cache version bump, proven by a test: `{m: ReadonlyMap<string, number>}` and a type two levels above get a new id.
- One function answers in every place that checks the names, but `Map` / `Set` stay matched by name.
- No new cast in plain JavaScript output, and the typed output of `Map` / `Set` types stays byte-equal.
- The router test covers a list and a union too. The reflection page gets one line, no new section.

### 1. Goal
`ReadonlyMap` / `ReadonlySet` behave like `Map` / `Set` in every function.
Done when: both work at the root, in a property, a list and a union, in every family, on Node and in a scriptc build, through both call shapes. The release notes name the change. Both simplify passes ran.

### 2. Size
`complex`, kept: small code, but breaking, and it touches the generator, the converter and the native output.

### 3. Change, in build order
1. `typeid/nativecollection.go` (new, one function, ~25 lines): "is this a Map or Set, and is it read-only?". The read-only names count only when declared in TypeScript's own bundled library.
2. `typeid.go` (`objectID`, `KindOf`), `serialize.go` (`projectObjectType`, `projectClass`), `intersection_collapse.go` (`IsBuiltinClassMember`, so `FormattedMap<ReadonlyMap<..>>` keeps its rules): ask that function. The node is the Map/Set kind with `readonly: true`, the way a read-only list is.
3. Typed output, only code that writes into the collection:
   - `typed_wire.go`, 3 places. `const m0:T_x=new Map()` has no `.set` when `T_x` is a `ReadonlyMap`, so it becomes `const m0:Map<T_k,T_v>=new Map()`.
   - `formattransform.go`, 1 place. `Array.from(v)` becomes `Array.from(v as Map<T_k,T_v>)`.
4. `convert/natives.go` prints `ReadonlyMap<…>`. `convert/printbuilder.go` writes `getRunType<ReadonlyMap<…>>()`, because no builder makes one. `metastrip.go` asks the same function.
5. Tests, docs, `CHANGELOG`, todo moved to `done`.

No new kind walk, no new `case` on a kind.

### Your questions
**Type id: its own, with the read-only mark.** This follows the existing rule in `typeid/AGENTS.md` for `readonly string[]`. Sharing the id of `Map` would share one node, so `mion convert` and reflection would print whichever type came first.
- Printed types stay `ReadonlyMap<K, V>`: typed output, native build, `mion compile`, converted code. The value inside is always a real `Map`.
- Tried: `tsc` over the typed output has 0 errors. Converting type → builders → type gives the same text back, recursive types included.
- A mock is typed `ReadonlyMap<…>` (`DataOnly<T>`, as today) and is a real `Map`. `values` takes `{keys, values}` / `{items}`; those types already read the read-only names.

**Library type or a user's own?** By where it is declared, like `URL`:

| Type | Today | After |
|---|---|---|
| your own `interface ReadonlyMap<K,V> {k: K; v: V}` | plain object | same |
| an empty merge into the global one | not data | the library type |
| a global merge that adds a member | your object | same |
| `interface X extends ReadonlyMap<string, number> {}` | build error `data-only-types-non-data` (it lists the methods); if skipped, checked as `{size: number}` | same |

`interface X extends Map` behaves exactly like that last row today, so I leave it.

**`DataOnly<T>`: no change, so type cost before = after.** It already gives `DataOnly<ReadonlyMap<K, V>>` = `ReadonlyMap<DataOnly<K>, DataOnly<V>>`, same for `ReadonlySet`, and `dataonly.compile.test.ts` pins it. Go was the side that disagreed. `dataOnly.ts` is not edited.

**`Map<string, X> | ReadonlyMap<string, X>`: two members**, like `X[] | readonly X[]` today. The JSON gets a member number:
```
Map<string, Date> | ReadonlyMap<string, Date>   today: [["a","1970…"]]   after: [0,[["a","1970…"]]]
Date[] | readonly Date[]                        today: [0,["1970…"]]      after: same
```
The first member always matches, so nothing is lost.

**Router and client:** nothing to edit. `DataOnly`, `JSONShape` and `StripRunTypeMeta` already know both names, the batch key code tests `instanceof Map`, and the size limit reads the kind. I add one route test with a `ReadonlyMap` param and a `ReadonlySet` result.

**Cache version: no new number.** Generated code for types that work today does not change, and each `ReadonlyMap` type gets a new id, so no old entry can be read for it. This differs from the todo's "goes up".

### 4. Reuse and new
Reused: `declaredBy` + `IsBundledLibFile` (the `URL` check), `readonlyBit`, `node.Readonly`, `iterableTypeArgs`, `builderEscape`, every Map/Set branch as it is.
New: `NativeClassName` (today the check is a bare name comparison repeated in 4 places), and a small helper for the type of the collection being filled (`typedTargetAnn` can only say `T_x`). No flag, diagnostic, public API or layer.

### 5. History
- Earlier work settled that a platform class is not data. `ReadonlyMap` fell under that rule because only the names `Map` and `Set` were let through first. No earlier fix of this exists.
- `formattransform_containers_test.go` pins today's behaviour (`ReadonlyMap` "never as a Map or Set"). That row changes.
- PR #990 edits `typed_wire.go`, `metastrip`-free, in other functions. No conflict expected.

### 6. Risks
- **Breaking:** a field that was dropped is now checked and sent, and a root that failed the build now works. The union JSON above changes. Checked by new tests, `!` commit, release note, label `behaviour-change` if the compare job lists differences.
- **Existing types:** same ids and same bytes expected. Checked with `output-compare.md`, base against head.
- **Native:** tried one program with validate, JSON encode / decode, compact, parse, remove unknown keys, format transform, mock, `FormattedMap` and a union. It gives the same output as its `Map` twin on scriptc 0.5.1 and 0.6.1, apart from the union JSON above.
- **Known scriptc limit, same for `Map`:** a type that holds itself through a Map throws there (`expected map<…>, got Map`). Those cases get the same native skip as their `Map` twins.
- **Native format transform** of a type with a read-only collection uses an untyped body, as a read-only list does today. It works, only less typed. Node output has no extra code.

### 7. Tests
- Go: `typeid/structural_test.go` (own id, read-only mark, both call shapes give one id, your own interface, empty merge, merge with a member), typed output in `typed_wire_test.go` and `formattransform_containers_test.go`, `convert/roundtrip_test.go`, metastrip rows.
- JS suites, next to the `Map` / `Set` cases: `validation/Native.ts`, `serialization/Iterables.ts`, `cloning/Iterables.ts`, `parse`, `mock-types`, `format-transform`, `format-validation`, `id-integrity`. Positions: root, property, list, union, `Map | ReadonlyMap`. All in the scriptc suites too.
- One router + client round trip.
- No case is moved, skipped or hidden, except the recursive native skip above.

### 8. Docs
There is no page called "supported types". The places that list these types:
- `02.guide/04.json-round-trip.md`, first sentence: add the two names.
- `02.guide/03.validation.md`, the "platform class is not data" section: one line, they are data, decoders give a real `Map` / `Set`.
- `02.guide/02.reflection.md`: they are the Map / Set `subKind` with `readonly: true`.
- `06.devtools/02.source-conversion.md`: the builder form is `getRunType<…>()`.

Breaking → `!` commit and a release note.

### 9. Fuzzing
Not proposed: a fix, and the code paths are the Map / Set ones already fuzzed.

### Built differently from the plan

- `IsBuiltinClassMember` takes the checker: the read-only names are checked by where they are declared.
- No `CHANGELOG.md` edit: git-cliff writes it from the breaking commit at the release.
- Built on scriptc 0.5.1, before the 0.6.1 update (decided at approval).
- The function gives the name to switch on, so the existing name switches keep their `Map` / `Set` cases.
- A `.d.ts` that adds a member to the global `ReadonlyMap` keeps the library type, as for `URL` and `Map`. Only the
  author's own `.ts` code makes it their object.
- `FormattedMap<Map<…>, …> & ReadonlyMap<…>` stays a `Map`: of the two names of one class, the writable one is kept.
- `Map | ReadonlyMap` is tested in validation, parse and JSON. Cloning, mocks and format transform read the same kind.
- No recursive case was added, so no recursive native skip either.
