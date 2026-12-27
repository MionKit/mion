---
type: fix
spec: full-plan
size: medium
status: ready
created: 2026-12-27
---

# Literals the build prints wrong for JavaScript

## Size

`medium`: four one-place fixes in the Go printers, one check removed, one disk cache bump. No new flag, layer or abstraction.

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
4. **Half a character.** `'\ud800'` is held as the bytes `ed a0 80`. `quoteJS` in `module.go` writes `\xed\xa0\x80`, three
   characters. `jsquote.quote`, which every generated function uses, writes three U+FFFD: `createValidateFn<'\ud800'>()`
   refuses its own value.

## Plan

One commit each, each test seen failing first.

1. `module.go`: one helper for the inline node, used by `derefExpr` and `relRef`, that leaves `family` out.
   `compile-cli-ts.test.ts`: the enum mock sites run in the three module modes, and the note about them goes.
2. `module.go`, `quoteJS`: a bell becomes `\x07`, an unprintable character past U+FFFF becomes `\u{e0067}`. A text with
   neither takes today's path, so its bytes cannot change.
3. `jsLiteralFromAny` and `writeJSLiteral`: an infinite number is `1e999` or `-1e999`, the spelling
   `schemadoc.FormatNumberLiteral` already has. Every other number keeps its line of code.
4. Half a character becomes `\ud800`, in `quoteJS` and in `jsquote.quote`.
5. `mock.go`: `graphMisspells` goes. The dispatch tests that asked for the walker ask for a generated function, and compare
   it with the walker, as a literal, an enum value and a template text. The limits written about it go.
6. Disk cache 53: a stored validator of an infinite number holds `+Inf`, one of half a character holds U+FFFD.

## Nothing else moves

- Go test over every code point and mixed texts: the new `quoteJS` equals `strconv.Quote`'s form, except where that form
  holds `\a`, `\U` or half a character. `jsquote` the same, except for half a character.
- The committed suites compiled with the binary of `main` and with this one, three module modes: the only lines that differ
  are the enum index types and the literals above.
- The seeded walker comparison and the "same behaviour as the base" job.

## Out of scope, reported

The same causes in other functions, and what turned up beside them. Listed in the plan message, decided by the owner.

## Done when

- The examples above give a bell character, `Infinity`, and a validator that accepts only `Infinity`.
- Those literals have generated mocks, equal to the walker's.
- An enum mock passes strict TypeScript in the three module modes.
