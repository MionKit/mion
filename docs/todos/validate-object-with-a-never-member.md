---
type: fix
spec: guidelines
size: complex
status: ready
created: 2026-12-26
---

# An object with a required `never` member accepts any object

## Size

`complex`: a small change in the validator, but it changes what a documented rule means, in Go and in the `DataOnly<T>`
type, and every family that picks a union member follows it.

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

## Plan: no value fits a required `never` (approved 2027-01-01)

Measured on a prototype over 275630b. Answers to the questions of section 10:

1. **Changed.** With `onlyDataTypes` on it stays an error, `data-only-types-no-value`; with the option off it is a
   warning, `data-type-has-no-value`. One message per call. Section 3.5 is read with that change.
2. Reported everywhere, except for a dead arm of a union that has a live one.
3. `{k: 'x'} & {k: 'y'}` is read as `{k: never}`.
4. `DataOnly<T>` keeps the member as `never`.
5. The two fuzz lanes are extended.
6. The `never` lines of the parity matrix todo are updated.

### 1. Goal

An object with a required `never` member has no valid value: refused alone, nested and in a union, by every function that judges a value, and `DataOnly<T>` says the same. Done when: the todo's first table gives its "expected" column through both call shapes, nested in a property and an array too; the "already right" types answer as before; `DataOnly<T>` and the validator agree, pinned by a type test; release note; simplify-docs and simplify-comments passes in their own commits.

### 2. Size

`complex`, kept. Small in the validator, but it changes a documented rule in Go and in `DataOnly<T>`, and it is breaking.

### 3. Change, in build order

1. **validate + errors**: `typefunctions/union_strip.go` (`strippedPropertyDrop`, `indexSignatureValueDrop`): a `never` member is no longer dropped in these two families. The existing code for `never` then runs by itself: `false`, and the error `{expected: 'never', path: ['a']}`.
2. **parse** (clone, mutate, compact; JS and typed): one refusal before the body, and a throw at a key whose value type is `never`. Files: `parse.go`, `parse_union.go`, `parse_union_group.go`, `typed_wire.go`, plus one new small file.
3. **Union pick**: nothing to write. Encoders pick the arm with validate, so a dead arm is no longer picked.
4. **Literal clash** `{k:'x'} & {k:'y'}`: `typeid/checker_shim.go`, `typeid` member ids, `runtype/intersection_collapse.go`. TypeScript drops all members of such a type, mion then sees `{}`. I read the members before TypeScript drops them, so the type becomes the object `{k: never}` and follows the same one rule. `runtype/union_safeorder.go` keeps ordering it as an empty object, so union numbers stay.
5. **JSON schema**: `schemadoc/render.go`: `a: {not: {}}` and `a` in `required`; `Record<string, never>` gives `additionalProperties: {not: {}}`.
6. **`DataOnly<T>`**: `dataOnly.ts`, the key clause only.
7. **Messages**: `reflection/nondata_positions.go`, `compiler/resolver/only_data_types.go`, `diagnostics/codes_runtype.go`, generated page.
8. Tests, docs, disk cache version (next free at merge: 66, or 67 after #996).

#### 3.1 `DataOnly<T>`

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

Type cost, in TypeScript "instantiations", for the 26 pinned budgets: equal or lower everywhere. Examples: 549→549, 1873→1866, 3070→2942, 5421→5336, 909→876, 3723→3611. The budgets go down to the new numbers.

#### 3.2 Full table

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
| same, key no rule takes | `{a:1,q:3}` | false, same | `q` | as today |
| `{[x_*]: never; [k:string]: string}` | `{x_a:1}` | false, same | `x_a` `never` (today `string`) | throws `never` |
| `Record<number, never>` | `{1:1}` | true → **false** | `1` | throws |
| `Record<string,{a: never}>` | `{k:{}}` / `{}` | true → **false** / same | `k.a` | throws / same |
| generic `Box<never>`, mapped, conditional | `{}` | true → **false** | `v` | throws |
| `never`, `[never]`, `[string, never]`, `never[]`, `Map<string,never>`, `{a?: never}` | any | same | same | same |

Other functions, same types:

| function | today → after |
|---|---|
| encode, decode (clone, mutate, compact) | byte for byte the same for every value the type takes. Encoders and decoders do not validate today and still do not. Two differences, both in unions, see 3.4 |
| unknown keys | same. Only `{k:'x'} & {k:'y'}` now knows the key `k` |
| format transform | same |
| strict validate (`checkUnknowns`, `checkUnionUnknowns`) | follows validate: false for the dead object |
| mock | same: throws `Cannot mock this type: no value can satisfy it.` New: `{k:'x'} & {k:'y'}` throws too (today it gives `{}`) |
| JSON schema | `{a: {}}`, not required → `{a: {not: {}}}`, `required: ['a']` |
| `mion convert` | same: `RT.object({a: RT.never()})`. The literal clash becomes `RT.object({k: RT.never()})` instead of `RT.object({})` |
| `mion api-types` | writes the declared types as they are; its Go tests pass unchanged. I did not run it by hand on such a type yet |

Symbol, method and function members, unchanged:

| type | validate | parse |
|---|---|---|
| `{s: symbol; b: string}` | ignores `s` | drops `s` |
| `{m(): void; b: string}` | ignores `m` | drops `m` |
| `{f: () => void; b: string}` | ignores `f` | drops `f` |

#### 3.3 The line: a required member that can never have a value, without being `never`

Same rule, and no extra code. `{a: [never]}`, `{a: {b: never}}` and `{a: Set<never>}` with `minItems: 1` are refused because the inside refuses: errors at `a.0`, `a.b`, and `minItems` at `a`. The build's mark for a type that can never exist says the same for these. So the validator follows by composition, and the mark decides only the message and the mocks. A new test checks that both give the same answer over all probe types. Rules that contradict each other (min above max) stay out, as the todo says.

One exception you should know: types that hold a literal `never` in a slot or item (`{a: [never]}`, `never[]`) are already a build error for parse and JSON, and always throw there. That stays.

#### 3.4 Numbers of union members in JSON

They do not move, because the dead arm keeps its place.

| union | value | today | after |
|---|---|---|---|
| `({k:'x'} & {k:'y'}) \| string \| Date \| bigint` | a Date | `[2,"1970…"]` | `[2,"1970…"]` |
| `Date[] \| {a: never; z: string}[] \| bigint[] \| …` | `[date]` | `[2,["1970…"]]` | same |
| `{a: never} \| {a: string; x?: Date}`, compact | `{a:'q'}` | `["q",0]` | same |
| **`{a: never}[] \| {b: Date}[]`** | `[{b: date}]` | `[0,[{}]]`: **the data is lost** | `[1,[{"b":"1970…"}]]` |
| `{a: never; c: string}[] \| {d: string}` | `[{c:'x'}]`, not valid | `[{"c":"x"}]` | `{}` |

Row 4 is a real data loss today, cured by this change: the dead arm took the value.

#### 3.5 Messages

Today: error `data-only-types-non-data` plus one warning per function ("drops it … silently not validated"), for union arms as well. With `onlyDataTypes: false`, only the warnings.

After: mion follows a `never` exactly, so by the owner's rule it is no error.

| case | `onlyDataTypes` true | false |
|---|---|---|
| no value fits (`{a: never}`, `{k:'x'} & {k:'y'}`, all arms dead) | one **warning** `data-type-has-no-value`: "No value can have this type: `a` is `never`. validate refuses everything and parse always throws." | the same warning |
| dead object in a property, array or slot | the same warning, with the path | same |
| union with at least one live arm | **nothing** | nothing |
| `{a?: never}`, `Record<string, never>` | nothing | nothing |
| `{s: symbol; a: never}` | error for `s` as today, and the warning | the warning, plus today's for `s` |
| `never` in a slot or item, for parse and JSON | the build errors of today | same |

Why a warning and not silence: `{id: string} & {id: number}` is almost always an accident, and its author must hear of it.

#### 3.6 Speed

Types without such a member get the same code, byte for byte. I compiled the whole run-types test program (12,339 generated files) with today's code and with the prototype. 16 validators differ, and each has a dead object in its type. 7 more files differ only in the random text samples that every build draws. No parse, JSON or mock file changed.

#### 3.7 Seeded mocks and tests that change

- **Seeded mocks:** none of the repo's changes. Only the literal clash moves: a mock before, a throw after.
- **JS tests:** 384 files and 12,380 tests in `features`, `suites` and `types` pass on the prototype. One pin was updated first: `types/dataonly.compile.test.ts`, the `n: never` row (and its budgets go down).
- **Go tests:** exactly two fail, both pins of the old reading: `TestDiag_PropertyAbsorbsUnsupportedChild_NeverProp` and `TestRender_NonDataLeavesTheDocument`.
- **Fuzz:** all fuzz lanes ran on the prototype: 522 tests passed, one failed, a mistake in the prototype: typed parse read `r.a` where strict TypeScript wants `r['a']`. Fixed; the two failing seeds and a 40 second soak on new seeds pass.
- The message change (3.5) is not in the prototype. It will also change `only_data_types_test.go`, `nondata_positions_test.go`, `devtools/test/runtype-diagnostics.test.ts` and `diagnosticTruth.smoke.test.ts`.

### 4. Reuse and new

Reused: the `never` arm each family already has, the parse checks that run after the body, the type-can-never-exist mark (`reflection/no_value.go`), the repo's way of calling TypeScript methods that are not exported.

New:
- `typefunctions/never_member.go`: finds the first required `never` member and writes parse's refusal. Parse builds a new object from the members it reads, so no existing step looks at a dropped one.
- A flag on the family options, true for validate and errors: "this family refuses `never`". The drop rule is shared by all families, and the others must keep today's JSON.
- `typeid.PropertiesOf`: reads the members of a clash before TypeScript drops them. One more linked TypeScript method; `third_party/` is not touched.
- A note on the type store, "TypeScript reduced this to never", read only by the union ordering. Without it, a Date in the first row of 3.4 moved from number 2 to 3. I saw that and fixed it in the prototype.
- One diagnostic, `data-type-has-no-value`. None of today's says "no value fits".
- No new kind walk, no new public function, no new option.

### 5. History

- `21857b603`, `a53cdb8a6` (2026-12-13): values that are not data are skipped, and `never` went in the same group. That is the cause. It did not hold because `never` is not "not data": the object itself cannot exist.
- `1611b6373`, `30922e63e` (2026-12-30), `19b2eb68f` (2026-12-31): the mark for types that can never exist, used by mocks. I use it for the message, not a second rule.
- `0e855d4dd` (2026-12-15): a union number is written only where two members collide. So numbers depend on which arms survive, which is why dead arms keep their place.
- `73297a926`, `f70dba7ba` (#994) and #995: joins and key rules. Same files, no overlap in behaviour.

The five related todos:

| todo | where it touches |
|---|---|
| invalid-mock-wrong-value-for-every-union-member | no shared code; mocks of dead types already throw first |
| mocks-of-recursive-unions | shares the same mark; I do not change it |
| client-and-server-number-union-members-differently | same ordering file; I only keep today's order there |
| union-merged-property-drops-a-declared-key | next to it: arm picking goes through validate, which gets stricter; its own bug stays |
| non-data-parity-matrix-and-never-signature | its matrix must list a `never` member as "refused", not "dropped". Its `(v: never)` signature is separate. I update that spec's line if you agree |

### 6. Risks

- **Breaking:** validators that passed now refuse, and `DataOnly<T>` keeps the member. `!` commit and release note.
- **JSON output:** unchanged for valid values, except the cured data loss. Checked by `output-compare`, also on main's own test files.
- **Native:** scriptc cannot read a key its type leaves out. I read it through `Record<string, unknown>`. A native program with union, object, record and optional property built and ran with the same answers as Node, with the new `DataOnly` too. Classes, Map, Set and tuples were not run natively yet; the suites will.
- **#990 (scriptc 0.6.1)** edits many of the same emitters. Whoever comes second rebases.
- **Two classes that clash on a private name** also become `never` in TypeScript, but no member is `never`. They stay an empty object, as today. The fix would be a different one.
- **Not run yet:** the native suites, `mion api-types` by hand, the private type budgets.

### 7. Tests

- `test/suites/validation`, `parse`, `serialization`: new rows in the group each fits: dead object alone, nested, class, key rule, union with one, some, all arms dead. Both marker shapes where the suite has both.
- `test/features/neverMember.test.ts`: the todo's table, the mark and validator agreeing, `T` and `DataOnly<T>` mocks agreeing, union numbers (3.4).
- `test/types/dataonly.compile.test.ts`: table 3.1 and the new budgets.
- Go: the two pins above, message rows, the literal clash, union order with a clash arm.
- Scriptc lists and case counts updated. No case leaves a lane.

### 8. Docs

- `03.validation.md`: short new note: required `never` = no value fits, optional `never` = the key must be absent.
- `04.json-round-trip.md` (what `DataOnly<T>` leaves out), `08.json-schemas.md` (`never` as a member), and the configuration page where it lists `never` under `onlyDataTypes`.
- Generated diagnostics page. Pages looked at in the running site. Release note.

### 9. Fuzzing

Yes, by extending two existing lanes, no new one. `dataOnlyOracle.ts` changes its rule from "a `never` member drops alone" to "the object has no value". `impossibleFuzz` gets one more check: what the mark calls impossible, validate refuses and parse throws on. Needs your confirmation.

### 10. Questions

1. **Warning level.** `data-type-has-no-value` as a warning, in both modes? Recommended: yes.
2. **Where it warns.** Also when the dead object sits in an optional property or a list, where the type still has values (`{p?: {a: never}}`)? Recommended: yes, everywhere but a union with a live arm.
3. **Literal clash.** Treat `{k:'x'} & {k:'y'}` as `{k: never}` (error names `k`, union numbers stay) instead of plain `never` (error at the root, encoders become build errors, numbers move)? Recommended: `{k: never}`.
4. **`DataOnly<T>`.** Keep the member as `never`, not the whole object? Recommended: yes.
5. **Fuzz lanes** of section 9? Recommended: yes.

### 11. Finish

Skill gate: lint, format, suites touched, native suites one at a time, review-pr, simplify passes. `final-size` in the header, `git mv` the spec into `docs/done/`. PR with the `pre-publish-e2e` label, and `behaviour-change` if the compare job shows only the changes above.

### Found on the way, not built

- F1. `createParseFn<{a?: never; b: string}>()({a: 1, b: 'x'})` gives `{b: 'x', a: undefined}`. validate refuses that value.
- F2. `never[]` takes `[]` in validate, but its parse is a build error and always throws, `[]` included.
- F3. Unknown keys writes missing members as undefined: `{}` for `{a: never}` gives `{a: undefined}`. On a missing nested object it throws `Cannot read properties of undefined`.
- F4. Classes that clash on a private name accept any object (see Risks).
