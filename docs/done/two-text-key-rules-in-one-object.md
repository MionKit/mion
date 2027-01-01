---
type: fix
spec: guidelines
size: complex
final-size: complex
status: ready
created: 2027-01-01
---

# Of two text key rules in one object, only the first is used

## Size

`complex`: a new build error in one place. Breaking for the types it names.
Final: complex. One new error, and one rank for `patternProperties` keys.

## Order

Part of the one breaking release, after `uppercase-text-types-accept-any-value`. That work makes the first example
build, with a wrong check, so this must ship with it.

## Intent

What mion cannot honour is a build error, never a wrong check (owner, 2026-12-31).

## Context

Found while planning the text types work, 2027-01-01:

```ts
type T = {[k: Uppercase<string>]: number; [k: string]: number | string};
createValidateFn<T>()({ab: 'x'}); // false, should be true: only upper case keys need a number
type S = {[k: string]: number | string; [k: Uppercase<string>]: number};
createValidateFn<S>()({AB: 'x'}); // true, should be false
```

- Two branded string keys (`string & {__brand: 'x'}`) in one object have this bug today.
- mion reads each of these keys as plain text, and no key reaches the second rule (`orderIndexSignatures` in
  `typefunctions/kinds.go`).
- `T` and `S` have the same id, so they share one function: with both in one program, the one read first decides for
  both. The error must fire for both orders.
- Its mocks fail, and its typed output has the same key twice.

## Direction

A build error when an object has two or more key rules that mion reads as plain text and whose values differ. Rules with
the same value type are one rule. Template keys and format keys that are checked stay as they are. The implementer
plans the details.

## Docs

The generated diagnostics page.

## Done when

- The example and the branded one are a build error that names both keys, through both call shapes.
- `{[k: string]: A; [k: number]: B}` and template keys beside a text key build as today.
- The release notes name the new error.
- The simplify-comments pass ran on every touched source file, as its own commit.

## As built

Where it differs from the plan below:

- The id of a refused object holds the written keys, so two such objects never share one and each error names its own
  keys. Two rules with one value keep their id.
- An id changes for one more kind of type, which still builds: two text rules where a function in a value is dropped, as in
  `{[k: Uppercase<string>]: () => void; [k: string]: (() => void) | number}`.
- The plan says ids and JSON text stay the same. They do, apart from the two lines above.
- A function registered for a template key's format answers for the key, as for a plain key: a wrong answer is left out.
- A mock takes up to 2000 texts, not 100: a UUID that starts with `a` fits 1 in 16. Still thrown though a value exists:
  a narrow format whose text the template's free part almost never forms, as in `` `a${string}` & TF.Email `` or
  `` `192.168.${string}` & TF.IPv4 ``.
- `mion convert` keeps two rules with one value, as today: its text has the key twice and its builders give another id.
- A branded text key beside a field of another type prints a type TypeScript accepts.
- A type argument no function reads (`interface Tagged<Of> {name: string}`) is not reported.

## Plan: record keys (approved 2027-01-01)

Shared with `leftovers-of-checked-record-keys`, built in one PR.

Every "today" below was run on `main` (964aa0a, fresh binary) unless it says "from the code".

### 1. Goal
The type decides what a record key may hold, and every function follows it. Where mion cannot, the build stops.
Done when = the lists of both todos: the two examples are a build error naming both keys, in both call shapes; the three rows give their "right" column; nothing else moves; release notes name the error.

### 2. Size
- Two text rules: `medium` -> **`complex`** (sizes.md: a new diagnostic and a breaking change).
- Leftovers: `medium` -> **`complex`** (parse starts to accept keys it refused: a behaviour change). Still three small fixes.

### 3. Change, in build order
Rebase on the enum values change first: I use its `isUnread` walk rule.

1. **The build error** `data-key-rules-conflict` (`LevelDevError`, `ScopeGraph`, like the object join one).
   - `typefunctions`: one helper that says which index signatures of an object mion reads by the same key check.
   - `resolver/key_rules.go`: same shape as `joined_objects.go`, one finding per object, called from `siteFormatDiagnostics`.
   - `runtype/serialize.go`: an index signature keeps its written key and value as text, only when the object has 2 or more. The node alone cannot name `Uppercase<string>`: it reads as `string`.
   - Message: ``Keys `Uppercase<string>` and `string` are both read as any text, but their values differ: `number` and `string | number`. mion cannot tell which one a key asks for. Give both the same value, or write a template or a format as the key.``
2. **Same value under two rules = one rule, in the typed output too.** Today `emitMode: 'ts'` writes `{[key: string]: number; [key: string]: number}`, which TypeScript refuses (duplicate index signature). The data and wire printers print a repeated key once. `convert` keeps both: the id needs them.
3. **Leftovers row 1**: a `patternProperties` entry gets its own rank, before every own key, in `orderIndexSignatures`. The `splitsPatterns` branch of parse goes away. Less code than today.
4. **Row 2**: `recordKeyText` and `typeprint.PlainStringIndex` both ask "no brand on the key" as they ask "no format".
5. **Row 3**: `mockIndexText` draws a template and checks the format too.
6. Cache version, docs page, spec moves.

### The pairs of key rules
"text" = `string`, `Uppercase<string>` and the other three, a branded string, two joined templates, a format mion does not know, a format that asks nothing. Run: 16 key types, all ordered pairs, both written orders, 480 types.

What TypeScript does with a key that fits both (run with tsc): **it asks for both**. Reading the key gives both value types joined; with `number` and `string` that is `never`. A literal key never fits a branded string or number key, only a value of that brand does.
- One object, one class, or an interface that extends another: TypeScript refuses it when a rule's value does not fit a wider rule's value (TS2413). So the narrower rule is enough there.
- `Record<A, X> & Record<B, Y>`: no such check, both are asked.
- The same key type twice: an intersection joins the values, an interface that extends replaces the value. One rule reaches mion.

| pair (both orders) | today | after |
| --- | --- | --- |
| text + text, same value | right in JS, doubled key in typed output | right, one key printed |
| text + text, other value | the first written is used, the second never asked; both orders share one id | **error** |
| number + branded number, other value | same bug | **error** (question 1) |
| `id-${string}` + the same one branded, or `id-${Uppercase<string>}`: one and the same pattern, other value | same bug | **error** (question 1) |
| text + number | the number rule for number keys, text for the rest | same |
| text + format | the format rule where the key fits, text for the rest | same |
| text + template, with or without a format | the template rule where it fits, text for the rest | same |
| number + format, number + `TF.Int8`, number + template | the narrower one where it fits | same |
| format + other format (`TF.Email` + `TF.UUIDv4`) | right when no key fits both; else the first written (finding A) | same |
| template + other template | same as the row above (finding A) | same |
| template + format | the template first, then the format | same |
| template + the same template with a format | first written where both fit (finding A) | same |
| symbol + any | symbol keys are never read | same |
| enum or literal key + any | a property: its own type is used, no key rule asked | same |
| symbol + branded symbol | never read | same, no error |

Why these build: each key check is real, and for every type TypeScript itself accepts as one object the narrower rule already holds the wider one (except finding A).

- **"Same value"** = the same type id. `number` and `1 | number` are the same. `readonly` on the key does not count.
- **The key check of the kept rule**: what both had. Text: none. Number: the number test. Template: its pattern.
- **A rule whose value no function reads** (a method) is dropped first, so it never conflicts.
- **Where it shows**: at the call, once per object type, whatever function the call makes, in `getRunTypeId<T>()`, `getRunTypeId(value)`, the `createX` forms and `RT.intersection(RT.record(..), RT.record(..))`. Nested: with the member's name before it, as the join error.
- **Where not**: in a method, in a brand, under a symbol key, in a type argument nothing reads.
- Limit: two such objects that differ only in the kind of text key share an id, so the message can name the key of the one read first. Both are refused.

### Row 1: `patternProperties` beside the record's own key
Type A: ``FormattedObject<Record<`id-${string}`, number>, {patternProperties: {'^x-': string}}>``, value `{'id-1': 1, 'x-1': 'a'}`.
Type B: ``Record<`id-${string}`, Date>`` with `'9$': string`, key `id-9` fits both.

| function | A today | B today | after |
| --- | --- | --- | --- |
| validate, errors, both with `checkUnknowns` | accept | the pattern decides | same |
| parse: clone, mutate, compact, and `createParseFn` | **throw** `expected never at $` | **throw** | accept, the pattern decides |
| JSON encode clone, compact | right | **throws** `toISOString is not a function` on a valid value | right |
| JSON encode mutate | right | right | same |
| JSON decode, three strategies | right | **gives a Date** where the type says text | right |
| remove unknown keys | right | **throws** on a valid value | right |
| format transform (from the code) | right | reads the wrong rule | right |
| mocks | valid, 300 of 300 | valid, 300 of 300 | same draws |
| JSON schema (from the code) | the pattern takes the key | same | same |

Same cause, found in the same lines: a number key and a plain text key.
```ts
type D = TF.FormattedObject<Record<string, number>, {patternProperties: {'^x-': string}}>;
validate({'x-1': 'a'}); // true
parse({'x-1': 'a'});    // throws: expected number at $.x-1
```
Removing the branch fixes all of them; keeping it for these two needs extra code (question 2).

### Row 2: `mion convert` and a brand on a key
Ids compared after type -> builders -> type:

| key | today | after |
| --- | --- | --- |
| branded string, `Uppercase<string>` with a brand | **other id** | same id |
| the same beside properties, or `readonly` | **other id** | same id |
| builder form `RT.record(getRunType<string & Brand>(), v)` to type | **brand lost** (from the code) | same id |
| branded number, symbol, template, `TF.Email`, `TF.Int8` | same id | same |
| union of two branded strings, or `string` and a branded one | same id | same |
| a literal with a brand (`'a' & Brand`) | same id: TypeScript itself makes it `{}` | same |
| a template with a format | refused with a message | same, not ours |

`api-types` prints through the same function, so its copy of a library type keeps the brand as well.

### Row 3: mocks of a template key with a format
How: take one text, check it against the template and the format, up to 100 tries. A text comes from the template, its free part drawn by the format itself with its length limits less the fixed text, then rewritten as the format does; every other try takes the format's own draw.

| key: template and | mock |
| --- | --- |
| length limits, allowed or refused characters | valid, drawn to fit |
| `lowercase`, `trim` and the like, fixed text already in that form | valid |
| `` `${string}@mion.io` `` and `TF.Email`, `` `${string}-${string}` `` and `TF.UUIDv4` | valid |
| allowed values or pattern samples where one fits the template | valid |
| `id-` and `TF.UUIDv4`, `ID-` and `lowercase`, a `maxLength` shorter than the fixed text | throws: nothing fits both |
| a pattern with no sample that fits the template | throws, though a value may exist |

This table is what I expect; each row becomes a test of 2000 seeds, and I report any that differs.

**Stays for `template-joined-to-a-string-format`**: the value side: its mock (it can reuse this helper), both rules in the JSON schema, both in the `api-types` copy, the rewrite and its build error. Its line that the format of a record key is not checked is out of date; I correct it.

### Unchanged, and the proof
Seeded mocks change: **no**, except that row 3 types draw where they threw. JSON text: no change for a value that encodes today. Ids: none. Speed: a record without these shapes keeps its code byte for byte.
Proof: `output-compare` on main's own test files must say SAME apart from types with `patternProperties`, row 3 keys and the doubled keys; `behaviour-compare` may differ only on those.

### 4. Reuse and new
Reuse: `siteFormatDiagnostics` and its recorder, `isUnread` (the enum values change), `orderIndexSignatures`, `indexSignatureKeyGuard`, the format mockers.
New:
- diagnostic `data-key-rules-conflict`: none says this; `format-invalid-params` is about formats.
- `resolver/key_rules.go` and the "same key check" helper: nothing compares two rules today.
- one not-on-the-wire field on the index signature node for the two texts: the message cannot be written without it.
- one rank in `orderIndexSignatures`; one "print a key once" step; one fitted text draw for mocks.
No flag, no layer, no public API, no new kind walk (only `WalkGraph` callbacks that do not switch on kind).

### 5. History
- #995 added the key format check and let a pattern win over a *format* key only; it filed row 1. This gives the pattern one rank for all keys, so there is no case left to add.
- #996 made case types text and filed the first todo. 1ea0a49 kept the format of a converted key but not a plain brand: row 2.
- Open neighbours: `record-template-key-check-with-no-effect` (speed, not touched), the union member order plan (no shared lines that I see).

### 6. Risks
- Breaking: the new error, and parse accepting more. `!` commits, release note. Label `behaviour-change`, each group explained.
- Existing tests or fuzz types that hold a refused pair: the JS suite and the fuzz lanes show them; the generator stops drawing them.
- scriptc: fewer doubled keys in typed output can only help; the native suites of records run.
- Disk cache version: next free number at merge. The `cache-disk` pin moves with it.
- Conflicts with the enum values change in two resolver files: I rebase on it first.

### 7. Tests
- Go: `resolver/key_rules_test.go` (each pair and both orders, static, reflect, factory, builder; nested, method, brand, class, interface), a typed output case, `convert/roundtrip_test.go` by ids, mock emit rows.
- JS: `features/patternPropsCodecs.test.ts` and `recordKeyFormats.test.ts` grow (static and value shapes), plus 2000-seed mocks. Diagnostic examples run at root and nested by the existing gates. Each new test fails on `main`.

### 8. Docs
The generated diagnostics page. No other page: the collections page already says a pattern gives its type to every key it matches.

### 9. Fuzzing
No new lane: fixes. The existing round trip and behaviour lanes draw these keys.

### 10. Questions
1. Two number rules, or two templates with one and the same pattern, have the same bug as two text rules. Put them under the same error? **Recommended: yes**, one helper answers all three. The todo only names text.
2. Row 1 for number and plain text keys too, not only templates? **Recommended: yes**, same cause and less code.
3. A row 3 key nothing can fit: throw, or leave the key out (`{}` is a valid record)? **Recommended: throw**, as the other todo says for values, so the user learns of it.

### Found, not built (yours to place)
A. Two *different* checks that one key fits: the first written wins, and both orders share one id, so the type read first decides for both.
```ts
type T = {[k: `id-${string}`]: number | string; [k: `${string}-1`]: number};
createValidateFn<T>()({'id-1': 'x'}); // true; false with the two rules swapped. TypeScript: wrong
```
Same for two overlapping formats. A full answer asks every rule a key fits, in validate, errors and parse.
B. `Record<string, number> & Record<number, number | string>` accepts `{1: 'x'}`: only the narrower rule is asked, TypeScript asks for both. Only an intersection can write it. The same fix would cover it.

### 11. Finish
Gate, review-pr, both simplify passes (the docs pass only if a page or example is touched), `final-size` in both headers, `git mv` both specs to `docs/done/`, PR with `pre-publish-e2e` and `behaviour-change`.
