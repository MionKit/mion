---
type: feature
spec: full-plan
status: closed
created: 2026-12-12
---

# RunTypes modules: real-import output form for typed generated modules

**Closed, not built (owner, 2026-12-31).** Its own verdict below says it is not worth building: high cost, no proven
gain.

## Verdict from the investigation

On what the planning host could show, this is not worth building yet. The cost is high and certain. The
benefit is unproven and narrow. So step 1 is a set of probes with a stop rule, and nothing else starts
until they pass.

- Only native builds can gain. JS builds get nothing: a synthetic timing (5,000 functions in one file,
  Node 26) showed the same load time (about 42 ms against 41 ms) and slower calls when thousands of
  functions share one scope (147 ms against 54 ms to call each once).
- The root call is untouched. A user's `createX()` still gets its function out of the untyped registry
  (`packages/run-types/src/runtypes/entryTuple.ts:798-831`). Only nested calls change.
- A cheaper path exists. Nested type-function lookups are already typed
  (`ts-go-runtypes/pkg/cachegen/typefunctions/emitter.go:264`, `lookupSignature` in `tssignature.go`). Typing the remaining
  lookups is a few lines.
- It breaks the rule the typed-emit gates stand on. Today `ts` is "`both` plus types"
  (`.agents/docs/architecture.md:50-52`). The replacement check compares behaviour, not bytes, and needs a
  new loader.
- It touches every layer: both emitters, the module renderer, the disk cache layout, runtime registration,
  a new rewrite of author code, four test harnesses and two docs pages.

## Problem

In `emitMode: 'ts'` each generated function still reaches other generated functions by text key. The
factory runs `const X = utl.getRT('<key>')` and the body calls `X.fn(v)`
(`ts-go-runtypes/pkg/cachegen/typefunctions/emitter.go:262-299`). Pure functions are fetched with
`utl.getPureFn('<id>')` (`emitter.go:351-358`). The module already imports each dependency's entry, but
only so it registers first (`ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go:501-517`).

A native compiler cannot follow a text key. Callers of a looked-up function land on its slow tier. Two
findings are pinned for this reason (`scripts/core/scriptc-suites.mjs:299-300`). Two workarounds exist
only because of it: `errorCollectorTags` (`typefunctions/tssignature.go`) and the loose lookup types
(`lookupSignature`, same file).

The idea: in `ts` mode the live half of a module uses real imports and direct calls. The `code` string and
the registry stay as they are, because browsers rebuild from text
(`packages/rpc-router/src/lib/remoteMethods.ts:139-148`) and mion looks functions up by hash
(`packages/core/src/routerUtils.ts:134-165`).

```ts
import {getRTUtils} from '@mionjs/run-types/runtime';
import {Eq2V_b, __rt_Eq2V_b} from './Eq2V_b.ts';
const utl = getRTUtils();
const re = /.../;
export function Eq2V_a(v: unknown): v is T_a { ... Eq2V_b(v.b) ... }
export const __rt_Eq2V_a: FnTypeEntry = {familyTag:'val', deps:()=>[__rt_Eq2V_b], rtFnHash:'Eq2V_a',
  typeName:'A', code:'<same text as today>', fn: Eq2V_a};
```

## Plan

1. **Probes first, on a host with the Go binary and scriptc. Stop rule: if a probe marked "stop" fails, do
   nothing else.** Write the result into the comment above `lookupSignature` (`typefunctions/tssignature.go`)
   and close this todo with a done note listing each probe's result. Use hand-written files. Do not change
   the compiler for the probes.
   1. (stop) Two `.ts` files that export function declarations calling each other. Build with
      `scriptc build --strict --tier static-only` (the command at `scripts/core/scriptc-suites.mjs:1316`).
      Pass: it builds, runs right, and reports no finding on the cross calls.
   2. (stop) Run the strict suite `features/scriptcStrictFastPath` with `--strict --suite … --keep`
      (`scriptc-suites.mjs:1426-1431`). In the kept output, hand-edit one validator that calls a format
      pure function into the form above. Build it three ways: today's output, a typed by-key fetch, and
      the real import. Pass: the real import removes the pinned `SC6107` for that validator, adds no
      `SC6001`, and beats the typed fetch on findings or measured time. If the typed fetch is as good,
      stop and file that smaller change instead.
   3. (stop) Hand-edit one `verr` entry to call its child by import with typed `pth` and `er`. Pass: no
      array copy. The guards named above `errorCollectorTags` say how to see one.
   4. `X?.(v) ?? true` where `X` is an imported function, and where `X` is `undefined as F | undefined`.
      Pass: strictest `tsc` (`packages/devtools/test/helpers/typedEmit.ts:14-40`) and scriptc both accept
      it.
   5. A module-level `const utl = getRTUtils()` used inside an exported function. Pass: the function stays
      on the static tier.
   6. (stop) Timing on real output. Compile the run-types feature suite in `ts` mode, once per-entry and
      once with `moduleMode: 'allSingle'`. Measure load and "call every function once" for today's form
      and for hand-converted `fns/val` and `pf` bundles. Pass: neither number is more than 10% worse.
      Warn the machine's owner before the run and give an end time.
   7. The pure-function export from step 5 of this plan under `isolatedDeclarations` (`typedEmit.ts:34`).
      Pass: strictest `tsc` is clean, with or without an explicit type.

2. **Mode.** Only `ts` gets the form, and it replaces the typed factory there. No new mode.
   - `functions` keeps factories because the network text is cut out of `createRTFn.toString()`
     (`packages/run-types/src/runtypes/rtUtils.ts:303-315`).
   - Add `EmitsLiveFn()` beside `EmitsTypes()` in `ts-go-runtypes/pkg/constants/constants.go:530-545`,
     true only for `EmitTS`.
   - Add `EntryFnPrefix = "__fn_"` beside `EntryBindingPrefix` (`constants.go:406`).

3. **A JS-only node** in `typefunctions/codenode`, the mirror of a TypeScript-only one (`Annotation`): the JS print
   writes its child, the TypeScript print skips it. Then:
   - `emitter.go:264`: the whole lookup line and its separator become JS-only. `newFactory`
     (`printclosure.go`) must join per line so the `code` bytes do not move.
   - `emitter.go:287-314`: `X.fn(` becomes `X` + JS-only `.fn` + `(`.
   - Guarded sites (`json_prepare.go:473`, `parse.go:166-168`, `parse.go:380-382`,
     `parse_union.go:353-361`): `X?.` + JS-only `fn` + `(`.
   - Unguarded site (`validationerrors.go:889-892`): the TS text is `X!(v)`.
   - `emitter.go:355` and `parse.go:61`: the alias line is JS-only. The TS text is
     `const <alias> = <dep function export>`.
   - `json_composite.go:278`: TS text `const <name> = <key>`. `json_composite.go:326`: same alias rule.
   - `override.go:79`: TS text is an exported function that calls the imported custom function.

   ```
   before (ts): const Eq2V_b = utl.getRT<(v: unknown) => v is T_b>('Eq2V_b')!;  ...Eq2V_b.fn(v.b)
   after  (ts): ...Eq2V_b(v.b)        // code string: unchanged
   ```

4. **Entry render** in `typefunctions/module.go`.
   - `factory.slots` (`printclosure.go`): in `ts` return the module-level text
     the TypeScript prints of the hoisted lines and, after `export `, of the inner function, instead of the typed
     factory. Put it in a new
     `Entry.FnDecl` field with `Entry.FnExport` set to the key. Slot 6 is left empty.
   - Noop (`module.go:656-669`): `FnDecl` is the walker's own noop declaration. Store it in the cached
     args so a warm hit has it.
   - alwaysThrow (`module.go:616-638`, `913-925`): `FnDecl` is a declaration with the family signature
     (`tsSignature.fnType`, `tssignature.go`) whose body throws the message, passed through
     `tsannotate.TypedFunction`.
   - Composites (`json_composite.go:176-178`) and redirects (`override.go:80-81`) take the same path. A
     composite noop keeps today's short form, since nothing imports a composite.

5. **Pure functions** in `ts-go-runtypes/pkg/cachegen/purefunctions`.
   - The module keeps the author factory and runs it once at module level:
     ```ts
     export const __fn_pf$2F… = (function(utl: RTUtils){ <typed author body> })(utl);
     ```
   - Add one visitor over the shipped text. Parse `function(<params>){<code>}` as `TypedStripsToCode`
     does (`typedtext.go:113-122`). It must work on text, because package pure functions arrive without a
     syntax tree (`resolver/package_purefns.go:24-79`).
   - Lowerings: `utl.getPureFn('<id>')` and `utl.usePureFn('<id>')` become the dependency's `__fn_`
     binding. `utl.hasPureFn('<id>')` becomes `(<binding> !== undefined)`.
     `utl.getCompiledPureFn('<id>')` is left alone.
   - Receiver rule is the one in `deps.go:61-136`: an identifier equal to `ParamNames[0]`.
   - Call the visitor from `CollectEntries` (`purefunctions/module.go:25-59`) in place of
     `createPureFnTS` (`typedcode.go:10-19`).
   - A pure function's id still hashes the shipped JS body (`walker.go:493`). Nothing there changes.

6. **Module renderer** in `ts-go-runtypes/pkg/compiler/entrymodules/entrymodules.go`.
   - `depBinding` (`:501-517`): when the importer has an `FnDecl`, import the dependency's function
     export on the same line as its entry.
   - `renderModule` (`:520-574`): write `FnDecl` before the export and add `fn:<FnExport>` to the object.
   - Append `"fn"` to `FnTypeKeys` and `PureFnKeys` (`:753-768`).
   - `withTypedHeader` (`:884-908`): add the value import of `getRTUtils` and the line
     `const utl = getRTUtils();` when a function of the module takes `utl`. The code that writes the function says so;
     never a search of the module's text.
   - `missingExport` (`:733-739`): a type-function stub also exports
     `export const <key> = undefined as (<type>) | undefined;`. The resolver sets the type from
     the child's lookup signature (`lookupSignature`, exported for it) after `AddMissingStubs`
     (`resolver/dispatch.go`). A pure-function stub exports
     its `__fn_` binding as `undefined` cast to a loose function type.
   - `renderBundle` (`:587-660`): each member's text is wrapped so context names cannot collide:
     `export const <key> = (() => { <context>; function <key>(…){…} return <key>; })();`. The
     leaves-first member order becomes required for the `pf` bundle. Update its comment.

7. **Disk cache.** Bump `FormatVersion` to 29 with a history line
   (`ts-go-runtypes/pkg/cachegen/diskcache/format.go:45`). The fingerprint already folds the mode
   (`fingerprint.go:21`), so it needs no new input.

8. **Runtime** in `packages/run-types/src/runtypes`.
   - Add `'fn'` to `FN_TYPE_TRIMMED_KEYS` and `PURE_FN_TRIMMED_KEYS` (`entryTuple.ts:203-216`) and to
     `FnTypeRecord`, `PureFnRecord`, `FnTypeEntry`, `PureFnEntry` (`:152-168`, `:283-295`).
   - `registerTypeFnTuple` (`:740-766`): `fn: record.fn ?? (isNoop ? meta.noop : undefined)`.
   - `registerPureFnTuple` (`:768-783`): set `fn`.
   - `fillLiveFactory` (`:637-652`): also fill `fn` on a code-only copy.
   - `materializeRTFn` (`rtUtils.ts:319-343`): keep the early return at line 320, but on an entry's first
     resolve walk its `rtDependencies` once and call `alwaysThrowFactory(message)` for the first entry
     that has one. This keeps the throw at `createX` time.
   - `entryCode` needs no change, since `ts` always ships `code`.

9. **Leave no trace of the typed factory.** Remove the typed `utl` lookups for `ts`
   (`tssignature.go`), the factory expectations in `resolver/typed_emit_test.go:228-275` and
   `entrymodules/typed_test.go:14-40`, and the example in the configuration page.

## Tests

- **Go, `codenode`:** a row for the JS-only node kind in `kindRows` (its two prints). A new coverage test with one row per lookup emit
  site in step 3.
- **Go, `purefunctions`:** visitor coverage test with one row per method. Add a pin that the method table
  equals the methods `rtUtils.ts:124-144` brands with `CompTimeArgs<PureFnId>`, in the style of
  `objectkeys_test.go:51`.
- **Go, `objectkeys_test.go`:** passes with `fn` on both ends.
- **Go, `typed_emit_test.go`:** `TestTypedEmit_CodeSlotMatchesBoth` keeps the byte check of every slot
  except the live one. It asserts each function module exports its function and names it in `fn`.
- **Go, `entrymodules`:** a cycle of two type functions renders. A missing stub renders its `undefined`
  export. A bundle member is wrapped.
- **Go, `disk_test.go`:** a warm `ts` build equals a cold one, noop included.
- **TS, `packages/run-types/test/features`:** registering an entry with `fn` never calls `Function`. Add
  this beside `entryTupleLiveFactoryFill.test.ts`.
- **TS, alwaysThrow:** a type that reaches an unsupported child throws at `createX`.
- **TS, `packages/devtools/test/compile-cli-ts.test.ts:253-268`:** part (c) compares `code` and the data
  slots only. Parts (a) and (b) stay.
- **Unchanged:** `packages/rpc-router/test/middlewares/fetchMetadata.spec.ts:389-411` and
  `packages/rpc-client/test/lib/parity.ts:70-88` read `code`, which does not move.

## Docs

- `container/website/content/02.runtypes/01.introduction/04.configuration.md`: the `emitMode` row (line
  16) and the Typed Output section (102-134). `ts` now ships the text plus a real function per module, and
  the example changes.
- `container/website/content/02.runtypes/02.guide/06.native-scriptc.md`: Generated Typed Output (57) and
  Compiler Limits (119, lines 126 and 140), rewritten to what the probes measured.
- The pure functions page (`02.guide/09.pure-functions.md`): a factory runs when its module loads, and
  `getCompiledPureFn` in the setup part reads an empty registry.
- `.agents/docs/architecture.md:50-52`: the new contract and its gate.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example this change touched, review its report against the code, and commit it as its own commit.

## Fuzzing

Extend the `typedemit` lane (`packages/run-types/test/fuzz/type/typedEmitFuzz.ts`).

- **TE1 becomes two rules.** (a) Every slot except `fn` strips to the `both` module. (b) The exported
  function, types stripped, equals the inner function inside `code` after the declared rewrites: `X.fn(`
  to `X(`, `X?.fn(` to `X?.(`, lookup lines dropped.
- **TE3** is unchanged.
- **TE4 becomes the behaviour check.** Load the typed modules as real ES modules from the seed folder the
  lane already writes (`typedEmitFuzz.ts:143` uses `evalEntryModules` today, which cannot load imports).
  Run the same values through `new Function('utl', code)` and through the imported function, for every
  family the corpus reaches. Results and thrown messages must be equal.
- **Controls.** Each rule gets a negative control in `typedEmitFuzz.unit.test.ts` and a seed replay, per
  the fuzzy-testing skill.
- **Generated-code checks** (`packages/run-types/test/fuzz/security/generatedCodeOracle.ts`) keep running
  on `code`. TE1(b) is what ties the live function to that audited text.

## Out of scope

- The `code`, `functions` and `both` modes.
- The registry, by-key lookups, the network lane and the client mirror.
- The root call path through `resolveEntryTupleFn`.
- The `mion-pure-fns/` artifact. It ships the `both` twin and is read as JS
  (`resolver/render.go:335-343`, `purefnindex/artifact.go:146-180`).
- Removing `errorCollectorTags` or the loose lookup types. That is a follow-up once this form has shipped.

## Done when

- Every probe in step 1 has a recorded result, and the stop rule was applied.
- `ts` modules export real functions, import their dependencies, and carry the same `code` bytes as
  `both`.
- The pinned counts in `scripts/core/scriptc-suites.mjs:300-301` went down and are re-pinned.
- The Go tests, the `runtypes-ts` project, the scriptc suites and the `typedemit` lane are green.
- No name or comment refers to the typed factory.
- the simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source
  file, each committed on its own

## Blockers checked

- **Circular type functions hit the dead zone.** No. Imported function declarations exist before any
  module runs. No type-function context line calls another generated function at load. Every
  hoisted line is a literal, a `RegExp`, a `Set`, a function expression or a lookup
  (`typefunctions/*.go`, listed from `emitter.go:248`).
- **Composite to primitive edge in a cycle.** Cannot happen. A composite depends only on primitives of its
  own type id (`json_composite.go:211-228`) and makes no cross-family edge (`json_composite.go:17-20`).
  Nothing routes to a composite (`resolver/dispatch.go:218-246`).
- **Pure-function load order.** Safe. Pure functions never import type functions, and a pure-function
  cycle is a build error (`purefunctions/deps.go:100-112`).
- **Import cycle with the runtime.** None. `packages/run-types/src/runtime/index.ts:5-19` imports no
  generated module and no built-in pure-function file.
- **alwaysThrow timing.** `Cascade` does not handle it; it only drops entries whose hard dependency is
  missing (`entrymodules.go:147-178`). Step 8 keeps the throw at `createX`. When a type reaches two
  throws, which one wins may differ. Today's winner is already order-dependent (`module.go:352`).
- **Guarded lookup to a missing entry.** Kept exactly. The stub exports `undefined`, so `X?.(v) ?? true`
  is `true`, and the unguarded site fails at call time as today.
- **Network tests.** Not broken. Both read `code` (`fetchMetadata.spec.ts:402`, `parity.ts:71-76`).
- **Artifact and disk cache.** The artifact needs no change. The disk cache needs one version bump.
- **`hasPureFn` and `getCompiledPureFn` in factories.** No author code in the repo calls them in a
  factory. The only hit is `purefunctions/deps_test.go:123-124`.
- **Dev override of a pure function** (`packages/run-types/src/runtypes/pureFn.ts:60-66`). Accepted
  change: direct importers keep the old function. It is a dev-tool path only.
- **Eager load.** Not a new cost for a used root. Today's factory already resolves its whole closure at
  `createX` through the context lines.

## Not settled here

The planning host had no built compiler and no native compiler, so nothing could be run.

- Whether scriptc accepts circular imports of function declarations (probe 1.1).
- Whether a direct import moves callers off the slow tier, and by how much against a typed fetch (1.2,
  1.3).
- Whether `X?.(v) ?? true` and `X!(v)` pass strictest `tsc` and scriptc (1.4).
- Whether the pure-function export passes `isolatedDeclarations`, and whether generated call sites
  type-check against real author signatures (1.7 and TE3).
- Timing on real output, bundles included (1.6). The wrapper form for bundles is untested.
- Whether a value import of `@mionjs/run-types/runtime` from the generated folder always resolves to the
  same copy as the user's import. Not checked.
- Whether any runtime code relies on a noop entry's `fn` being the family's own noop function. Not
  searched.
- Whether every caller of `UsePureFn` only joins the alias into text. Assumed, not audited.
- Whether a `ts` plus `allSingle` test exists today. Not found.
- No test corpus that compares emit modes was found under that name. The nearest is
  `packages/devtools/test/transform-modes.test.ts`.
