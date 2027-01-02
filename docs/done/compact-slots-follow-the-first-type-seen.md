---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2027-01-01
---

# Compact JSON writes an object's values in the key order of the first type seen

## Size

`complex`: the compact JSON of most objects changes, in the compiler, every compact family, the schema and the docs.

Final: `complex` for the break only. The code is about 60 lines: one order, read by every writer and reader.

## Order

Part of the one breaking release, after `client-and-server-number-union-members-differently`. It changes the compact JSON of
nearly every object.

Owner, 2027-01-01: two different type ids are two different types everywhere; one type id must behave the same everywhere.
`X` and `Y` below have one id, so this gets fixed.

## Intent

Same type, same result everywhere; the JSON format changes once (owner, 2026-12-31).

## Context

Found while planning the union order, 2027-01-01, run on `main`:

```ts
interface X {
  a: string;
  b: string;
}
interface Y {
  b: string;
  a: string;
}
// the client also encodes Y, before X: X {a: '1', b: '2'} is written as ["2","1"]
// the server knows only X, and reads {a: '2', b: '1'}: no error, same type id
```

- Compact JSON has no key names: a value's place says which key it is.
- `X` and `Y` have one id, so one function. The first one the build reads sets the places.
- Keyed JSON, the default, decodes by name and is right.
- The union order fix cures the place of union members, not the places inside one object.

## Direction

Required keys by name, then optional keys by name (`compactPlaces` in `typefunctions/json_compact.go`). Both the name and
the optional mark are in the type id, so one id gives one order.

- A new optional key moves only the optional keys with a later name. A new required key moves the later names and every
  optional one. Another type for a key moves nothing.
- Names sort by bytes, so `Z` comes before `a`.

Only the compact places change. The text order of keyed JSON, errors, mocks, schema and reflection also follows the first
type seen, but no value is swapped there, and the written order is what people expect to read. A seeded mock of `X` can
differ between two builds for this reason: say so in the plan.

## Shipped

- Each key carries a `place` beside its written order, so decoded objects, parse and keyed JSON keep the written order.
- A merged union orders the keys of all its members the same way: required in every member first.
- `union-two-builds.test.ts` builds the same types twice with their keys written in another order, and each build reads
  the other's JSON. The `unionorder` fuzz lane now shuffles keys too and compares the compact types and encoders.
- An object of 30 keys in mixed order, before and after: encode 184 and 182 ns, decode 431 and 435 ns, parse 457 and 459 ns.
- Same type id, still another result in two builds: the values of a seeded mock, and which bad field parse names first.

## Docs

The JSON round trip guide, the part on compact: what sets the places and when they change. The release notes name the
break.

## Done when

- Two builds that read `X` and `Y` in another order read each other's compact JSON, tested in two processes.
- The release notes say what to do with stored compact JSON.
- The simplify-docs and simplify-comments passes ran, each as its own commit.

## Plan: compact places (approved 2027-01-01)

Approved with four additions: shuffle the keys in the `unionorder` lane, check what a compact parse error names, tell users
that both sides update together, and measure a 30 key object.

What the build changed: nested compact objects of two types are still checked apart (test "does not group members whose
nested objects are two types"), because their slot says which type it holds. A compact parse error names the list index, as
before, and the index is now the same in every build.

Up front: seeded mock output does NOT change. Keyed JSON does NOT change. Key order of decoded objects does NOT change. Only the places in compact JSON change.

Reproduced on main with two real builds (X only, and Y first), 15 types, every factory: X {a:'1',b:'2'} is ["1","2"] in one build and ["2","1"] in the other, same type id.

### 1. Goal
One type id gives one set of compact places in every build. Done when:
- two builds that read X and Y in another order read each other's compact JSON, tested in two processes;
- the release note says what to do with stored compact JSON;
- the docs and comment passes ran, each as its own commit.

### 2. Size
Kept: `complex`, because it is a breaking change of a format. The code itself is small: I estimate 40 to 60 lines outside tests.

### 3. Change (all in pkg/cachegen/typefunctions)
1. One compare function: required first, then the name by bytes. Key names and the optional mark are both in the type id, and a name is there once, so one id can give only one order.
2. `collectCompactDeclaredSlots` (json_compact.go) keeps returning the keys as written, and gives each one a `place` from that compare. Keyed readers share this function and ignore `place`, so their output cannot move.
3. The writer, the readers and the printed C_<id> type use `slot.place` where they use the loop index today.
4. Merged object unions: `FlatMergedProp` gets the same `place`, set where the layout decides it is positional (`layoutUnion`). Same compare; "required" = required in every member.
5. `baseShapeKeyObject` (parse_union_group.go): nested compact objects with the same keys now always have the same places, so its key can always be sorted. That removes a special case and its `root` field.
6. Disk cache version 82, or the next free one.

Why `place` and not just sorting the list: sorting would also change the key order of a decoded object and which bad field a parse names first. The todo says only the compact places change.

#### Every place that reads or writes a compact place
| what | goes through |
| --- | --- |
| encoder: `createPrepareForJsonFn`, `createJsonEncoderFn` (cj, jeCO) | slots / merged layout |
| decoder: `createRestoreFromJsonFn`, `createJsonDecoderFn` (cjr, jdCO) | same |
| `createParseFn`, `createJsonParseFn` and their union key forms (prc, prck, jpCO, jpCOU) | same |
| merged union readers: `layout.slot`, `wireDiscAccessor`, `emitUnpackPositionalMerged` | indexed by hand today, will use `place` |
| typed TypeScript and native output: typed_wire_compact.go and the C_<id> printer | slots / merged layout |
| classes without a serializer | slots |
| classes with a registered serializer | the serializer writes its own JSON: no places |
| router and client | no place of their own, they only call the functions above |
| batch mappings | use the param index, not object places |
| largest JSON size (jsonsize.go) | a sum, order does not matter |
| JSON schema | `compact` throws there: no schema for it exists. OpenAPI: I found no compact handling |
| `mion convert` | no compact places |
| `createCompactSchemaFn` | does not exist |

#### The order, as it will be
| case | place |
| --- | --- |
| required keys | first, by name |
| optional keys, `@nonEnumerable`, setter only | after them, by name |
| `a: string \| undefined`, `a: undefined` | required, so in the first group; an undefined value is written `null`, as today |
| `n?: never` | optional group, always its "missing" mark, as today |
| `n: never` | no value of the type exists; refused as today |
| functions, methods, symbols, statics, symbol keys | no place, as today |
| `1`, `01`, `10`, `2` | text by bytes: `01`, `1`, `10`, `2` |
| odd characters | by bytes: `"`, `Z`, `a`, `a b`, `a!`, `é` |
| index signature beside keys; an optional `any`/`unknown` | object stays keyed, no places, as today |
| merged object union | required in every member by name, then all others by name |
| member numbers in a union | unchanged (#1005) |
| class, `A & B` | as an object with the same keys |
| tuples, route params | unchanged; only objects inside them change |

#### Which order is best
JSON size is the same for all three. Every place is always written, a missing optional key as `0`, `null` or `false`, and parse refuses a list of another length. So today nothing at the end can be left out.

| user change | required then optional | plain by name | id text as is |
| --- | --- | --- | --- |
| add an optional key | moves later optional keys | moves every later key | as the first |
| add a required key | moves later required keys and all optional ones | moves every later key | as the first |
| required becomes optional | moves | moves nothing | as the first |

"Id text as is" equals the first one, except for odd names: the text holds the closing quote, so `a!` comes before `a`. That is hard to explain.

I recommend required by name, then optional by name, as the todo says. Adding an optional key is the most common edit and moves the least. It also allows leaving off missing keys at the end later, a smaller JSON (not built here).

#### Types
There is no typed helper for the compact shape. `JSONShape<T>` spells the keyed JSON only, and a compact encoder returns `unknown`. So no sort at type level, no type checking cost, and nothing changes for the user.

#### What else follows the first type seen (checked with the two builds)
- Another RESULT: compact places (fixed here), and two things this PR leaves alone:
  a. Seeded mocks: same seed, other values, as keys draw in written order. Example: seed 7 on X gives another `a` in each build.
  b. Parse stops at the first bad field. `{}` read as X says "expected string at $.a" in one build and "$.b" in the other. Both are true.
- Only another ORDER: keys in keyed JSON and decoded objects, the list of validation errors, removeUnknownKeys, schema `properties` and `required`.
- Same: validate, type ids, which union member is picked, two possible discriminants, two index rules.
- By reading, not by a run: `unionDiscriminators` in reflection can name another property on a tie. Only reflection data: no generated function reads it.

### 4. Reuse and new
Extends the slot list and the union layout. New: one compare function and a `place` field on two structs. No flag, diagnostic, public API, file or kind walk.

About "no second sort": #1005's `compareIDTexts` sorts whole id texts inside the `runtype` package and reads `a2` before `a10`. Here only unique names are compared, by bytes, as the todo asks. Using it would mean exporting it and passing id texts into the emitters, for no gain. See question 1.

### 5. History
#1005 fixed the order of union members and said in its Limits that the keys inside one member were left. This is that rest. #1005 holds: its member order does not depend on key order.

### 6. Risks
| risk | check |
| --- | --- |
| breaking: compact JSON of most objects | `!` commit, release note |
| a place missed, writer and reader disagree | two-build test, round trip suites, typed emit fuzz, native suites |
| keyed output moves | output-compare, run on main's test files too: every changed module must belong to a compact family or a C_ type. Keyed modules byte for byte |
| old cache entries | version 82 |
| the change is wider than meant | behaviour-compare: only compact JSON texts, and reads of them, may differ |
| speed | same reads, writes and bytes, no runtime sort. Decoded objects keep their shape. I expect no loss; I will compare encode and decode before and after |

Shared files: parse.go and parse_union*.go with the "rewrites into parse" work. It merges first and I rebase. I do not touch typeid.go, serialize.go, joined_objects.go, router or client code. format.go and the cache test are shared for the version number.

Limit: a changed type still moves places. Client and server must share the same type, as the docs already say.

### 7. Tests
- packages/devtools/test/union-two-builds.test.ts, same set-up, new exchanges: X/Y, optional keys, number-like and odd names, nested, class, `A & B`, merged union, union with a discriminant, route-like params tuple. All strategies, both directions.
- Go: a table of places (`TestCompactPlaces`). `compactWireForm.test.ts` pins one list with both `getRunTypeId` shapes.
- Fixed compact texts in compactWireForm, the wire type rows and others get the new places.
- One Go case, "does not group nested objects with different property slot order", gets its real reason: the nested objects are two types.
- The `unionorder` lane shuffles the keys of its last build, and compares the compact types and encoders of it.

### 8. Docs
- runtypes/guide/json-round-trip, existing list on `compact`: it says "in the order your type declares them", which becomes false. New: required by name, then optional by name, and when places change.
- rpc/server/json-round-trip, "Compact Payloads" and the strategy table ("in order").
- Comments in any example whose compact text moves, such as all-factories.
- Release note in the breaking commit: update client and server together; stored compact JSON must be decoded with the old version and encoded with the new one; keyed JSON is not touched.

### 9. Fuzzing
No new fuzzer: this is a fix, and the round trip, typed emit and unionorder lanes cover it. I run typed emit on a few seeds before pushing.

### 10. Questions (my answer first)
1. Plain byte order of names, not the number-aware compare of #1005? Yes: simpler, and it is what the todo says.
2. Keep the written key order in decoded objects, moving only the places? Yes.
3. Leave seeded mocks and "first bad field" as they are? Yes: the todo says so for mocks. Making them equal would change every seeded mock.

### 11. Finish
Gate, review, both simplify passes, `final-size`, spec to docs/done with `status: done`, PR with `pre-publish-e2e`, `behaviour-change`, and `website` if an example or page changes.
