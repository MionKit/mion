---
type: feature
spec: full-plan
size: complex
status: done
created: 2026-12-29
---

# Generated mocks part 8b: the mock functions take `values` themselves

## Size

`complex`: one PR, mostly Go. Every generated mock function gets a second parameter and reads its part of `values`.

## Problem

After part 8a a call with `values` still ran the walker, so the walker could not be deleted (part 10).

## Direction

The function takes `values` as a typed second parameter. On the call context instead, every function costs one more dynamic
function under scriptc `--strict`.

```ts
function HITP_user(c: MockCall, v?: MockAnswer<T_user> | V_user): T_user {
  if (typeof v === 'function') return v(c.f.context(c.r));
  return {name: mockStringOf(c, v?.name), home: HITP_home.fn(c, v?.home)};
}
```

- `V_<id>` is the type of the settings, in a module of its own, `types/v/<id>.ts`.
- A plain string, number, bigint, boolean and Date is drawn by one shared helper that asks `values` first. That makes the text shorter:
  about 0.5 times on a mixed ten-member object, 1.5 times on ten booleans. A call without `values` is at most 5% slower.
- The walker (`mockType.ts`) is the reference: same value, same error text, same questions. The comparison suites and the type fuzz
  lanes compare both sides with random `values`.
- Settings are copied once when a list, or one object in two places, is in them: a list becomes an object keyed by position. The
  reason is scriptc, which turns settings into typed copies.

**A type that no value can satisfy throws** (owner, 2026-12-29), also when one function answers for the whole value. The build
marks it and the mock throws before any function is asked, in the walker too while it exists. The mark is its own: today's `never` mark decides which
optional fields and union members are drawn, so using it would change seeded values.

The build sees: a required `never`; two rules whose kinds never meet, text and number; more different items than the type has
values; a required name that a name rule refuses. A parent that needs such a field is marked too. An optional field, or a list
that may be empty, does not mark its parent. The test list, in Node and native:

| Type | Whole answer today | After |
| --- | --- | --- |
| `{a: string}`, key rule `'^a$': number` | used | throws |
| `[string]`, key rule `'^0$': number` | used | throws |
| `{a: string}`, names at least 2 long | used | throws |
| `{a: never; b: string}` | used | throws |
| `string[]`, contains a number | used | throws |
| `Set<string>`, contains a number | used | throws |
| `Map<string, number>`, contains `[number, unknown]` | used | throws |
| `[boolean]`, contains a number | used | throws |
| `string[]`, contains `'k'` twice, unique | used | throws |
| `{id: number; list: L}`, `L` = 3 different of `1 \| 2` | used | throws |
| `interface Endless {next: Endless; id: number}` | used | used: an object may hold itself |

**Limit**: two patterns that never meet, `^a` and `^b` on one text, cannot be seen by the build. An answer there is used as it is.

The error text of a marked type gives no advice to supply values.

**Node and native** (owner, 2026-12-29):

- What cannot work in a strict native program (`target: 'scriptc'`) gives a clear error there. Node keeps working.
- Node never throws only because scriptc cannot do something: that is noted as a scriptc limit or bug. Node throws where it makes
  sense by itself: wrong options, no valid value.
- scriptc cannot compile a list type with optional entries, not even when it is only named. So a tuple's `values` has one entry per
  slot, `undefined` for none. Run all four native groups for any change to the type of `values`.
- Natively an error about `values` names every field that asks for the same, and an answer comes back as an equal copy.
- Code behind `@mion-downgrade-error` is the developer's own choice: no work to make both sides equal there.

## Out of scope

- Going inside a union of objects, and values that are no data. Both can come later without a break.
- A check of an answer's type while mocking.

## Done when

- A call with `values` runs the generated function, for every kind that has one.
- The comparison suites and the fuzz lanes run with `values`: `{}` changes nothing, a named field holds exactly the answer.
- The table above is a test on both sides.
- No seeded value without `values` changed.
