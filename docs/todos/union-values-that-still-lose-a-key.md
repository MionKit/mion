---
type: fix
spec: guidelines
size: complex
status: ready
created: 2027-01-02
---

# Union values that still lose a declared key

## Size

`complex`: three rare leftovers of the union member choice (#1026), and the first needs care for its cost.

## Intent

The JSON encoder writes a union value as the member that keeps all its data. In three cases it still picks a member that
drops a key, without an error. All run on main, 2027-01-02:

```ts
// 1. Two types that hold themselves: only the first level is looked at. Keyed and compact.
type A = {id: string; next?: A; a?: string};
type B = {id: string; next?: B; b?: string};
// A | B, {id: '1', next: {id: '2', b: 'b'}} is written as {"id":"1","next":{"id":"2"}}
// {id: '1', b: 'b'} and the same value with `a` in place of `b` are right

// 2. An index signature beside an object, as the whole type. As a property ({p: ...} | {p: ...}) it is right.
type Open = {[key: string]: {id: string}} | {c: {id: string; email: string}};
// {c: {id: 'i', email: 'e'}} is written as {"c":{"id":"i"}}
// compact too, once both keys are optional: {[key: string]: {id: string; a?: string}} | {c: {id: string; b?: string}}
// {c: {id: 'i', b: 'b'}} is written as [0,{"c":["i",0]}]

// 3. A class beside a plain object, as the whole type. As a property it is right.
class F {f = 'f'}
type WithClass = F | {f: string; g: string};
// {f: 'f', g: 'g'} is written as [0,{"f":"f"}]
```

## Direction

- The choice: `union_dropped_probe.go`, `union_member_pick.go` and `atomicEncodeDispatch` in `union_flat_layout.go`, all in
  `ts-go-runtypes/pkg/cachegen/typefunctions/`. Same rule as #1026, no second one.
- Case 1: the key test stops where a pair of types meets itself. Testing every level again from each level would make the
  cost grow faster with depth, so look for a way to answer once for the whole value. `unionMemberDepth.test.ts` must stay
  green.
- Cases 2 and 3 take the first member that fits at the root. `leavesToObject` does the right thing for a union with member
  numbers: see if it can run without them, and for a class.
- JSON written before the fix must still read.

## Docs

The line on dropped keys in `container/website/content/02.runtypes/02.guide/04.json-round-trip.md` stays true.

## Done when

- The three values come back whole in `clone`, `mutate` and `compact`, through both call shapes, on Node and native.
- Output-compare shows only unions of these three kinds.
- The simplify-comments pass ran on every touched source file, as its own commit.
