---
type: fix
spec: guidelines
status: done
created: 2026-12-04
---

# bigint on the wire: decoders accept only the digit string

## Intent

Encoders always write a `bigint` as a decimal string (`123n` → `"123"`). Decoders accept that string, and also a
JSON number that is a whole number:

```go
// ts-go-runtypes/pkg/cachegen/typefunctions/bigint_wire.go:42
v = typeof v === 'string' ? (reBigWire.test(v) ? BigInt(v) : v) : Number.isInteger(v) ? BigInt(v) : v
```

A JSON number above 2^53 has already lost digits by the time `JSON.parse` returns it (`9007199254740993` reads as
`9007199254740992`), so the decoder turns a wrong value into a bigint without any error. mion is also getting
ready for native builds (scriptc), where a wire slot must have one type: a `string | number` slot is not one
typed form. This change does not depend on scriptc.

Decision (user): a bigint travels only as a string, in every build. Decoders stop accepting a JSON number for a
bigint; it is left in place for validate to refuse, like any other bad value.

## Where the code is today (main, verified)

- `ts-go-runtypes/pkg/cachegen/typefunctions/bigint_wire.go`: `bigintRestoreCode` (:38-43) with the
  `Number.isInteger(v) ? BigInt(v)` branch and the comment "a whole number (the one lenient spelling parse
  promises)" (:39). `bigintWireRegexVar` (:29-36) and `IsDecimalInteger` (:7-24) stay.
- Callers: every decoder of a bigint (mutate, clone, compact restore; union members; bigint literal types; number
  formats on bigint, `formats/numeric/numberformat.go`). Search for `bigintRestoreCode`.
- "parse promises": find what promises a lenient whole number (a docs line, a `parse` helper, a test) and
  align it.
- Tests that may pin the lenient branch: `packages/run-types/test/features/jsonDecodeBadContent.test.ts`,
  `packages/run-types/test/suites/format-validation/NumberFormat.ts`,
  `packages/run-types/test/fuzz/security/attackDictionary.ts:161-168` (bigint attacks: `12x`, `1.5`, `1e3`,
  `bigint.number-fraction`); add `bigint.whole-number` (e.g. `5`) and `bigint.unsafe-number` (`2 ** 53 + 1`)
  expecting a refusal.
- Client fallback `packages/rpc-client/src/lib/serializer.ts:100-105` (`wireFormReplacer`) already writes strings.
- Disk cache: `ts-go-runtypes/pkg/cachegen/diskcache/format.go:44` `FormatVersion`.

## Direction

- Drop the number branch from `bigintRestoreCode`: a non-string is left untouched, validate refuses it.
- Bump the disk cache format.
- Breaking for a client that sends bigints as JSON numbers: mark it in the commit and changelog.
- The implementer plans the details.

## Tests

- Go: the restore code for a bigint, a bigint in an object, in a union, a bigint literal, a bigint number format.
- JS: decoding `5` for a `bigint` now fails validation in every strategy; decoding `"5"` still works; the fuzz
  attacks above.

## Docs

`container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, existing section "What the JSON Looks
Like": a bigint is a string of digits, and only that is read back. If no page states the lenient number form,
say so in the PR and add the one sentence there.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- No decoder turns a JSON number into a bigint; a number in a bigint slot fails validation.
- Fuzz attacks for whole and unsafe numbers refused.
- Marked breaking. `pnpm test`, `pnpm run lint` green.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.

## Plan: string-only bigint decode (approved 2026-12-04)

- `bigintRestoreCode` emits `v = typeof v === 'string' && reBigWire.test(v) ? BigInt(v) : v`. One helper feeds
  every bigint decoder (mutate, clone, compact, union members, bigint literals, bigint formats).
- `Number.isInteger` was a decoder guard only for bigint: drop it from the accepted guards in the Go test helper
  (`must_validate_json_test.go`), the JS GC-GUARD oracle, `reflection/must_validate_json.go` and
  `typefunctions/AGENTS.md`.
- Comments and test headers that promised the whole-number form are aligned.
- Disk cache `FormatVersion` 25 → 26 (`packages/devtools/test/cache-disk.test.ts` pins it). Breaking: `fix(run-types)!` commit with a `BREAKING CHANGE:` footer
  (CHANGELOG.md is generated from commits).
- Tests: Go pins the restore code per family and shape; JS refuses `5` and `2 ** 53 + 1` in every strategy, still
  restores `"5"`; fuzz dictionary gains `bigint.whole-number` and `bigint.unsafe-number`, and the wrong-type
  matrix now expects a number in a bigint slot to be refused.
- Docs: one sentence in "What the JSON Looks Like" (`04.json-round-trip.md`); no page stated the number form.
