---
type: feature
spec: full-plan
status: done
created: 2026-12-05
updated: 2026-12-05
---

# A `fixedTuples` build flag: the fixed-length tuple wire only when it is on

**Shipped 2026-12-05**, with these changes from the plan below:

- Client first metadata request (§4): no injected constant. A fetch-mode client never gets a build version, and an
  injected mode would exist in bundles only. The client sends `[ids]`; a fixedTuples server can not read it and
  throws a `serialization-error` with no rows. The client then remembers that server (per `baseURL`) and resends
  `[ids, 0]`. Every call that sent the short form gets that resend, on top of the call's one ordinary resend; a call
  switches forms once, so it can not loop. A server that refuses the full form (rebuilt without the flag) switches
  the client back the same way. The metadata hook owns this budget, `dispatch.ts` has no branch for it. The first call to a fixedTuples server with rest params takes three requests: short request refused, rest
  refused with the rows, then the encoded send.
- `JSONShape` (§5): mode-agnostic, a union of the short and the fixed tuple shape, no augmentation. A comment in
  `jsonShape.ts` says scriptc needs the fixed one.
- Batch placeholder pass-through (§3): ON only, like the rest of the fixed wire. OFF the encoder throws on a `null`
  in a slot that can not hold it, as main did, and the client writes those params in plain wire form.
- `marker-tuple-rest-not-last` (§3): ON only, the fixed wire nests the rest in the last slot. OFF builds
  `[...A[], B]` as main did; its validator still refuses every value, as on main.
- Mode mismatch (§6): `rpc-client-types-other-tuple-wire` is a `LevelRuntimeError`, so every build halts on it.
- `mion api-types` reads the flag from its own CLI flag or tsconfig only: a server setting `fixedTuples` on the Vite
  preset alone must pass `--fixed-tuples` to it too (`hashLength` has the same gap). A package built in the other
  mode then fails the client build with the code above.
- The router lists `paramsRest` to clients only beside `paramsWireLength` (ON); OFF metadata matches main.
- Shared row modules (`cachegen/runtype/entries.go` `rowBytes`) are sized in the build's mode.
- Hashes (§2): `compiler/apitypes/outside.go` stays unsalted, its ids never leave the build. The disk format stays 27
  (its comment reworded): 27 never shipped on main.
- Off, a tuple decoder with any transform checks `Array.isArray` first, where main had no guard on the mutate road.
  Same result for every valid value. A decoder whose only work is a rest loop keeps the loop's own check alone, so
  `[number, ...bigint[]]` decodes with main's exact code (clone: one check fewer than main).
- Tests: ON vitest projects `runtypes-fixed-tuples`, `router-fixed-tuples`, `client-fixed-tuples` and
  `test-router-fuzz-fixed-tuples` (`provide: {fixedTuples: true}`); shared suites read the mode and expect either
  wire. The round-trip fuzz runs once per mode; the security JSON lane walks a flat rest when off.
- The extra fuzz oracle (off output equals `JSON.stringify` after the known transforms) became a mode-aware
  RT-TUPLE: the wire also wraps unions and other values, so plain byte equality would flag every such type. Off, a
  root tuple's JSON is never longer than the value and exactly as long once rest items follow. The serialization
  bench's byte comparison below covers the whole wire.
- Schema rendering takes the mode as `WireHooks.FixedTuples`, never from whether the marker hook is set.
- Benchmarks: off, all 155 serialization cases write main's exact bytes; speed against main is within 1% once
  normalized by the native JSON control. The router dispatch bench moved up to 40% between identical runs on the
  test host, so it could not compare modes.

## Problem

The fixed-length tuple wire (every tuple's JSON full length, a missing optional item as an absent marker, a rest as
one array in the last slot, decoders refusing another length, `mionFetchMetadata` refusing a first send of rest
params) exists only to match scriptc's typed parse, which refuses tuples with optional or rest items. Everyone else
pays for it:

- Decoding a tuple with a rest is about 20 to 25% slower in all three strategies (serialization bench,
  `TUPLES.tuple_rest_parameter`), from the rest unfold plus the length check.
- A first send of an omitted optional, or of rest params, costs a second round trip.
- Bodies of tuples with a rest grow by two brackets.

Wanted: a boolean build option, `fixedTuples`, default OFF.

- OFF: tuples go on the wire exactly as on main before the fixed-length wire (short arrays, a flat rest, no length
  check, no first-send refusal).
- ON: today's fixed-length wire.
- The flag is part of the type id, so the two modes never share a cache entry, a registry key or a build version.
- Removing the fixed-length wire once scriptc takes non-fixed tuples is then deleting the ON branches and the option.

## Plan

### 1. The option, copied from `jsonMaxBytes`

`jsonMaxBytes` (user-facing `derivedPayloadLimits`) is the model. Same path, one new field each:

- Devtools user option: `packages/devtools/src/options.ts:57` (next to `derivedPayloadLimits`), mapped near :134.
  Name it `fixedTuples`, doc comment: "the tuple wire scriptc's typed parse reads".
- Plugin option type `packages/devtools/src/core/unplugin.ts:91`, forwarded near :372.
- Key parity table `packages/devtools/src/core/plugin-option-keys.ts:20`.
- Spawn flag `packages/devtools/src/core/resolver-client.ts:67`, pushed near :498.
- tsconfig plugin key `ts-go-runtypes/pkg/cli/config.go:66` (`FixedTuples *bool`), then rerun `cmd/gen-plugin-keys`
  to refresh `packages/devtools/src/core/go-generated/tsconfig-plugin-keys.generated.ts`.
- CLI flag `pkg/cli/cli.go`: field near :135, `fs.BoolVar("fixed-tuples")` near :173, into `resolver.Options` near
  :389. Merge order (flag, tsconfig, default) in `pkg/cli/buildconfig.go` like `JSONMaxBytes` (:30, :51, :72, :110).
- Resolver option `pkg/compiler/resolver/resolver.go:109`.
- Not `cli.SessionFlags`: that table is for extensions only.

### 2. The flag in the hashes

| Hash | Change |
|---|---|
| Type id | `cachegen/runtype/serialize.go:458` `versionSalt()` returns `constants.Version + "|ft|"` when ON. Pass the flag through `runtype.Options` (`serialize.go:26`), set at `resolver.go:315` and `compiler/apitypes/outside.go:69`. Every id moves in ON mode, like a version bump. |
| Disk fingerprint | New field at `cachegen/diskcache/fingerprint.go:32`, bump the version tag, add its history line. |
| Disk format | Bump `cachegen/diskcache/format.go` (this lands after the format bump of the fixed-length wire). |
| fnHash | Unchanged: its prefixes are pinned in JS (`fnHashes.generated.ts`, `jitFunctionIds.generated.ts`). |

The salt, not a bit on the tuple's id: params are always a tuple, so a per-tuple bit moves nearly every route id
anyway and must also stay in step with the reflection projection (`typeid/AGENTS.md`). The build version
(`apimeta.BuildVersion`) hashes rows holding the ids, so it differs per mode for free.

Allowed: the "an extension never feeds a typeID" rule in `ts-go-runtypes/AGENTS.md` covers extension rows only;
built-in options (`HashLength`, the version) already feed ids.

### 3. Go emit: one flag, checked inside each tuple arm

- `typefunctions`: add `EmitContext.FixedTuples()`, set the way `MaxUnknownKeys` is
  (`resolver/render.go:47` → `RenderOpts` `module.go:63` → walker `module.go:519`, `walker.go:199` →
  `emitter.go:443`). A mode is a flag checked inside an arm (`ts-go-runtypes/AGENTS.md`), never a second dispatch.
- In each arm, OFF emits main's code before the fixed-length wire, ON keeps today's. Take OFF bodies from main before the
  fixed-length wire (`git merge-base origin/main HEAD` on that branch), file by file:
  - Encode clone / compact: `json_prepare_clone.go` `emitTuplePrepareForJsonClone` (OFF = main's `trimTupleFn`
    tail trim and flat rest), `json_compact.go`.
  - Encode mutate: `json_prepare.go` `emitTupleMemberPrepareForJson` and the rest fold.
  - Decode: `json_restore.go` `emitTupleRestoreFromJson` / `emitTupleMemberRestoreFromJson` (OFF = no marker
    restore, no unfold, no length check), shared by rjs and cjr.
  - Noop predicates `noop_types.go`: `isReshapedTupleMember` arms answer false in OFF (an optional or rest item is
    identity again where main said so). Keep the predicate test (`noop_predicate_test.go`) green in both modes.
  - Compatibility `json_compat.go` (`isJsonCompatible` / `isExtraProof`) and the union layouts
    (`union_flat_layout.go`, `union_flat_compact.go`): the reshaped-tuple rule applies in ON only, or a union's
    envelope decision differs from main in OFF.
- Absent marker helper `absent_marker.go`: unchanged, only read in ON.
- JSON size bound `cachegen/jsonsize/jsonsize.go`: OFF sizes the rest flat, as main did.
- Schema `pkg/schemadoc/render.go` + `typefunctions/json_schema_doc.go`: OFF writes main's tuple schema (no `tsTuple`
  keyword, no marker `anyOf`).
- Reflection row `cachegen/runtype/module.go` `absentArg` (slot 22): emitted in ON only. Add a tuple-row slot 23,
  `fixedWire: 1`, in ON only (core can not tell the modes apart from slot 22, which a tuple with no optional item
  lacks). Register the slot in `packages/run-types/src/runtypes/entryTuple.ts` and `types.ts`.
- Batch placeholder pass-through (`InRootTuple`, `passesNullPlaceholder`, `emitElementLoopSkipping`): ON only.
- `marker-tuple-rest-not-last` diagnostic: ON only. OFF builds such a tuple as main did.

### 4. JS runtime: decided by the rows, one injected client constant

- Core `packages/core/src/runtypes/mionAdapter.ts:357-365`: set `paramsWireLength` / `paramsAbsent` only when the
  params tuple row carries `fixedWire`. Everything downstream already keys on `paramsWireLength`:
  - client `toParamsWireLayout` (`rpc-client/src/lib/serializer.ts:110`) returns params flat when it is unset,
  - router copy to clients (`rpc-router/src/lib/remoteMethods.ts:88`),
  - batch rest slot (`rpc-router/src/batches.ts:318`).
- `rpc-router/src/middlewares/fetchMetadata.ts:45-53`: the rest refusal also requires `paramsWireLength !==
  undefined` on the executable.
- The one runtime branch: the client's first metadata request (`rpc-client/src/middlewares/fetchMetadata.ts:51`)
  sends `[ids, FETCH_METADATA_MODE_ABSENT]` before it has the middleware's row. An OFF server refuses that `0`.
  Inject the client's own mode at `initClient`, the way `InjectBuildVersion` is (`run-types/src/markers.ts:248`): ON
  sends `[ids, 0]`, OFF sends `[ids]`. A client and server in different modes already fail the build version check.

### 5. TypeScript `JSONShape`

`run-types/src/runtypes/jsonShape.ts:88-109` switches on an augmentable interface, like `CustomMockGenerators`
(`run-types/src/formats/index.ts:45`): `export interface RunTypesBuildFlags {}`, and
`RunTypesBuildFlags extends {fixedTuples: true} ? <fixed shape> : <main's shape>`. The build writes that
augmentation into genDir when the flag is on, so the type and the build can not disagree.

### 6. Mode mismatch between client and server

With the flag in the type id, the existing checks catch a mismatch: `<genDir>/api/` manifests differ (`mion
api-check`), a types-package client fails `rpc-client-server-version-mismatch` (`resolver/apiversion.go:147-187`),
and at run time `BUILD_VERSION_HEADER` differs. Also add the flag to `apitypesmeta.Marker`
(`compiler/apitypesmeta/meta.go:29`) and check it in `apitypes_check.go:56`, so a types package built in the other
mode is refused with a clear diagnostic instead of a version mismatch.

## Tests

- Go, per family (pj, pjs, cj, rj, rjs, cjr), each case in both modes: `json_tuple_wire_test.go`,
  `json_prepare_clone_literal_test.go` goldens, the jsonsize and schemadoc tuple tests, the noop predicate corpus.
  OFF goldens must equal main's output before the fixed-length wire.
- Go hashes: the same type in ON and OFF gives different type ids, fingerprints and build versions; OFF ids equal
  today's main ids.
- Option plumbing: flag, tsconfig key and default merge (`buildconfig_test.go`), the plugin key parity test, the
  devtools spawn argument.
- JS: a second vitest project in `fixedTuples: true` for the tuple wire suites (`run-types`
  `tupleFixedLengthWire.test.ts`, `rpc-client` `tupleWire.spec.ts` against a test server built ON, the router length
  tests, the `mionFetchMetadata` rest refusal). The default projects run OFF, and the current suites that pin the
  fixed form move to the ON project.
- OFF regressions: a first send with an omitted optional or rest params succeeds in one request; a batch mapping
  into a rest param lands where main put it.
- The metadata request: ON client sends `[ids, 0]`, OFF client sends `[ids]`, each accepted by a server of its mode.
- `JSONShape` type tests in both augmentation states.
- Marker API: the type id tests that compare modes cover both `getRunTypeId` call shapes, paired.

## Fuzzing

The round-trip oracle (`run-types/test/fuzz/roundtrip/roundtripOracle.ts`) and the HTTP fuzz tuple lane
(`private-test-router-fuzz/test/fuzz/security/httpFuzzRunner.ts`) run in both modes. Extra oracle: in OFF, the encoder
output equals the main-era output for the same value (compare to a trusted source: `JSON.stringify` after the
known transforms).

## Benchmarks

Serialization bench (`scripts/website/bench-data/gen-serialization.mjs`) and router dispatch bench, main vs OFF vs ON.
OFF must match main within noise, `TUPLES.tuple_rest_parameter` included.

## Docs

- `container/website/content/02.runtypes/02.guide/04.json-round-trip.md`, section "What the JSON looks like": describe
  the default (main's tuple wire) and the fixed-length form under the flag.
- `container/website/content/01.rpc/02.server/03.call-context.md`: the params array paragraph, both modes.
- `container/website/content/02.runtypes/02.guide/08.json-schemas.md`: the tuple rows, both modes.
- `container/website/content/01.rpc/07.devtools/02.vite.md`: the new `fixedTuples` option, next to
  `derivedPayloadLimits`, stating plainly what it changes on the wire (no removal plan on the site).
- `.agents/docs/architecture.md` and `reflection/must_validate_json.go`: the tuple length refusal is ON only.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Out of scope

- Removing the fixed-length wire (done once scriptc takes non-fixed tuples: delete the ON branches and the option).
- Any change to validation.
- Per-route or per-type opt-in: the flag is build-wide.

## Done when

- `fixedTuples` exists as a devtools option, tsconfig key and CLI flag, default OFF.
- OFF: wire, ids, bench numbers and first-send behaviour equal main before the fixed-length wire.
- ON: today's fixed-length wire, all its tests green in the ON project.
- The flag is in the type id, the disk fingerprint and the types-package marker; mixing modes fails loudly.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file,
  each committed on its own.
