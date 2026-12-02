---
type: feature
spec: guidelines
status: ready
created: 2026-12-02
---

# Optional: try binary serialization again, for native (scriptc) builds only

> ⚠️ **Optional, and last in line.** It starts with a short test, then a go or no-go with the user. Nothing is built
> before that answer. Do it only after a mion server already runs as a scriptc binary.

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
- So the first sign is NOT good for speed under scriptc: its JSON was twice as fast as the naive binary code. The
  test was naive (a `TextEncoder` call and an allocation per string, a new object per item), so it proves that the
  APIs work, not that binary loses. Memory was not measured at all.

## Direction

The implementer plans the details. Steps, in order, stopping as soon as the answer is no:

1. **Support check.** List every API the removed code used and confirm each one compiles static under scriptc with
   the strict gate (`--tier static-only`, zero statements in the dynamic tier): `DataView` methods including the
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
3. **Quick test.** Take the old generated encoder and decoder for three or four real types (the bench app's models,
   one with a Date and a union, one large array of numbers), make them fully typed by hand, and build them with
   scriptc. Measure against plain JSON and compact JSON, same data, same binary:
   - memory first: peak RSS and RSS after load, on a server-shaped loop,
   - payload bytes,
   - time for encode and decode.
   Write the numbers and the method down so they can be repeated.
4. **Go or no-go with the user.** Bring the numbers. Worth building only if binary clearly wins on memory or payload
   without losing badly on time. If not, record the result in this file's place in history and stop.
5. **Only on a yes:** plan the real work as its own full spec. It would be a static-emit-only family (no JS build
   gets it back), fully typed with no `any` or `unknown`, with the old tests and fuzz lanes as the starting point.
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
