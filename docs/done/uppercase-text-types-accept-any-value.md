---
type: fix
spec: guidelines
size: complex
final-size: complex
status: done
created: 2026-12-26
---

# `Uppercase<string>` and two joined templates accept any value

## Size

`complex`: the compiler learns to read these types as text, which is small, but the JSON of some of them changes, and
that is a breaking change.

Final size: `complex`, as sized.

## Order

Part of the one breaking release (owner, 2026-12-31: break things only once, and change the JSON format only once).
Build it before that release.

## Intent

`Uppercase<string>` is a text. mion takes it for `unknown`, so a validator of it accepts everything, and the build says
nothing.

Reproduced with `mion compile` on 2026-12-26, no diagnostic, exit 0:

```ts
createValidateFn<Uppercase<string>>()(5);                                  // true, should be false
createJsonParseFn<{code: Uppercase<string>}>()('{"code":5}');              // {code: 5}, should throw
createValidateFn<`${string}@${string}` & `a${string}`>()(5);               // true, should be false
```

| type                                                                                         | `5`, `null`, `{}` | wrong case |
| -------------------------------------------------------------------------------------------- | ----------------- | ---------- |
| `Uppercase<string>`, `Lowercase<string>`, `Capitalize<string>`, `Uncapitalize<string>`       | accepted          | accepted   |
| two joined: `` `${string}@${string}` & `a${string}` ``, `Uppercase<string> & Lowercase<string>` | accepted       | accepted   |
| `` Uppercase<string> & `A${string}` ``                                                       | accepted          | accepted   |
| `` `x-${Uppercase<string>}` ``                                                               | refused           | accepted   |
| `` Uppercase<`a${string}`> ``                                                                | refused           | `'ab'` refused, `'Ab'` accepted |

The other functions follow: the JSON schema of the property is `{}`, and a mock of `Uppercase<string>` can give a
number, `false` or `null`.

## Context

- **Cause.** The compiler has no kind for the four case types over an open text, so they fall to `unknown`.
  `Uppercase<'foo'>` is a plain literal and works. Two templates in one intersection: a node holds one pattern, none is
  kept, and the result is `unknown` too.
- A comment in the validation suites leaves these types out on purpose: it calls "any uppercase string" a rule about
  the value, not a type check. That explains the case not being checked. It does not explain accepting `5`.
- mion has formats for the case (`TF.Uppercase`, `TF.Lowercase`, `TF.Capitalize`). They change it with a transform;
  a validator of them accepts a text in the wrong case too.
- **The JSON changes for some types.** `unknown` and text do not take the same place in a union, and compact JSON
  writes an object with an `unknown` property as an object, not a list. Both reproduced:

| type                                             | JSON today                      | as plain text                |
| ------------------------------------------------ | ------------------------------- | ---------------------------- |
| `Uppercase<string> \| Date`, value `'AB'`        | `[1,"AB"]`                      | `[0,"AB"]`                   |
| `{c: Uppercase<string>; d: Date}`, compact       | `{"c":"AB","d":"1970-…"}`       | `["AB","1970-…"]`            |

- A branded template literal keeps its text base already: that fix changed the same place.
- 175 of 200 mocks of `Uppercase<string>` are not text (2026-12-30).
- Owner, 2026-12-31: **option a** below, check only that the value is a text. The case can come later. The JSON change
  is accepted, in the breaking release.

## Direction

| option                                                                             | for                                         | against                                                                 |
| ---------------------------------------------------------------------------------- | ------------------------------------------- | ----------------------------------------------------------------------- |
| a. Read them as plain text: a value that is not a text is refused                  | the minimum, cures `5` in every function    | a wrong case and a wrong pattern still pass; the JSON changes above     |
| b. a, and check the case too                                                       | the validator says what TypeScript says     | larger: validate, errors, mocks and the JSON schema each need the rule  |
| c. For joined templates, check every pattern                                       | same, for templates                         | a node must hold several patterns: its own design                       |
| d. Keep the behaviour and add a build diagnostic                                   | no JSON change                              | the validator still accepts everything                                  |

Decided: **a**, for the four case types and for intersections made only of templates and case types.

**Later, not here: b.** A value is uppercase when `v === v.toUpperCase()`; the other three follow the same idea,
on the whole text or the first letter. The rule could reuse what the case formats have, without their transform.

- The type id of these types changes (today they share the one of `unknown`), so the disk cache version goes up: main's
  value + 1 at merge time.
- The node and the type id classify an intersection separately. Both must change together, or one id holds two nodes.
- `Uppercase<string> & {__brand: 'x'}` stops the build today. Once the case types are read as text it can keep its
  base, like `string & {__brand: 'x'}`. Decide it in the same change.
- The implementer plans the details.

## Limits

- `'ab'` still passes `Uppercase<string>`, and two joined templates check that the value is a text, not the patterns.
- One template beside case types keeps its pattern: `` Uppercase<string> & `A${string}` `` refuses `'zz'`.
- Two text key rules in one object: only the first written is used. With `[k: Uppercase<string>]: number` before
  `[k: string]: number | string`, the right value `{ab: 'x'}` is refused. It is as with two branded string keys.
- scriptc holds `Uppercase<string>` as an untyped value: a mock or a decoder of `Map<Uppercase<string>, T>` throws in a
  native program (`case-type-untyped` in `scriptc_workarounds.json`).
- `` `x-${Uppercase<string>}` `` still takes any case after `x-`, and `` Uppercase<`a${string}`> `` after the `A`.

## Docs

The page on string formats, existing section on the text formats: one line that `Uppercase<string>` is checked as a
text only, and that `TF.Uppercase` changes the case without checking it.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this
change touched, review its report against the code, and commit it as its own commit.

## Done when

- No row of the first table accepts `5`, `null` or `{}`, through both call shapes (`getRunTypeId<T>()` and
  `getRunTypeId(value)`), alone, in a property, in an array and in a union.
- The JSON schema says `string`, and every mock is a text that validates.
- The release notes name the JSON change.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.

## Plan: one PR for the text types (approved 2027-01-01)

Built together with "A branded template is lost inside another type": same functions, one id change.

1. First commit: main's ids of every type that must not move (`resolver/kept_ids_test.go`).
2. `TextBase` is the text base of an intersection, for the id and the node: one template is kept, any other mix of
   templates and case types is `string`. `Uppercase<string> & {__brand: 'x'}` keeps its text base.
3. The four case types over an open text are `string`.
4. `Readable`, at the entry of both walks, gives the type mion reads another one as: a template without the brands of its
   placeholders, built by TypeScript itself, and the source of a mapped type over a branded primitive.
5. Two templates: no pattern is kept. The one kept would follow the written order, so equal types would get two ids.

## JSON that changed

| type | before | after |
| --- | --- | --- |
| `Uppercase<string> \| Date`, `'AB'` and a date | `[1,"AB"]`, `[0,"1970…"]` | `[0,"AB"]`, `[1,"1970…"]` |
| two joined templates `\| Date` | same change | same change |
| `{c: Uppercase<string>; d: Date}`, compact | `{"c":"AB","d":"1970…"}` | `["AB","1970…"]` |
| `{c?: Uppercase<string>; d: Date}`, compact, no `c` | `{"d":"1970…"}` | `[0,"1970…"]` |
| `Uppercase<string> \| {at: Date}`, `'AB'` and an object | each with a member index | `"AB"`, `{"at":"1970…"}` |
| `Partial<Id> \| Date`, a date | `"1970…"` | `[1,"1970…"]` |
