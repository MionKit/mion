---
type: fix
spec: guidelines
size: complex
status: done
created: 2026-12-26
final-size: complex
---

# An object with a required `never` member accepts any object

## Size

`complex`: a small change in the validator, but it changes what a documented rule means, in Go and in the `DataOnly<T>`
type, and every family that picks a union member follows it.
Final: complex, as sized. About 1,300 lines added, two thirds of them tests and docs.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it after the update to scriptc 0.6.1 and before that release.

## Intent

No value can have the type `{a: never}`. mion drops the member and keeps an object with no checks, which accepts any
object. In a union that member then accepts what the others refuse.

Reproduced with `mion compile` on 2026-12-26:

```ts
type U = {a: never} | {b: string};
createValidateFn<U>()({b: 123}); // true, should be false
```

| type                                                | value            | today                       | expected |
| --------------------------------------------------- | ---------------- | --------------------------- | -------- |
| `{a: never} \| {b: string}`                         | `{b: 123}`, `{}` | `true`, no validation error | `false`  |
| same, `createJsonParseFn`                           | `{"b":123}`      | gives `{}`                  | throws   |
| `{a: never}`                                        | `{}`, `{a: 1}`   | `true`                      | `false`  |
| `{a: never; c: number}`                             | `{c: 1}`         | `true`                      | `false`  |
| `Record<string, never>`                             | `{a: 1}`         | `true`                      | `false`  |
| `{id: string; n: string} & {id: number; n: string}` | `{n: 'x'}`       | `true`                      | `false`  |

The last row is how it happens by accident: two types that disagree on `id` make `id` a `never`.

Two objects that clash on a literal, `{k: 'x'} & {k: 'y'}`, are `never` as a whole. `validate` accepts every value there
too, `{k: 'x'}` included, and the build reports nothing (run 2026-12-27).

By default the build does report it: the error `data-only-types-non-data` and the warning
`validate-non-data-property-dropped` ("Property `a` is `never`, so it holds no data: `validate` drops it, so this
property is silently not validated"). `mion compile` exits 1 but still writes the functions. With
`onlyDataTypes: false` only the warning is left, and it exits 0.

## Context

- **Cause.** A required property of type `never` is dropped like a method or a symbol. For those, dropping is right:
  the object exists, one member is not data. For `never` the object itself cannot exist. A `never` index signature is
  dropped the same way, so any key passes.
- `DataOnly<T>` has the same rule on purpose: `DataOnly<{a: string; n: never}>` is `{a: string}`, pinned by a type
  test. So today the validator does check `DataOnly<T>`, and a change must move both, or say why they differ.
- Already right, and must stay so:
  - an optional `never` refuses the key: `{a?: never; b: string}` refuses `{a: 1, b: 'x'}`. This is the usual way to
    write "one or the other";
  - `[never]` refuses `[]` and `[1]`; `never[]` accepts only `[]`; `never` at the root refuses everything.
- The JSON schema of `{a: never}` has the property with an empty schema and not as required, so it accepts any object
  too.
- The mocks never pick a union member that can never exist: the build has a mark for such types.
- Two text literals that clash, `{k: 'x'} & {k: 'y'}`, and `{id: string} & {id: number}` are the same case.
- The mock already throws "no value can satisfy it" for these types, and stays so.
- Owner, 2026-12-31: **option a** below. Reason: the type decides, and every function follows it exactly.
- Seen 2027-01-01: for one seed, `createMockDataFn<T>` and `createMockDataFn<DataOnly<T>>` differ for
  `{m0_0: never} & {m1_0: Set<'x'>[]}`. The first throws, the second gives a mock, as `DataOnly<T>` drops the member.

## Direction

| option                                                                                           | for                                                   | against                                                            |
| ------------------------------------------------------------------------------------------------ | ----------------------------------------------------- | ------------------------------------------------------------------ |
| a. An object with a required `never` has no valid value: refused alone, never matched in a union | what TypeScript says, and what `[never]` already does | `DataOnly<T>` must follow; validators that passed now refuse       |
| b. Read it as an optional `never`: the key must be absent                                        | `{c: 1}` still passes `{a: never; c: number}`         | `{}` still passes the union above; accepts what TypeScript refuses |
| c. Only skip such a member in a union                                                            | cures the example, smallest                           | `{a: never}` alone still accepts anything                          |
| d. Keep the behaviour, make the message an error with `onlyDataTypes: false` too                 | no value changes                                      | the function that is written is still wrong                        |

Decided: **a**. When every member of a union is such an object, the union refuses everything.

- The encoders, the decoders, parse, unknown keys and the JSON schema must agree with the validator on such a member. A
  union's member numbers in JSON must not move: the member keeps its place and is never picked.
- The warning's text must then say that no value fits, instead of "not validated".
- Reuse the build's mark for a type that can never exist. One rule decides it.
- If a stored function body changes, the disk cache version goes up: main's value + 1 at merge time.
- The implementer plans the details.

## Limits

- Only a `never` that is written, or that TypeScript works out, is seen. Rules that contradict each other (a minimum
  above the maximum) are not.
- `Record<string, never>` keeps accepting `{}`, which is right: only its keys are refused. `Map<string, never>` already
  accepts only the empty map.

## Docs

The validation guide, new short note: a required `never` member means no value fits, an optional one means the key must
be absent. The diagnostic's text and its generated page change with it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- The first table gives its "expected" column, through both call shapes, nested in a property and in an array too.
- The types listed as already right answer as before.
- The release notes name the change.
- `DataOnly<T>` and the validator say the same about a required `never`, pinned by a type test.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## What shipped (plan approved 2027-01-01)

Owner's answers: one message per call, an error with `onlyDataTypes` on and a warning with it off; no message for a dead
arm of a union that has a live one; `{k: 'x'} & {k: 'y'}` is read as `{k: never}`; `DataOnly<T>` keeps the member as
`never`; the two fuzz lanes are extended.

- **validate, errors**: a required `never` member is no longer dropped there, so the code for `never` refuses it.
- **parse**: refuses before its body, and throws at a key whose value type is `never`.
- **Union pick**: encoders pick the arm with validate, so a dead arm is no longer picked. Numbers do not move.
- **Literal clash**: the members are read before TypeScript drops them (`typeid.IntersectionProperties`). Its structural
  id starts with `clash:`, so a union still orders it as the empty object TypeScript makes of it.
- **JSON schema**: `a: {not: {}}` and `a` in `required`; `Record<string, never>` gives `additionalProperties: {not: {}}`.
- **Beside members that are not data**: `{a: never; f(): void}` is refused, not skipped as an object that holds no data.
- **Disk cache** version 68.
- **Tests**: every kind and call shape in `test/features/neverMember.test.ts`, with all parse strategies; two rows in
  `test/suites/validation`; the messages in `only_data_types_test.go`.

### `DataOnly<T>`

Member **kept as `never`**, not the whole object `never`.

| type | today | after |
|---|---|---|
| `{a: string; n: never}` | `{a: string}` | `{a: string; n: never}` |
| `{a: never}` | `{}` | `{a: never}` |
| `{a: {b: never}}` | `{a: {}}` | `{a: {b: never}}` |
| `{a?: never; b: string}` | same | same |
| `Record<string, never>`, `[never]`, `never[]` | same | same |
| symbol, method, function, Promise member | dropped | dropped |
| `{k:'x'} & {k:'y'}` | `never` (TypeScript) | `never` |

Why not the whole object as `never`: it costs a second pass over every object, and a function returning `never` makes TypeScript mark the code after the call as unreachable. Keeping the member says the same thing: TypeScript lets nobody build the value.

What the public functions then look like for `T = {a: never; c: number}`:

| function | effect of `a: never` staying |
|---|---|
| validate | `isT(v)` narrows to `T`, unchanged |
| parse, decode | return type is `{a: never; c: number}` instead of `{c: number}`. The call throws (parse), so nothing wrong is handed out |
| encode, errors, unknown keys, format | take `T` or `unknown`, unchanged |
| mocks | `createMockDataFn<T>` returns a type with `a: never`, and throws. `T` and `DataOnly<T>` now agree: both throw for `{m0_0: never} & {m1_0: Set<'x'>[]}` (checked, seed 1) |
| typed output (`T_<id>`) | still leaves `a` out. tsc reports 0 errors on all ~54 probe types |
| `JSONShape<T>` | unchanged, because the JSON is unchanged |

The type costs pinned in `dataonly.compile.test.ts` went down or stayed.

### Every position

Unless a column says more: errors = one `{expected:'never', path}`, parse throws `expected never at <path>`. "same" = identical output to today.

| type | value | validate today → after | errors after (path) | parse after |
|---|---|---|---|---|
| `{a: never} \| {b: string}` | `{b:123}`, `{}` | true → **false** | `union`, `[]` | throws `expected union at $` (today `{}`) |
| same | `{b:'x'}` | true, same | none | same |
| `{a: never}` | `{}`, `{a:1}` | true → **false** | `a` | throws |
| `{a: never; c: number}` | `{c:1}` | true → **false** | `a` | throws |
| same | `{c:'x'}` | false, same | `a` and `c` (today only `c`) | throws at `a` (today at `c`) |
| `Record<string, never>` | `{a:1}` | true → **false** | `a` | throws |
| same | `{}` | true, same | none | same |
| `{id:string;n:string} & {id:number;n:string}` | `{n:'x'}` | true → **false** | `id` | throws |
| `{k:'x'} & {k:'y'}` | `{k:'x'}`, `{}` | true → **false** | `k` | throws |
| property `{p: {a: never}; q: number}` | `{p:{},q:1}` | true → **false** | `p.a` | throws |
| optional property `{p?: {a: never}; q}` | `{p:{},q:1}` | true → **false** | `p.a` | throws |
| same | `{q:1}` | true, same | none | same |
| array `{a: never}[]` | `[{}]` / `[]` | true → **false** / true same | `0.a` | throws / same |
| slot `[string, {a: never}]` | `['x',{}]` | true → **false** | `1.a` | throws |
| optional slot | `['x',{}]` / `['x']` | true → **false** / true same | `1.a` | throws / same |
| rest slot | `['x',{}]` / `['x']` | true → **false** / true same | `1.a` | throws / same |
| `Map<string,{a: never}>`, `Map<{a: never},string>` | one entry / empty | true → **false** / true same | `{key:0,failed:'mapValue'}` or `'mapKey'`, then `a` | throws / same |
| `Set<{a: never}>` | one item / empty | true → **false** / true same | `{key:0,failed:'setKey'}`, then `a` | throws / same |
| `{p: Promise<{a: never}>; q}` | `{q:1}` | true, same (a Promise is not data) | none | same |
| class with `a: never` | `{n:1}` | true → **false** | `a` | throws |
| `Parameters<(x: {a: never}, y?) => void>` | `[{}]` | true → **false** | `0.a` | throws |
| union, one dead arm | live values / dead values | same / true → **false** | `union`, `[]` | same / throws |
| union, all arms dead | any | true → **false** | `union`, `[]` | throws |
| `{t:'a'; v: never} \| {t:'b'; w: Date}` | `{t:'a'}` | true → **false** | `union`, `[]` | throws at `v` |
| recursive type that can avoid the dead member | `{n:1,next:{n:2}}` | true, same | none | same |
| recursive type that cannot avoid it | any | false, same | adds `x` | throws at `x` |
| `{[k:string]: never; a: never}` | `{}` | true → **false** | `a` | throws |
| declared `a: number` + `[x_*]: never` | `{a:1}` / `{a:1,x_b:2}` | true same / true → **false** | `x_b` | same / throws |
| same, key no rule takes | `{a:1,q:3}` | true → **false**, as every pattern record does | `q` | throws |
| `{[x_*]: never; [k:string]: string}` | `{x_a:1}` | false, same | `x_a` `never` (today `string`) | throws `never` |
| `Record<number, never>` | `{1:1}` | true → **false** | `1` | throws |
| `Record<string,{a: never}>` | `{k:{}}` / `{}` | true → **false** / same | `k.a` | throws / same |
| generic `Box<never>`, mapped, conditional | `{}` | true → **false** | `v` | throws |
| `never`, `[never]`, `[string, never]`, `never[]`, `Map<string,never>`, `{a?: never}` | any | same | same | same |

Other functions, same types:

| function | today → after |
|---|---|
| encode, decode (clone, mutate, compact) | byte for byte the same for every value the type takes. Encoders and decoders do not validate today and still do not. Two differences, both in unions, see the numbers below |
| unknown keys | same. Only `{k:'x'} & {k:'y'}` now knows the key `k` |
| format transform | same |
| strict validate (`checkUnknowns`, `checkUnionUnknowns`) | follows validate: false for the dead object |
| mock | same: throws `Cannot mock this type: no value can satisfy it.` New: `{k:'x'} & {k:'y'}` throws too (today it gives `{}`) |
| JSON schema | `{a: {}}`, not required → `{a: {not: {}}}`, `required: ['a']` |
| `mion convert` | same: `RT.object({a: RT.never()})`. The literal clash becomes `RT.object({k: RT.never()})` instead of `RT.object({})` |
| `mion api-types` | writes the declared types as they are (run by hand on a router) |

Symbol, method and function members, unchanged:

| type | validate | parse |
|---|---|---|
| `{s: symbol; b: string}` | ignores `s` | drops `s` |
| `{m(): void; b: string}` | ignores `m` | drops `m` |
| `{f: () => void; b: string}` | ignores `f` | drops `f` |

### A required member that can never have a value, without being `never`

Same rule, and no extra code. `{a: [never]}`, `{a: {b: never}}` and `{a: Set<never>}` with `minItems: 1` are refused because the inside refuses: errors at `a.0`, `a.b`, and `minItems` at `a`. The build's mark for a type that can never exist says the same for these. So the validator follows by composition, and the mark decides only the message and the mocks. The `impossible` fuzz lane checks that validate and parse (clone, mutate, compact) refuse every marked type. Rules that contradict each other (min above max) stay out, as the todo says.

One exception: types that hold a literal `never` in a slot or item (`{a: [never]}`, `never[]`) are already a build error for parse and JSON, and always throw there. That stays.

### Numbers of union members in JSON

They do not move, because the dead arm keeps its place.

| union | value | today | after |
|---|---|---|---|
| `({k:'x'} & {k:'y'}) \| string \| Date \| bigint` | a Date | `[2,"1970…"]` | `[2,"1970…"]` |
| `Date[] \| {a: never; z: string}[] \| bigint[] \| …` | `[date]` | `[2,["1970…"]]` | same |
| `{a: never} \| {a: string; x?: Date}`, compact | `{a:'q'}` | `["q",0]` | same |
| **`{a: never}[] \| {b: Date}[]`** | `[{b: date}]` | `[0,[{}]]`: **the data is lost** | `[1,[{"b":"1970…"}]]` |
| `{a: never; c: string}[] \| {d: string}` | `[{c:'x'}]`, not valid | `[{"c":"x"}]` | `{}` |

Row 4 is a real data loss today, cured by this change: the dead arm took the value.

One union gains a number: `{a: never; f(): void}[] | {b: Date}[]` wrote `[{b: date}]` bare and now writes
`[1,[{"b":"1970…"}]]`. Its dead arm was skipped for the method, while `DataOnly<T>` of the same union already had the
number.

### Messages

| case | `onlyDataTypes` on | off |
|---|---|---|
| no value fits (`{a: never}`, `{k:'x'} & {k:'y'}`, all arms dead), or a part has none (list, slot, optional member) | error `data-only-types-no-value` | warning `data-type-has-no-value` |
| union with a live arm | nothing for its dead arms | nothing |
| `{a?: never}`, `Record<string, never>` | nothing | nothing |
| `{s: symbol; a: never}` | that error, and the one for `s` as before | that warning, and the ones for `s` as before |
| `never` in a slot or item, for parse and JSON | the build errors of before | same |

Two codes, as a code has one level. The text names every path, up to the usual limit: "No value can have type `T`:
`a.b` is `never`". A dead optional part inside a live arm is named too (`{p?: {a: never}} | string`).

### Size

Types without such a member get the same code. Of the 12,396 files generated for the run-types tests, 16 validators
differ, each with a dead object in its type, and 7 files differ only in random text samples.

### History

- `21857b603`, `a53cdb8a6` (2026-12-13): values that are not data are skipped, and `never` went in the same group. That is the cause. It did not hold because `never` is not "not data": the object itself cannot exist.
- `1611b6373`, `30922e63e` (2026-12-30), `19b2eb68f` (2026-12-31): the mark for types that can never exist, used by mocks. Used here for the message.
- `0e855d4dd` (2026-12-15): a union number is written only where two members collide. So numbers depend on which arms survive, which is why dead arms keep their place.
- `73297a926`, `f70dba7ba` (#994) and #995: joins and key rules. Same files, no overlap in behaviour.

### Found on the way, not built

- F1. `createParseFn<{a?: never; b: string}>()({a: 1, b: 'x'})` gives `{b: 'x', a: undefined}`. validate refuses that value.
- F2. `never[]` takes `[]` in validate, but its parse is a build error and always throws, `[]` included.
- F3. Unknown keys writes missing members as undefined: `{}` for `{a: never}` gives `{a: undefined}`. On a missing nested object it throws `Cannot read properties of undefined`.
- F4. Classes that clash on a private name accept any object.
