---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-26
---

# A branded template literal type gets the functions of an object

## Size

`small`: one missing case, in the two places that must classify an intersection the same way, plus tests.

Final: as sized. One small shared function and one kind mapping, plus a cache version bump for the enum fix.

## Intent

`` `id-${string}` & {__brand: 'x'} `` is a string at run time, like `string & {__brand: 'x'}`. mion treats it as an
object with the methods of `String`, so every generated function is wrong for it. It should behave like the template
literal without the brand.

Reproduced end to end with `mion compile` on 2026-12-26:

```ts
type UserId = `id-${string}` & {readonly __brand: 'UserId'};
createValidateFn<UserId>()('id-1');
createJsonEncoderFn<UserId>()('id-1');
```

|                       | today                                             | right                              |
| --------------------- | ------------------------------------------------- | ---------------------------------- |
| validate `'id-1'`     | `false`                                           | `true`                             |
| validate `'zz'`       | `false`                                           | `false`                            |
| validation errors     | `expected: 'objectLiteral'` for a good value      | none                               |
| encode to JSON        | `{"0":"i","1":"d","2":"-","3":"1","length":4}`    | `"id-1"`                           |
| parse `"id-1"`        | throws "expected object, got string"              | `'id-1'`                           |
| JSON schema           | an object with `length` and `__brand`             | a string with its `pattern`        |

The build does report an error, but a misleading one: `data-only-types-non-data`, "`toString` (a function), `charAt` (a
function) … and 41 more", and `mion compile` exits 1. With `onlyDataTypes: false` nothing is reported for this type,
and the wrong functions ship in silence.

It happens for every spelling of the brand (required, optional, symbol key, two brands) and inside objects and arrays.

## Context

- The compiler turns every intersection into one simple node. A text, number, boolean, bigint or literal base is kept,
  and the brand becomes metadata that no function reads. Objects are merged into one object.
- **Cause.** The list of bases to keep has no template literal. So only the brand object is seen, the type is taken for
  an object, and its properties are read from the whole intersection: all of `String`'s members.
- The same classification exists twice: once for the node, once for the type id. Both must change together, or one id
  holds two different nodes.
- Owner, 2026-12-26: file it as its own small fix. "A bug fix found on the way is only the smallest fix for that bug."
  Anything more is described to the owner, not built.

### Which types this covers

| Type                                                     | Plain data at run time?                | This fix                                     |
| -------------------------------------------------------- | -------------------------------------- | -------------------------------------------- |
| `` `id-${string}` & {__brand: 'x'} ``                    | yes, a string                          | **supported**                                |
| `Uppercase<string> & {__brand: 'x'}`, `Lowercase`, …     | yes, but the rule itself is not checked | stays the build error                        |
| `string[] & {x: 1}`, `[string] & {x: 1}`                 | no: JSON cannot carry `x` on an array  | stays the build error                        |
| `Date & {x: 1}`, `Map<…> & {x: 1}`                       | no, same reason                        | stays the build error                        |

- `Uppercase<string>` is left out on purpose in this project: a comment in the validation suites calls it a rule about
  the value, not a type. The type alone accepts anything, even `5`. Keeping it as a base here would turn a validator
  that refuses everything into one that accepts everything, with no build error left.
- An array brand (`string[] & {__brand: 'Tags'}`) cannot be told from a real extra property. Supporting it is a new
  rule.

## Direction

- Add the template literal to the bases an intersection keeps, on both sides, when it is the only base. The brand goes
  to the metadata, as for `string`.
- Tried on a throwaway copy: every row of the first table gives the right value, the error is gone, the JSON schema is
  the template's plus the documented brand metadata, and both call shapes give one id.
- The type id of these types, and of every type holding one, changes, so an old disk cache entry is never found.
- The implementer plans the details.

Rejected:

- Dropping the brand before classifying: it gives the branded and the plain type one id, and loses the metadata the
  JSON schema and the source conversion print.
- A better error text instead of a fix: the type is plain data, and `string & {__brand: 'x'}` works.

What else could break:

- **A record keyed by the type**: `Record<UserId, number>` accepted any key, and its mock threw. It now refuses a key the
  pattern refuses.
- **JSON of this type changes** from the object above to the string. No wire rule changes: it becomes the format of
  every other template literal. No reader of the old JSON can exist that worked, since decoding never gave back the
  string.
- Code that silenced the build error with a `@mion-expect-error` comment now has an unused comment, which is reported.

## Tests

- Go, both call shapes (`getRunTypeId<T>()` and `getRunTypeId(value)`): the node is a template literal with the brand
  as metadata, the two shapes share one id, the order of two brands does not matter, and the id differs from the plain
  template's, as for `string`.
- JS suites: validate, validation errors, parse and mock in both call shapes, plus the JSON round trip (default and
  `compact`), unknown keys and JSON schema. For the type alone, in a property, in an array, as a record key, in a union with
  a literal,
  and with `${number}`. A good value, a wrong text and a number each.
- Typed output: the emitted data type is `` `id-${string}` ``, and it type-checks.
- Source conversion: the type survives a round trip.
- Template literal and string format: validate, errors and parse in both call shapes, alone, in a property and in a
  union, and the build error for bad format params.
- Branded enum: number, text and mixed members, both call shapes, in Go and in validate and parse.
- Still a build error: `Uppercase<string>` or `Lowercase<string>` with a brand, and `string[]`, `[string]`, `Date` or
  `Map` with an extra property.

## Limits

- `Uppercase`, `Lowercase`, `Capitalize` and `Uncapitalize` over `string`, with a brand, still stop the build. Without
  a brand they are still not checked. With `onlyDataTypes: false` the branded ones still get wrong functions, and so do
  the array and class rows.
- Two different templates in one intersection (`` `${string}@${string}` & `a${string}` ``) still accept any value, `5`
  included (reproduced). A node holds one pattern, so this needs its own design.
- A template literal joined to a string format, `` `id-${string}` & TF.String<{maxLength: 6}> ``: validate, errors and
  parse check both rules. The JSON schema shows only the format's rules, the mock can break one of the two,
  `mion convert` loses the template, and a format that rewrites the text (`trim`, `lowercase`) does not rewrite it. As
  for a plain string format, a record key is not checked against the format. The owner chose to stop there.
- In a scriptc build the brand stays in the source beside a template. A plain brand builds. Metadata holding a tuple does
  not: `` `id-${string}` & {unit?: ['kg']} `` gives SC2009, while `string & {unit?: ['kg']}` builds.
- A branded template inside another template is not checked: `` `x-${`id-${string}` & {__brand: 'x'}}` `` accepts `'x-zz'`.
- `` Partial<`id-${string}` & {__brand: 'x'}> `` is still taken for an object, with the build error.
- A branded enum member whose value the compiler cannot know, `enum E {A = 'abc'.length}`, is still taken for an object,
  with the build error.

## Docs

Docs: none, because no page says this type is unsupported, and the JSON schema page already describes branded types
this way.

## Done when

- The first table gives its "right" column, with no build error for the type.
- The types listed as "stays the build error" still give it.
- Both call shapes give one id. Every type that gets other functions gets another id, or the disk cache version goes up
  (branded enum).
- Every existing test passes.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: keep the template literal as a base (approved 2026-12-26)

1. `typeid.SoleTemplateLiteral` returns the template literal of an intersection when it is the only text pattern: beside a
   second template or `Uppercase<string>` it returns nothing, and the type stays as it was. One function, so the type id
   and the node cannot disagree.
2. Both collapse passes (`typeid/intersection_collapse.go`, `runtype/intersection_collapse.go`) take it when there is no
   literal or primitive base. The rest is the branch `string` already uses.
3. The template needs no disk cache version change. Checked for the type at the root, in a property, an array, a `Map` key
   and value, a record key, a union and a recursive type: each id moves, while the plain template and
   `string & {__brand}` keep theirs.
4. The strip of a scriptc build (`SplitMetadata`) stays as it is: a strict build of the type runs with the right answers.
5. A string format beside the template is checked too (approved by the owner, 2026-12-26). `formats.LookupForRunType`
   takes the string formats for a template node, and the errors function tests for a string first.
6. A branded enum, `E & {__brand: 'x'}`, compared a number member with its name: the validator took `'E.A'` and refused
   `0` (found while planning, approved by the owner, 2026-12-26). Both places that build a number literal now read it
   with `typeid.LiteralString`, as the id does. The id already held the value, so `E.B & Brand` and `1 & Brand` share
   one id and the first one built answered for the other. The id does not move, so this part bumps the disk cache
   version.
