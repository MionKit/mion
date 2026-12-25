---
type: fix
spec: full-plan
size: medium
final-size: complex
status: done
created: 2026-12-24
---

# Restores read an inherited name as data, and an email domain with no check ships a syntax error

## Size

`medium`: one area (the Go resolver's generated code), several small spots, no new option, layer or diagnostic.

Final: `complex`. The related bugs found while planning and building (a union's dropped key, an email part's transform, the
member a union picks) were fixed here too, on the coordinator's call.

## Problem

Two real bugs in the generated code on `main`, plus the spots that share the first one's cause.

**1. A restored object gets a built-in function as data.** JSON drops a key whose value is `undefined`. The clone and
compact restores then read the missing key off the parsed object, and a name every object inherits (`constructor`,
`toString`, `valueOf`, ...) answers with the built-in function:

```ts
type T = {constructor: any; a: number};
const wire = createJsonEncoderFn<T>()({constructor: undefined, a: 1}); // '{"a":1}'
createJsonDecoderFn<T>()(wire); // {constructor: Object, a: 1}, should be {constructor: undefined, a: 1}
```

Validation passes, since the key is now the object's own. The mutate restore and every parser are right.

**2. An email `domain` part with nothing to check ships code that does not load.** The public types allow it:

```ts
type Mail = TypeFormat<string, 'email', {domain: {transform: {lowercase: true}}}, never>;
createValidateFn<Mail>(); // the module holds `if (!()) return false;`: a syntax error, with no diagnostic
```

`{domain: {}}` and `{domain: {allowedValues: {val: []}}}` do the same.

## Context

- A build child of the work that will optimise the generated code: these fixes land first, so that work starts from
  right output. Asked for: one small PR, one `fix:` commit per bug with its own tests, and "look for the same pattern
  (any other format part or inherited key read) and fix it in the same PR". Output may change only in these spots.
- A missing `any` / `unknown` key comes back as an own key holding `undefined`: the rule the mutate restore and the
  parsers follow already. They test that the key is the object's own before reading it (the own-key read).
- A clone or compact restore builds a new object from the declared keys. Four bodies do it: the plain object, the
  merged object of a union, and the typed twins that native builds use. Compact sends an object with an `any` key as a
  keyed object, not as an array, so it runs the clone body.
- In an email check the local part already skips an empty condition. The domain part does not.
- Every type was run through each strategy next to a twin with an ordinary name (`zz`), so a difference is caused by
  the inherited name and nothing else.

Same cause, found while planning, each confirmed by running it:

- **Class instance rebuild.** A registered class with an optional `toString?: any` that the JSON lacks gets
  `Object.prototype.toString` as its own key, in all four strategies: the copy onto the instance tests
  `v.toString !== undefined`.
- **Removing unknown keys.** `{valueOf?: () => any; a: number}` given `{a: 1}` returns a copy with its own `valueOf`.
  Data members have the own-key test there, function members do not.
- **Typed `uniqueItems`** (native target) tests an optional member with `=== undefined`, so a missing inherited name is
  keyed as if present.
- **Compact, required member that may be `undefined`.** `{toString: string | undefined; a: number}` encodes
  `{toString: undefined, a: 1}` as `[0,1]`: the absent marker of an optional member. The reader takes a required slot
  as it is, so the restore gives `toString: 0` and the parser throws `expected union at $[0], got number`. With an
  ordinary name the wire is `[null,1]` and both work.

Related, found while planning, with ordinary names too:

- **A union loses a required `any` key.** `{k: 'a'; held: any} | {k: 'b'; b: number}` given `{k: 'a', held: undefined}`
  writes `{"k":"a"}`, and no restore put `held` back, so the decoded value failed validation. Mutate never wrote it
  back in a union; clone and compact did only when every member requires it.
- **A `transform` inside an email's `localPart` / `domain`** is accepted by the types and was never applied.
- **A key typed `any` in one member swallowed the other member's type.** `{held: any; a: string} | {held: Date; b: number}`
  given `{held: new Date(0), b: 1}` wrote the date as the `any` one, so it came back as text. A `bigint` threw. A nested
  object lost the keys only the second type declares.
- **The clone and compact parsers dropped the keys of a later member.** `{held: any; a: string} | {a: string; c?: number}`
  given `{"a":"x","c":1}` gave no `c`; the decoders and `validate` keep it.

## Blockers

- **The compact fix moves the wire.** Written today: `[0,1]`; after: `[null,1]`. Confirmed nothing can read today's
  form back: both readers fail on it. It also makes this name behave as every other, and the compact union already
  writes it that way. Rejected: teaching the readers to map the marker back for a required slot. That is four readers
  plus a wire type kept different for one name, against one rule dropped in the writer. A required slot whose type
  takes every marker (`number | boolean | null`) also goes from keyed to positional, as its ordinary twin.
- **A union member read through a local (typed bodies).** The local must take the own-key read, not the value built
  from it, or the function is stored before the test.
- **Only `any` / `unknown` keys take the own-key read in a restore.** Any other required type refuses the inherited
  function in validation, so guarding it would change output for no gain.
- **Cached output.** The disk cache is keyed by the binary, so a rebuilt resolver never serves the old code.

## Design

End state: one rule, a key the wire may lack is read only when it is the object's own. No new helper kind: the restore
bodies use the own-key read the parsers use.

1. Clone and compact restores: a required `any` / `unknown` key goes through the own-key read, in the plain object, the
   merged union object, and the typed twins of both.
2. Email: a domain part with no condition adds no check, in the validator and in the error list.
3. Optional inherited names: the class rebuild, the function members of the unknown-key copy, and the typed unique key
   use the own-key test. The class rebuild keeps its `undefined` test too, so an absent value keeps the class default.
   scriptc cannot make that test on an array element that may be `undefined`, so typed validators test `v[i]!`: listed
   with the other scriptc workarounds.
4. Compact writer: the own-key test and the absent marker apply to optional members only. A required member is written
   like any other, and the special case in the typed readers for "required slot holding a marker" has no user left: it
   is deleted.

5. Union restores: the dropped key comes back as an own `undefined` on the member that requires it. The tag names the
   member, and every member requiring it needs no test. With no tag, the key comes back when the wire fits no member
   without it: a value that does fit one is valid as it is, and is left alone. Two members that both lost a key: the
   first that fits takes the wire, as in the parser. The test costs what the types need:
   - the JSON kinds of the other member's required keys, when they tell the members apart;
   - else the value of each key, by its validator, or by its parser when that value may have lost a key too.

   Rejected: handing the whole value to the union's parser. A parser refuses or drops what fits no member, and a
   restore keeps it.

   The no-work shortcuts (an entry that is the identity, a member whose JSON is its value) no longer skip such a union.
   They count dropped keys alone: a `null` in an optional tuple item is still left as it is. Encoders do not change.
   Compact follows the same rule on its own wire, an array slot or an `[index, value]` pair included.
6. Email parts: the root transform runs first, then each half's own, on the check's split at the last `@`. A value with
   no `@` has no half to rewrite. A bad key in a half's `transform` is reported like one at the root.

7. A key several members declare is written as the first type that accepts the value and has a member accepting the whole
   object. With no such member, the first type accepting the value, as before. The index on the wire stays the type's
   place in the list, so old wires still read. The clone and compact restores pick a nested object the same way.
   The extra test is written only when an earlier type may take a later one's value.
8. An untagged union's parser starts from the first member that fits, then adds the keys only later fitting members
   declare. Mutate tests every member before it rewrites one, since a rewritten key fits no other. Members that a shared
   key tells apart, and a parser that refuses unknown keys, keep the plain first match.

   Rejected: the member declaring the most of the value's keys. A value may use keys of two members, so any single pick
   still loses one.

Each is its own `fix:` commit with its tests, the untagged unions and compact apart from the rest of 5.

## Tests

- Go pins: the restore bodies of `{constructor: any; a: number}` (clone, compact, typed clone, typed compact), and of a
  union whose members both require it, hold the own-key read; an ordinary name keeps the bare read.
- Go: the email format with `{domain: {}}`, a transform-only domain and an empty `allowedValues` list emits the same
  check as one with an empty local part, in both lanes. The whole function is rendered, so the tree check parses it.
- Go pins for the class rebuild, the shared function member, the typed unique key, and the compact writer.
- JS round trips: clone and compact give back `undefined` as an own key, plain and in a union; the compact
  `string | undefined` round trip and its parse; the class rebuild; the unknown-key copy.
- JS: the email params accept and refuse like an email with an empty local part, validator and error list, static and
  value-first forms.
- Go pins of each union restore shape. JS round trips of each one on clone, mutate and compact, compared key by key, plus
  the value-first form of a tagged, an array and a nested union.
- The email part transforms, printed, typed and run.
- Rules 7 and 8: Go pins per strategy, and JS round trips through encoder, decoder and parser. A later key that does not
  fit is still dropped by clone and compact, and a parser refusing unknown keys picks as before.
- `output-compare`: every changed file listed is explained in the PR.

## Docs

One line of the JSON round trip page: it said a dropped `any` key always comes back `null` with `compact`, which is true
only of an object in a union.

## Fuzzing

One row in the transform idempotence fuzz, for the email parts. The wire and generated-code fuzz suites cover the rest.

## Limits

- A required `any` key that every object member of a compact union shares, or that has only one object member to live in,
  comes back as `null`, not `undefined`: its slot is positional. The JSON round trip page says so.
- An untagged value that fits a member with the key and one without comes back without it: the wire is the same for both.
- A value that fits two types of a shared key, with a member accepting it for each, is written as the first: keys only the
  second type declares are lost.
- A parser may write back a dropped `any` key a decoder leaves out: the parser starts from the member requiring it.
- In a native binary, a JSON value typed as a union takes the first member that fits, and a missing `any` field fits, so
  such a value lists the key there. scriptc does that on a plain `JSON.parse` too.

## Done when

- The round trips above give back what went in, and every email params object the types allow emits code that parses.
- Go and JS suites, lint and format are green; CI is green with the `pre-publish-e2e` label.
- The PR explains each `output-compare` difference.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
