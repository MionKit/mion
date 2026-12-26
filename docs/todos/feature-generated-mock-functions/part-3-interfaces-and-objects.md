---
type: feature
spec: full-plan
size: complex
status: open
created: 2026-12-26
---

# Generated mocks part 3: interfaces, object literals, index signatures and methods

## Size

`complex`: one PR. New arms in the mock emitter for object literals, properties and index signatures, one pure helper,
one runtime dispatch condition, one type-only alias, grid shape rows, and a parity suite group. No public API, wire, or
diagnostic change. It does not need a split.

Preconditions: the walker's known wrong values are fixed on main (listed under Context, "Fixed before part 1"); part 1 (family, helpers, dispatch, parity suite) and part 2 (the shared "mock this child" step, the
item context that shrinks nested collections, the absent draw, circular types kept on the walker). Names from parts 1
and 2 below are their plans' suggestions: take the real ones from the merged code.

## Problem

After parts 1 and 2, atomics, arrays and tuples run a generated mock function. Every type with an object in it still
runs the runtime walker, so almost no real type is generated. This part prints the object:

```ts
type User = {id: number; nick?: string; home: Address};
// generated, TypeScript output (helper names are suggestions)
function mk_User(c: MockCall): T_User {
  return {
    id: rndNumber(c.r, c.o.minNumber, c.o.maxNumber),
    nick: rndAbsent(c.r, propProbability('nick', c.o.optionalProbability, c.o.optionalPropertyProbability))
      ? undefined : rndString(…),
    home: mk_Address.fn(c),
  } as T_User;
}
```

**This part changes no seeded output.** Same seed and options, same values, same keys, same key order as the walker.

## Context

### Fixed before part 1

A separate PR fixes the walker first. This plan is written against the walker **after** it. The rows that touch objects:

- **A declared property wins over an index key of the same name.** `{key0: 'lit'; [k: string]: string}` keeps
  `{key0: 'lit'}`, and `{0: 'x'; [n: number]: string}` keeps `{0: 'x'}`.
- **An optional `never` is always absent.** `{a: number; b?: never}` never throws.
- **The probability table counts its own keys only.** `{toString?: string}` with `{other: 1}` uses the general
  probability.
- **A property named by a unique symbol** (`{[tag]: string}`) is no longer written under an internal text key. That PR
  settles whether it is written under its symbol or left out.
- **A property named `__proto__` holding an object leaves the mock's prototype alone**, with the same draws.
- **A member holding a buffer is left out when `nonDataTypes` is off** (`{a: string; b: Uint8Array}`), instead of a throw.
- `maxMockRecursion: 0` means the same as 1.

Read the merged fixes before building. Where a fix changed draws (an optional `never` may or may not keep its presence
draw), the generated code follows it. The parity check fails otherwise.

Decided with the owner: an absent optional property keeps its key holding `undefined`, as today.

### Assumptions

Part 1's owner questions were open when this was written. This plan takes its recommendations: exact seeded parity
with the walker, and template literals generated in part 1. If the owner chose otherwise, re-check "Draw order" and
the template keys below.

### Owner rules for this feature (strict, 2026-12-26)

1. No big change to the architecture beyond what the umbrella describes. A bug fix found on the way is only the
   smallest fix for that bug.
2. Anything else found (a bug, a doubtful logic case, a new design, a wider refactor, a breaking change): do not build
   it. Report it to the owner with a tiny example.
3. Seeded mock output: say whether it changes (`mockSeed.test.ts` pins the draw order), and wait for the owner's OK.
4. Every new Go kind walk is a visitor under the visitor contract test (labelled switch, row test), per
   `ts-go-runtypes/AGENTS.md` and `docs/done/feature-visitor-contract-test/`.

### What the walker does with an object today

Read in `packages/run-types/src/mocking/mockType.ts` (`buildObjectLiteral` and the property / index signature arms).

- It walks the members in order: declared properties and methods in declaration order, then index signatures, then call
  signatures (the Go serializer writes the list in that order, `projectMembersInto`). So a declared member is always
  drawn before an index signature.
- **Property**: every named property gets a key, also when it is absent: `{a?: number}` absent mocks as
  `{a: undefined}` (reproduced), not `{}`.
- **Optional property**: one `float()` before the child. Absent when `float() > probability`. The probability is
  `optionalPropertyProbability[name]` when that is not `undefined`, else `optionalProbability` (default 0.5). A
  required property makes no such draw.
- **Range check**: the property arm throws `optionalProbability must be between 0 and 1` when the probability it picked
  is below 0 or above 1. It runs for **required** properties too, before the child is drawn. Reproduced:
  `{a: number}` with `optionalProbability: 2` throws, and so does `optionalPropertyProbability: {a: -1}`. A table entry
  for a name the type does not have is never checked. An object with no property never throws.
- **Method** (and any pure function-typed required property, which the graph stores as a method): no key and no draw.
  With `nonDataTypes: true`, a key holding `() => undefined`, still no draw.
- **Call signature** on an object: skipped.
- **Index signature**: builds its own record, then `Object.assign`s it over the object.
  - Count: `int(0, maxRandomItemsLength)`, with the object's own options (not shrunk).
  - Keys: `key0`, `key1`, … for string; `0`, `1`, … for number; `Symbol.for('key0')`, … for symbol; a mocked template
    string for a template literal key.
  - A template key equal to one already in **this index signature's own record** is drawn again, up to 5 more times.
    After that it overwrites. A declared name does not trigger a redraw: its value is drawn, then not written.
  - The key is drawn before its value. The value uses the shrunk options (nested collection shrink, part 2); the
    template key uses the unshrunk ones.
- `{}` mocks as `{}`.
- A property named `__proto__` never gets a key, but its value is drawn.

### What the value type (`T_<id>`) looks like

The mock function returns `T_<id>`, the **data-only** projection of the type. For an object it differs from the runtime
graph in ways the emitter must handle:

- it drops methods, call signatures, symbol-keyed members, `__proto__`, and any property whose value is not data
  (`symbol`, a function, an object of only methods);
- it keeps `readonly` on properties and on index signatures;
- an optional property prints `k?: T`, without `| undefined`;
- a template literal index key is widened to `string`.

### What part 2 gives and part 5 needs

- `itemContext(c)`: the context for the items of a collection (one level deeper, item cap divided). Atomic bodies and
  arms never shrink anything themselves.
- `rndAbsent(random, probability)`: `random.float() > probability`, one draw.
- The context: `r`, `o` and `d` (the default options) from part 1, plus `itemLevel` from part 2. A child context keeps
  every field it does not replace.
- Optional and rest tuples are generated in every output mode, so an object holding one is generated too.
- The refusal of circular types is one check at the root of an entry, for every kind. This part adds nothing to it.
- **Every child value goes through one shared "mock this child" step.** Part 5 puts the recursion count in that step.
  The walker enters the property node and the index signature node as nodes of their own, each with its own count and
  its own option decay, before the value's type. So the step must be told the **member node**, not only the value type.

### Closest family

removeUnknownKeys (part 1's model) builds an object the same way: a literal of declared properties, then keyed writes
for index signatures, unnamed nested objects inlined, named types called. This part follows it, except for two points
where a mock differs: optional properties stay inside the literal (blocker 1), and it has no loose fallback (part 1).

### Facts proven while planning

TypeScript cases ran with the repo's `tsc` under `strict`, `exactOptionalPropertyTypes`, `noUncheckedIndexedAccess`,
`noPropertyAccessFromIndexSignature` and `noUnusedLocals`. scriptc cases ran with 0.5.1:
`build --strict --tier static-only`, output compared with Node over a seeded run. Re-check each with a file of a few
lines: a small class with a `float()` method, and one function returning the shape.

| Shape                                                                       | `tsc` strictest    | scriptc strict                          | Same output as Node                                              |
| --------------------------------------------------------------------------- | ------------------ | --------------------------------------- | ---------------------------------------------------------------- |
| `{a: absent ? undefined : x}` returned as `{a?: string}`                    | **TS2375**         | builds                                  | yes                                                              |
| the same literal `as T`                                                     | ok                 | static                                  | yes, nested and with an index signature too                      |
| the slot `undefined as never`                                               | ok                 | static                                  | **no**: crashes at run time on an object with an index signature |
| `...(absent ? {} : {a: x})` (key left out)                                  | ok                 | static                                  | yes                                                              |
| local object of type `T`, then `_r[k] = v` in a loop                        | ok                 | static                                  | yes                                                              |
| `{a: x, ...record}`                                                         | ok                 | **dynamic tier** (SC6107)               | yes                                                              |
| keyed write when a declared property has another type than the index value  | ok                 | **refused, plain build too** (SC1090)   | -                                                                |
| that object as two parts merged, `{..._r, ..._x} as T`                      | ok                 | dynamic tier (SC6107), plain build fine | yes                                                              |
| `Mutable<T>` local (`-readonly` mapped type) for a readonly index signature | ok                 | static                                  | yes                                                              |
| template key with a `Set<string>` of used keys                              | ok                 | static                                  | yes                                                              |
| symbol index signature                                                      | ok                 | **refused** (SC2006), plain build fine  | yes                                                              |
| string and number signatures with different values                          | ok                 | **refused** (SC2006), plain build fine  | yes                                                              |
| spread of an extra non-data key                                             | ok (see blocker 4) | dynamic tier                            | yes                                                              |
| `{a: (void draw(), value)}`                                                 | ok                 | static                                  | yes                                                              |

Three more, same method:

- writing with a skip for a declared name (`if (k0 !== 'id-1') _r[k0] = v0`): ok, static, same as Node;
- `b: (void <draw>, undefined!)` for `b?: never`: ok, static, same as Node;
- **an integer-like key added to an object that has declared keys comes last under scriptc.** `{n: 1}` plus `b`, `a`, `1`
  lists as `n,1,b,a`; Node gives `1,n,b,a`. Same with the keyed write and with the merge. An index-only object and
  integer-like names in a literal order like Node.

More `tsc` facts:

- the literal cast still catches a wrong child: `{a: absent ? undefined : <number>} as {a?: string}` is TS2352;
- writing through a `readonly` index signature is TS2542, and assigning a readonly optional property after the literal
  is TS2540;
- `('x', value)` is TS2695, `(void 'x', value)` is not.

scriptc's native binary is not executable in a fresh `node_modules` (install scripts are off). The repo's scriptc
command rebuilds it; for a probe, copy `node_modules/@scriptc` to a scratch dir and mark the binaries executable.

### In flight elsewhere

PR #928 (optional properties named like `toString`, JSON restore) edits the restore emitters, `accessors.go` and the
format count rules. A mock has no input object, so it never tests whether a key is present: **this part touches none of
those files.** The only shared point is the disk cache format. As in parts 1 and 2, no bump is planned (new `mk`
entries only, no existing family's bytes change). If one is needed, it is main + 1 for whichever PR merges second.

## Blockers

**1. Draw order, key order and evaluation order must all be the walker's.** Solution: print one object literal with the
members in the graph's order. JavaScript evaluates a literal top to bottom, so the draws, the keys and the walker agree
by construction. An optional property stays in place: `nick: rndAbsent(…) ? undefined : <child>`. Contexts made before
the literal draw nothing, so they do not move any draw. An optional `never` prints `(void <presence draw>, undefined!)`,
or just the `undefined!` if the walker's fix dropped the draw.
Rejected:

- removeUnknownKeys' shape (required properties in the literal, optional ones assigned after): changes the draw order
  and the key order, and a readonly optional property fails TS2540;
- one local per property, then the literal: same result, more code.

**2. An absent optional key holding `undefined` does not type under `exactOptionalPropertyTypes`** (TS2375). Solution:
cast the literal to its value type, only when the object has an optional property. Tuples already do this in other
families (`asTypeOfCode`). Every nested inline object casts its own literal. An object with no optional property
returns the bare literal, so the compiler also checks for missing keys there.
Rejected:

- `undefined as never` per slot: compiles, but crashes a scriptc binary when the object has an index signature;
- conditional spread (no key when absent, `...(absent ? {} : {a: x})`): types without a cast, but changes the mock. The
  owner keeps the key.

**3. Index signatures: no keyed write into the literal's own type in every case.** Solution, one block:

```ts
const _r: T = {id: …};                       // the declared literal
for (let i0 = 0, n0 = <int 0..max>; i0 < n0; i0++) _r[`key${i0}`] = <value>;
return _r;
```

Three cases need more:

- **A key that is a declared name** is drawn with its value but not written, as the fixed walker does:
  `const v0 = <value>; if (k0 !== 'id-1') _r[k0] = v0;`. The build knows the declared names and the shape of the keys
  (`key<n>`, an integer, the template's pattern), so the test prints only for names the signature can produce: most
  objects print none. The skipped key still counts as used for the template redraw. A key from an **earlier index
  signature** is still overwritten in place.
- **Readonly index signature** (TS2542): the local is typed `Mutable<T>`, a one-line type-only alias
  (`{-readonly [K in keyof T]: T[K]}`) in the mocking subtree, imported by name like part 1's context type. Only used
  when a signature is readonly.
- **Mixed object under scriptc** (a declared property of another type than the index value, or two signatures of
  different values): scriptc bug 11, `mixed-index-signature-write`. When the profile says so
  (`LooseMixedIndexSignatures` and `hasMixedIndexSigObject`, both exist), the loop writes into a second record typed by
  the index value alone, and the block returns `{..._r, ..._x} as T`. Same keys, same draws, still no `any` / `unknown`.
  A strict scriptc build puts that function on the dynamic tier: pinned, named by the registry entry. The scriptc
  strict feature's part 3c may retire bug 11, and this form with it. The existing check compares type ids, so it is a
  little wider than the bug (`{a: 'x'; [k: string]: string}` would build static either way): accepted, one shared check.
  Most mixed types have a union as index value and stay on the walker until part 4. Test this form here with a literal,
  or a template key next to a property of another type.

Rejected:

- always building the index record apart and spreading it into the literal: one form for every case, but dynamic under
  strict scriptc even for `{a: number; [k: string]: number}`;
- a loose `any` copy, as removeUnknownKeys does for bug 11: breaks the family's typing rule.

**4. Members the value type does not have** (a method under `nonDataTypes`, a `symbol` property):
the walker writes them, but the literal refuses an extra key (TS2353), and next to a string index signature even a
spread fails (TS2322). Solution: spread them in place through a hidden type: `...({s: <child>} as {})`. It compiles in
both cases, keeps the key order and the draws, and prints as a plain spread in JS output.

- A method prints `...((c.o.nonDataTypes ? {greet: () => undefined} : {}) as {})`.
- Under the scriptc data-only profile (`DataOnlyValues`) the key is not written, as in every other family there, and a
  method prints nothing. A dropped property still makes its draws, so a seed gives the same data on both targets:
  `(void <child>, <next property's value>)`, or a `void <child>;` statement before the return when nothing follows.
- An optional dropped property keeps its presence draw inside that expression.
- **A property named by a unique symbol** follows the walker's fix. Left out → no key, and only the draws the walker
  still makes. Written under its symbol → the same spread with a computed key, `...({[<symbol>]: <child>} as {})`,
  reaching the symbol the way the fix does.
- A buffer member keeps its object on the walker until part 6 gives it a form. Part 6 prints it like a method: a key only
  with `nonDataTypes` on.

Rejected: a runtime condition sending `nonDataTypes` to the walker (one more condition for part 6 to remove, for one
short spread); casting the whole literal to hide the key (a symbol value is not comparable to a string index).

**5. `__proto__` as a literal key sets the prototype.** The value type has no such key either. Solution: treat it as a
dropped property on every target (blocker 4's draw-only form): the value is drawn, no key is written and the prototype
is left alone, exactly like the fixed walker.

**6. The 0..1 range throw.** Printing the check per property adds bytes to every type for a wrong option value.
Solution: one more dispatch condition in `createMockDataFn`, as part 1 does for hooks and `invalid`: when
`optionalProbability` or any entry of `optionalPropertyProbability`, in the root bag or in any slot bag of
`tupleOptions` / `paramsOptions` at any depth, is below 0 or above 1, run the walker. The error, its text, and which
types throw stay exactly today's. Generated code has no check.

- The walk over the slot bags remembers the bags it saw (a bag may hold itself). If part 2 merged such a walk for
  `maxMockRecursion`, use it for both tests; if not, this part adds it. It stays until part 10.
- The decay of part 5 only divides by a level of 1 or more, so it never takes a value out of range.
- The test is written as the walker's (`p < 0 || p > 1`), so `NaN` and `undefined` pass as they do today.
- Part 10 deletes the walker and this condition, and the check needs a new home. Recommended: the probability helper of
  this part (Design), where an optional property's probability is picked. Not `rndAbsent`: tuple slots share it and never
  throw. The owner's choice is asked in part 10's todo.

Rejected: a check in each property (bytes in every type); a check for optional properties only, or once at the options
merge (both change which calls throw).

**7. A child with no generated form yet.** Solution: part 1's seam, unchanged. `CodeNS` in an inlined child makes the
whole object's entry missing, and a missing named child drops the parent. The type runs the walker, with no diagnostic.
Still walker after this part, for an object that reaches one: unions and intersections (4), circular types (5), an
optional function property, `object`, Date, Map, Set, classes, Promise, regexp (6), any formatted node (7).

**8. Reading a table by a property name.** `table.toString` types as a function (TS2322). Solution: a pure helper that
takes the name as a `string` picks the probability, so every name reads the same way.

**9. An inlined child loses its member node.** A property whose value is inlined prints only the value's code, so
nothing would tell part 5 that a property was entered. The parity suite would not catch it here (no circular type is
generated yet), and part 5 measured different values in 44 of 600 random circular mocks without the member count.
Solution: the object arm compiles **every** member through the shared step, naming the member node (the property or the
index signature) and its value type, inlined or called alike:

- the step returns the context the child uses, and the arm reads **everything** of that member from it: the presence
  draw, the probability, an index signature's count, its template keys, its `itemContext`. Nothing prints the literal
  parameter `c`. In this part that context is the object's own, so the output shows `c`;
- the arm must accept context locals before the literal (part 5 makes one per member on a cycle). The object then prints
  as a block, `const c1 = …; return {…} as T`, and nothing else moves;
- an index signature is one member (entered once by the object), and each of its values is a child entered from the
  `itemContext`.

If part 2's step takes only the value type, widening it is the first commit of this part.
Rejected: letting part 5 find the member from the child's type (the same type sits under many properties); leaving the
property out when it is inlined.

**10. The family grid cannot show these arms.** Its object, property, index signature and `record` rows all hold one
"busy" object (a `Date`, a lowercased string, a string array), so their `mock` cells stay `unsupported` until part 7.
Solution: more shape rows, as part 2 did for arrays: an object of a string and an optional string, and a record of
strings, with a cell for every family.

None found for: the wire, public types (one type-only alias in the mocking subtree, listed in the PR), diagnostics,
existing families, bundle size (only mock sites demand the entries).

## Design

### Object literals

The arm prints one literal expression when the type has no index signature, and a self-returning block when it has one.
Members in graph order:

| Member                                               | Printed                                                                |
| ---------------------------------------------------- | ---------------------------------------------------------------------- |
| required property                                    | `name: <child>`, through the shared step (blocker 9)                   |
| optional property                                    | `name: rndAbsent(…, propProbability('name', …)) ? undefined : <child>` |
| method, method signature                             | blocker 4                                                              |
| property or symbol-keyed member the value type drops | blocker 4                                                              |
| optional `never`                                     | always `undefined` (blocker 1)                                         |
| `__proto__`                                          | draws only (blocker 5)                                                 |
| call signature                                       | nothing                                                                |
| property without a child                             | `undefined`, with the presence draw when optional                      |

- **Names.** Quote through the existing literal-key helper (`jsonObjectKeyLiteral`), which quotes any name that is not a
  safe identifier (`'a-b'`, `'1'`). `toString` and `constructor` are ordinary own keys in a literal. Every declared key
  is always written, so nothing is ever read from the prototype. Integer-like names sort first in JavaScript, in the
  walker's object as well.
- **Structural rules.** An object with a format annotation, `patternProps`, `propNames` or key bounds answers `CodeNS`
  (part 7).
- **Circular** objects are kept out by part 2's root check, with no code here.
- **Inline or call.** The family's default, as removeUnknownKeys: an unnamed nested object is inlined, a named type is
  its own function called with `child.fn(c)`, and an unnamed type of more than 32 nodes used twice in one body gets its
  own function (`RepeatTracker`). A large object stays one literal; nothing splits it.
- An object does not count as a collection: its properties get the object's context, not a shrunk one.

### Properties

The property arm (also reached as a root) returns the child, or `undefined` when an optional one is drawn absent. The
object arm uses the same code for the value and adds the key.

### Probability helper

One pure registered helper next to part 1's: `propProbability(name, probability, table | undefined)`. The table's **own**
entry when it is `!== undefined`, else the general probability. It draws nothing. Part 2's `rndAbsent` then makes the
draw. **The only copy**: the expression moves out of the walker, and the walker calls the helper from its old place, as
part 1 does for draws. With an `undefined` probability (a slot bag that sets none) the draw says present, as
today.

### Index signatures

One loop per signature, in graph order, after the declared literal:

- count: `int(0, maxRandomItemsLength)` from the member's own context. It ignores `arrayLength`, like a rest slot.
- values: the child compiled on `itemContext(<member context>)`, made once before the loop. Give the local its context
  type, or a hoisted child types its parameter `any` (part 2 found this).
- key by kind: `` `key${i}` ``, `i`, `Symbol.for('key' + i)`, or part 1's template helper run on the member's own (unshrunk) context.
- template keys redraw against a `Set<string>` of this signature's own keys:

```ts
let k0: string, a0 = 0;
do k0 = <template>; while (a0++ < 5 && used.has(k0));
used.add(k0);
_r[k0] = <value>; // with the skip of blocker 3 when a declared name matches the template
```

That is 1 + up to 5 draws and then an overwrite, as today. A plain "does `_r` have it" test would be shorter, but it
also sees declared names (`{'id-1': string; [k: `id-${number}`]: string}`) and would change the draws there.

- The key-kind switch is its own small helper, labelled `//mion:kind-subset`, with a row test over every kind: code for
  string, number, symbol and template literal, `CodeNS` otherwise. The walker throws for the others, so the throw stays
  the walker's.
- A key with a format annotation answers `CodeNS` (part 7).
- The index signature arm as a root (the grid asks for it) prints the same block over an empty object.

An object with only an index signature is the same block with an empty literal.

### Runtime

`createMockDataFn` gains the range condition (blocker 6). Nothing else changes.

### Nothing reads the built object to decide a draw

Declared members are printed one by one. Index loops count with a number, template redraws ask their own `Set`, the
declared-name skip compares names known at build time, and the table is read by name. Nothing lists the keys of the
object. So the integer-like key order of scriptc (Limits) changes how a mock prints there, never its draws or values.
Later parts that list keys (7d, 7e) must not read them off the merged object.

### Visitor contract

- The family grid gets the shape rows of blocker 10, `code` for the mock family. The busy rows stay `unsupported`.
- Method, method signature and call signature stay `unsupported` as roots: the object arm handles them as members and
  never visits them.
- Any member-kind switch is labelled, and names every kind or is a labelled subset with its row test.

### Stages (each leaves the tree working)

1. **Shared step** told the member node, if part 2's is not (blocker 9); **probability helper**; **range condition**.
   With their tests. No type changes path.
2. **Objects**: declared properties, optional ones, names, `__proto__`, methods, dropped members. An object with an
   index signature still answers `CodeNS`. Grid shape row, Go output tests, parity suite.
3. **Index signatures**: the four key kinds, readonly and mixed forms. Grid shape row, key row test, parity cases.
4. **Strict typing and scriptc**: the strictest typecheck sites and the scriptc suites. Pins re-measured.
5. **Passes**: simplify-comments over every touched source file, committed on its own.

## Tests

- **Go, grid and key-kind row test**: as above. Break one row on purpose, watch it fail, restore it.
- **Go, typed output**, plain TS and scriptc profiles: no `\b(any|unknown)\b` in the entry; the cast appears only with an
  optional property; `Mutable` only with a readonly signature; the merged form only for a mixed object under scriptc.
- **Go, shared step**: a property, an optional property, a dropped property and an index signature each reach the step
  with their member node, for an inlined and for a called value.
- **Go, JS output**: names with a quote, a backslash, a dash, a leading digit are quoted and escaped. `__proto__` is
  never a literal key. No type syntax leaks.
- **Go, seam**: an object holding a union, a `Date`, a formatted string, an optional function, a circular reference or
  `patternProperties` renders no `mk` entry and no diagnostic.
- **JS, helper**: the probability helper with no table and with a table entry set, 0, absent, `undefined` and inherited
  (`toString`: ignored). The walker calls the same helper (no second copy).
- **JS, generated vs walker** (part 1's parity suite, a new `Objects` group): every case goes through `checkSameValues`,
  both call shapes. This part adds the comparison for objects: values strictly (an `undefined` key is not a missing key),
  `Object.keys` in order, the symbol keys, the prototype. `ALLOWED_DIFFERENCES` stays empty.
  - Types: `{}`; required and optional mix; all optional; readonly; nested unnamed and named; interface with `extends`;
    a large object (40+ properties); the same large unnamed object twice; an object in an array, a tuple and a record;
    names `a-b`, `1`, `toString`, `constructor`, `__proto__`; a method; a call signature with properties; a `symbol`
    property first, in the middle and last; a property named by a unique symbol; an optional `never`; an object holding
    `[number, string?]` and `[number, ...string[]]`.
  - Index signatures: string, number, symbol and template keys; readonly; next to declared properties of the same and
    of another type; string plus number; string plus symbol; records in records, a record in an array and an array in a
    record (shrink), a named record reached at two levels; a template whose keys collide
    (`` `id-${number}` `` with `minNumber` / `maxNumber` 0 and 2) alone and next to a declared name that matches it; `key0`
    next to a string signature and `0` next to a number one (the declared value stays, also for an absent optional
    `key0?`); an index next to a
    method.
  - Options: `optionalProbability` 0 and 1; a table by name, with an unknown name; `nonDataTypes`;
    `maxRandomItemsLength` 0 and 3; `arrayLength` (a record ignores it); an object in a tuple slot with its own bag.
- **JS, dispatch**: a probability out of range (global, by name, in a tuple slot bag) throws the walker's error for a
  required and for an optional property, and an unknown name does not throw.
- **Oracle**: every mocked type above that is plain data validates, the declared-name collisions included.
- **Strict typed output** (devtools `compile-cli-ts`): mock sites for an optional property, a readonly optional one, a
  readonly index, a mixed object, symbol / number / template keys, quoted names, a method, a method next to an index.
- **scriptc key order**: one native case, an integer-like template or number key next to declared keys. Compare it with
  Node's as a set of keys and values, not as a list, with a comment naming the limit.
- **scriptc suites**: the objects group in the plain list if it compiles. Existing pins not raised. A new strict pin
  only for the mixed object (bug 11), and symbol or unequal double signatures left out with their code (SC2006).
- **Existing suites, unchanged**: every mocking suite (`mockSeed`, `mockHook`, `symbolIndexKeys`,
  `mockNestedCollections`), the validation suites' mock passes, the fuzz lanes.

## Docs

Docs: none, because nothing a user sees changes. Part 10 rewrites the mocking page.

## Fuzzing

No new lane. Part 1's fuzz fixture mocks random types through a real `createMockDataFn<T>()` site and compares each one
that has a generated function with the walker. This part:

- moves its shapes (a plain object, one with optional properties, a record, an object with an index signature) to "has a
  generated function" in the smoke test;
- raises the floor of the `nondata` lane to just under the measured share;
- adds nothing to the allowed differences.

## Out of scope

- Unions and intersections as property values: part 4.
- Circular objects, `maxMockRecursion`, the decay of optional probability: part 5.
- User classes and other class kinds (they can reuse the object arm; statics exist only there), optional function
  properties, `object`: part 6.
- Formatted index keys: 7a. Object formats and key bounds: 7d. `patternProperties`, `propertyNames`: 7e.
- Hooks on properties, presence and index lengths: part 8. `invalid: true`: part 9.
- The final place of the range check, deleting the dispatch condition: part 10.
- Static class members and buffer members: part 6. Minimum and maximum key counts: 7d.

## Limits

- An object that reaches a kind not generated yet still runs the walker, whole.
- A strict scriptc build refuses any code holding a value of an optional or rest tuple type, so also an object holding
  one (scriptc bug 13, part 2). A normal scriptc build and every other output mode generate and run it.
- On scriptc, an integer-like index key comes after the declared keys (`n,1,b,a`, Node gives `1,n,b,a`), with the keyed
  write and with the merge. Values and draws are the same ("Nothing reads the built object to decide a draw").
- Under strict scriptc, a mixed index signature object is on the dynamic tier (bug 11). A symbol index signature and
  two signatures with different values do not compile there at all, whatever mion prints.

## Done when

- Every object of generated children (parts 1 and 2 kinds, no format, not circular) runs a generated, typed function,
  both call shapes, with the walker's values, keys and key order for the same seed and options.
- Every other type still mocks through the walker, with no new diagnostic, throw or value change.
- The entries' TS output holds no `any` / `unknown` and type-checks under the strictest tsconfig.
- `checkSameValues` finds no difference, fixed and random types, and the smoke test and the raised floor pass.
- The probability lookup exists once: the walker calls the helper.
- Every member goes through the shared step with its member node, and nothing prints the literal parameter `c`.
- The grid, the key row test, the helper test, the parity group and every existing test pass. scriptc pins as
  described in Tests.
- No seeded output changed.
- The simplify-comments pass ran on every touched source file, committed on its own. No page or example was touched,
  so there was no simplify-docs pass.

## Owner questions

None of its own. The absent optional's key and the `__proto__` prototype are decided (Context). Where the 0..1 check
lives once the walker is gone is asked in part 10's todo; recommended there and here: the shared probability helper, so
only an optional property that uses a wrong value throws.
