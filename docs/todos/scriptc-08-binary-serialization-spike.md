---
type: feature
spec: guidelines
status: blocked
created: 2026-12-02
---

# Optional: try binary serialization again, for native (scriptc) builds only

> ⚠️ **Optional, and last in line.** It starts with a short test, then a go or no-go with the user. Nothing is built
> before that answer. Do it only after a mion server already runs as a scriptc binary.

**Blocked until** a mion server runs as a scriptc binary (the platform adapter work is merged).

## Intent

run-types used to generate binary serializers: `createBinaryEncoderFn`, `createBinarySizerFn` and
`createBinaryDecoderFn`, built on `DataView`, `Uint8Array` and `Buffer`, using the integer sizes of the number
formats (int8, int16, int32 and so on). They were removed on 2026-09-24 because, after a lot of testing:

- they were 2 to 4.5 times slower than every JSON strategy, since nothing in JS beats the engine's native
  `JSON.parse` / `JSON.stringify`,
- compact JSON already saves most of the wire size,
- nothing in mion used them.

A native build changes the ground. There is no JIT, generated code is compiled ahead of time with real types, and
scriptc's JSON parser is its own C code, not V8's. So the old result may not hold. This todo finds out, cheaply,
before anyone rebuilds anything. The goal of native builds is memory first, then payload size, then speed.

## What is already known (one quick run, scriptc 0.4.17, Linux x64)

- `DataView` (get and set of int32, uint16, uint32, float64), `Uint8Array`, `subarray`, `set`, `TextEncoder` and
  `TextDecoder` all compile. A small hand-written encoder and decoder was 100% static under `--tier static-only`.
- Same test, 200k round trips of 20 small objects (three numbers and a short string each):

| Runtime | Binary | JSON |
| --- | --- | --- |
| scriptc | 890 ms | 400 ms |
| Node | 982 ms | 1353 ms |
| Bun | 874 ms | 714 ms |

- Payload: 454 bytes binary, 981 bytes plain JSON. Compact JSON was not measured.
- That first test was string heavy, and binary lost: scriptc's JSON was twice as fast. Expected. A plain string
  will probably never be faster in binary. Where binary pays is numbers, above all the ones with a small format
  (int8, int16, int32 and so on, fewer bytes than a JSON number), and objects, whose property names are not sent.

Second quick run, numbers only: 100 rows of `{id: int32, qty: uint16, level: uint8, flag: boolean, lat: float,
ts: uint32}`, 100k round trips, hand-written code, 100% static under `--tier static-only`:

| Runtime | Binary | JSON |
| --- | --- | --- |
| scriptc (3 runs) | 199 to 208 ms | 2324 to 2543 ms |
| Node | 213 ms | 4244 ms |
| Bun | 439 ms | 4002 ms |

- Payload: 2004 bytes binary, 8388 bytes plain JSON, 4688 bytes as positional arrays (what compact JSON sends).
- So on number data binary was about 12 times faster under scriptc and less than half the size of positional JSON.
  This matches what the old code showed, as the author recalls it: binary really was faster on numbers only. Even
  plain objects were not as fast as JSON, and JSON without property names (compact) was almost always faster
  overall. That mix is why it was removed: it no longer made sense for JS builds.
- What a native build could change is the object and mixed cases, not the number case. So the real question for
  the test is: under scriptc, does binary beat COMPACT JSON on objects and on real mixed models? Numbers alone
  winning is not news.
- Limits of this quick run: hand-written and minimal (fixed buffer, no size estimate, no growth, no validation, no
  unions), one type, a float member that makes JSON slow, and memory not measured at all. Test much more
  thoroughly when this starts.

## Direction

The implementer plans the details. Steps, in order, stopping as soon as the answer is no:

1. **Support check.** List every API the removed code used and confirm each one compiles static under scriptc with
   the strict gate (`scriptc coverage --tier static-only --fail-on blockers` exits 0, and the report has no
   `in dynamic tier` line): `DataView` methods including the
   64-bit and bigint ones, every typed array kind, `Buffer` methods, growing or pooled buffers, string encode and
   decode. Read scriptc's limitation pages on typed arrays and Buffer construction first. Check the emitted LLVM for
   a few calls to see whether they become direct memory reads and writes or library calls.
2. **Recover the old code for reading, not for merging.** The removal is one commit:
   `git show 78806804` ("refactor!: remove binary serialization from runtypes", 2026-09-24). The clone is shallow, so
   deepen it first: `git fetch --shallow-since=2026-09-15 origin <branch>`. The generator lived in
   `ts-go-runtypes/internal/cachegen/typefunctions/` (`binary_to.go`, `binary_from.go`, `binary_min_bytes.go`,
   `binary_size_estimate.go`, `binary_shared.go`, `union_flat_binary.go`, `temporal_binary.go`, plus the int8/16/32
   ladder in `formats/numeric/numberformat.go`), the runtime in `packages/run-types/src/runtypes/dataView.ts` and
   `createRTFBinary.ts`, with tests and fuzz lanes under `packages/run-types/test/`. Get one file with
   `git show 78806804^:<path>`. The Go code has since moved from `internal/` to `pkg/`.
3. **Quick test.** Take the old generated encoder and decoder for a few real types, make them fully typed by hand,
   and build them with scriptc. Pick the types to show where binary wins and where it loses: number heavy rows with
   small integer formats, objects with many short members (the names are skipped), a string heavy type (expected to
   lose), a mixed real model (the bench app's `User`), one with a Date and a union. Report each kind on its own
   line, never one blended number. Measure against plain JSON and compact JSON, same data, same binary:
   - memory first: peak RSS and RSS after load, on a server-shaped loop,
   - payload bytes,
   - time for encode and decode.
   Write the numbers and the method down so they can be repeated.
4. **Go or no-go with the user.** Bring the numbers. Worth building only if binary clearly wins on memory or payload
   without losing badly on time. If not, record the result in this file's place in history and stop.
5. **Only on a yes:** plan the real work as its own full spec. It would be a static-emit-only family (no JS build
   gets it back), fully typed with no `any` or `unknown` and no new named exception, with the old tests and fuzz
   lanes as the starting point. Client and server are always the same build, so the format needs no version
   field. The decision that a bigint travels only as a string is about JSON; that spec says what its binary form is.
   The old design could not send real bytes (`Uint8Array`, `Buffer`); decide whether that is in scope.

Rules that apply from the start:

- Nothing comes back for Node or Bun builds unless the numbers say so and the user asks. The reasons it was removed
  still hold there.
- A removed thing left no trace on purpose. Do not restore old option names, diagnostics or docs as a side effect
  of the test. The test lives in a scratch folder or a throwaway branch.

## Docs

None for the test, because nothing ships. If step 5 happens, its own spec covers the docs.

## Done when

- The support check and the quick test are done, with numbers for memory, payload and time against plain and
  compact JSON under scriptc.
- The user has said go or no-go.
- On no-go: this todo is closed with the numbers recorded. On go: a full spec for the real work exists.
- If any source file was touched: the simplify-docs pass ran on every touched page and the simplify-comments pass
  on every touched source file, each committed on its own.
