---
type: fix
spec: full-plan
size: medium
final-size: medium
status: done
created: 2026-12-27
---

# Literals the build prints wrong for JavaScript

## Size

`medium`: five small fixes in the Go printers, one check cut down, one disk cache bump. No new flag, layer or abstraction.

## Problem

```ts
createMockDataFn<'\x07'>()();   // "a", should be a bell character
createMockDataFn<1e999>()();    // undefined, should be Infinity
createValidateFn<1e999>();      // calling it throws: Inf is not defined
```

1. **Enum index type.** `--emit-mode ts --module-mode allModules` writes
   `c('KHkT1Ni').indexType = {'family':'A','id':'_enumIdx_number','kind':6}`. `family` is internal and `RunType` does not
   declare it: TS2353. An index type is the only node written inline, through a JSON round trip that keeps every Go field
   (`derefExpr` and `relRef` in `pkg/cachegen/runtype/module.go`).
2. **Text.** `quoteJS` in the same file uses Go's `strconv.Quote`. JavaScript reads its `\a` as `a` and its `\U000e0067` as
   `U000e0067`.
3. **Number.** `jsLiteralFromAny` in `pkg/cachegen/typefunctions/validate.go` prints Go's `+Inf`. `writeJSLiteral` in
   `module.go` falls back to `json.Marshal`, which refuses it, so the graph holds `undefined`.
4. **Half a character.** Go holds `'\ud800'` as the bytes `ed a0 80`. `jsquote.quote`, which every generated function uses,
   writes three U+FFFD, and `quoteJS` writes `\xed\xa0\x80`: `createValidateFn<'\ud800'>()` refuses its own value.
   `escapeRegex` in `typefunctions/validate.go` loses it the same way in the validator of a template text.
5. **Replace rule.** `readReplaceParam` in `typefunctions/formats/transform.go` uses `strconv.Quote` too:
   `searchValue: '\x07'` replaces the letter `a`.

## Plan

One commit each, each test seen failing first.

1. `module.go`: one helper for the inline node, used by `derefExpr` and `relRef`, that leaves `family` out.
   `compile-cli-ts.test.ts`: the enum mock sites run in the three module modes, and the note about them goes.
2. `jsquote.GoForm`, used by `quoteJS`: `strconv.Quote`'s form, unless the text has a bell, an unprintable character past
   U+FFFF or half a character. Such a text takes the form every generated function has.
3. `jsLiteralFromAny` and `writeJSLiteral`: an infinite number is `1e999` or `-1e999`, the spelling
   `schemadoc.FormatNumberLiteral` already has. Every other number keeps its line of code.
4. `jsquote.quote` and `escapeRegex` write `\ud800` for half a character. One byte search finds it
   (`jsquote.HalfCharacter`), so every other text runs today's code.
5. `readReplaceParam` uses `jsquote.GoForm`.
6. `mock.go`: the check that kept these literals on the walker shrinks to NaN (`holdsNaN`). The literals join the cases
   compared with the walker, as a literal, an enum value and a template text.
7. Disk cache 53: a stored validator of an infinite number holds `+Inf`.

## Nothing else moves

- Committed Go test over every code point and mixed texts: `jsquote.GoForm` and `quoteJS` keep `strconv.Quote`'s form,
  except for the texts above. `jsquote.quote` and `escapeRegex` were compared with their old code the same way, once.
- No new code in a generated function, only the text of these literals. A benchmark of the three functions on ordinary
  texts differs by less than 10 nanoseconds per text.
- The committed suites compiled with the binary of `main` and with this one, three module modes: the only lines that differ
  are the enum index types and the literals above.
- The seeded walker comparison and the "same behaviour as the base" job.

## Limits

- `-1e999` as an enum value is still wrong: only a plain literal is read from an enum's source.
- JSON cannot hold an infinite number: `createJsonEncoderFn<1e999>()` writes `null`, it decodes to `null`, and the JSON
  Schema says `{"const": null}`.
- `mion convert` writes a bell inside a template text as the raw byte. The value is right.
- A raw type dump of an infinite number probably fails, since Go's JSON writer refuses it. Read, not run: no build uses it.
- Other printers still get such a text or an infinite number wrong: format params (a date-time `splitChar`, credit card
  `separators`, character and value lists, an infinite bound), the JSON Schema pattern and the printed TypeScript type of a
  template text. Another todo has them.
- `mion convert` still writes `'\ud800'` as three U+FFFD: it reads and prints the source text, no code of this change.
- `enum Bad {A = 0 / 0}` is NaN: its validator refuses NaN, the type graph holds `undefined`, and its mock stays on the
  walker. A typed function of it stops `--emit-mode ts` with an internal error that asks for an issue.

## Done when

- The examples above give a bell character, `Infinity`, and a validator that accepts only `Infinity`.
- Those literals have generated mocks, equal to the walker's.
- An enum mock passes strict TypeScript in the three module modes.
