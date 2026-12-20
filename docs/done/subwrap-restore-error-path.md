---
type: fix
spec: guidelines
size: small
final-size: small
status: done
created: 2026-12-20
---

# Restore names a sub-wrapped union property, not its pair slot

## Size

One throw site in the union restore emitter, the same fix an existing sibling site already has, plus tests.
Grew to two fixes (the positional whole-object path joined after review), still small: one recorded fact more.

## Intent

When restore (and the clone, mutate and compact JSON decoders built on it) meets a merged union property whose
candidates are written as `[subIdx, value]` pairs, but the wire holds something that is not a pair, it throws
`expected union`. The path in that error points one level too deep:

```ts
type T = {data: Date} | {data: bigint}; // Date and bigint both write a string: each value goes out as a pair
createRestoreFromJsonFn<T>()({data: 5});
// today:  rt-parse-validation-error: expected union at $.data[1], got number
// wanted: rt-parse-validation-error: expected union at $.data, got number
createJsonDecoderFn<T>(undefined, {strategy: 'compact'})('[5]');
// today:  ... expected union at $[0][1], got number
// wanted: ... expected union at $[0], got number
```

`$.data[1]` names a slot that does not exist in the input: the value was never a pair.

## Context

- Parse error paths are written as placeholders and resolved after the whole function is emitted. The resolver
  reads the finished text: when a value is unwrapped in place (`const sub0 = p0[0]; p0 = p0[1];`), every later read
  of `p0` gets a `[1]` added. A throw that runs where that unwrap did NOT run passes the before-unwrap marker
  (`#before:` plus the local that read the index), so the resolver counts only the unwraps before it.
- The merged-prop restore emits: `if (<is a pair>) {const sub0 = p0[0]; p0 = p0[1]; <pick by sub0> else <throw at
  sub0>} else <throw at p0>`. The last throw is the cold one: it runs only when no unwrap happened, but it passes
  no marker, so it prints `[1]`. The whole-union pair restore right beside it already passes the marker on its own
  cold throw; this site was missed.
- Every restore flavour reaches this one emitter: in-place restore, the rebuilding restore behind the clone decoder,
  and the compact positional restore. The scriptc profile renders the same code.
- Found by a planner in rendered build output (no prior discussion). In a full `core output-compare` render, the
  `expected union` throws that name a pair's value slot (`'$.a[1]'`, `'$.v[1]'`, `'$.data[1]'`, `'$[0][1]'`, ...)
  number 228 on main and 0 after the fix, across 147 files in 21 of 32 runs. The `'$.a[1]'` paths left are read
  after the unwrap (a dep call's error prefix inside the pair branch), so they are right.
- Checked at runtime on current main: restore, clone and mutate decoders print `$.data[1]`, compact prints
  `$[0][1]`. Parse is not affected: it throws `expected union at $` for the same input, from its own sites.
- Audited the other union throw sites (typed union arms, keyed and positional parse unwraps, the whole-union pair
  restore): none reads a local after an in-place unwrap on a path where that unwrap did not run. The inner
  `throw at sub0` is right (`$.data[0]`, the index slot).
- Second suspect, checked: in the compact parse of an undiscriminated object union, the positional members are
  copied into an object built empty. If the first slot is sub-wrapped, the resolver takes the sub-wrap local as the
  array the object came from, so the whole object resolves to `$[1][0]` instead of `$[1]` (seen by resolving real
  generated text). No runtime throw prints that path today: a sub-wrap only exists without a discriminant, and
  then every member is tried in a block that swallows its parse errors and throws `expected union at $` instead.
  Latent only. A sub-wrap read and a slot read look the same in the text, so the resolver cannot tell them apart
  by shape. Fixed here after review (repo rule: a related finding lands in the same PR): the emitter that builds the
  object records, as data on the walker, the array its slots come from, and the resolver takes that instead of
  guessing. Not a marker in the code text: mion never reads its generated code back.

## Direction

Pass the before-unwrap marker, keyed on the sub-index local, on the cold throw of the merged-prop restore, the way
the whole-union pair restore does. The implementer plans the details and re-checks every union throw site.

## Limits

- Other objects built empty from slots (the compact object parse) still get their source array by text shape:
  none of them reads a slot through a sub-wrap local. The generated code tree feature replaces this text-based
  path resolver with paths built from accessor values, which removes the guess at the root.

## Tests

- A failing runtime test first (JS, run-types parse suite): restore, clone and mutate decoders on `{data: 5}` print
  `$.data`; the compact decoder on `[5]` prints `$[0]`; a property named `v` (same name as the generated
  function's argument) prints `$.v`. In the compiled binary the decoders' checked JSON read refuses the bad wire
  first, at the same path, as `expected array`: the decoder checks accept either kind, the direct restore checks
  stay exact.
- A Go test that the merged-prop restore's cold throw resolves to the property path.
- A Go test that runs the positional unpack emitter on a union whose first slot is sub-wrapped and resolves the
  whole object to `$[1]`, its plain slot to `$[1][1]` and its sub-wrapped slot to `$[1][0][1]`.

## Docs

None, because the error format is unchanged; only a wrong path is corrected.

## Done when

- The tests above fail on main and pass on the branch.
- `pnpm miondevx core output-compare` against main changes only those resolved paths, each listed in the PR.
- The simplify-comments pass ran on every touched source file, committed on its own.

## Plan (approved 2026-12-20)

1. Tests first, proven failing on main: JS runtime cases in the parse suite's union tests (restore, clone, mutate
   decoders on `{data: 5}` print `$.data`; compact on `[5]` prints `$[0]`; a property named `v` prints `$.v`), and a
   Go test that the merged-prop restore's cold throw resolves to the property path.
2. Fix: the merged-prop restore's cold throw passes the before-unwrap marker keyed on its sub-index local.
3. Audit result: no other union throw site has the gap.
4. `pnpm miondevx core output-compare` vs main: only those resolved paths change, each listed in the PR.
5. Added after review: the positional unpack records on the walker the array its slots come from; the resolver
   seeds that before any guess from the text. Own commit, own Go test.
