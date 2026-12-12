/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

// Host hooks (Vue SFC pass, middleware mode, module-graph invalidation) stay in the vite preset, not here.

import {type PluginOptions as TsRuntypesPluginOptions} from './core/unplugin.ts';
import {assertValidClientRoutes, assertValidTargetOptions} from './core/option-guards.ts';
import {MODULE_MODE_ALL_SINGLE} from './core/go-generated/runtypes-constants.generated.ts';

/** Options for the mion powered type transformation. */
export interface MionRunTypesOptions {
  /** Explicit path to the mion resolver binary; unset, @mionjs/bin-compiler getExePath() takes MION_BIN, then an
   *  installed `@mionkit/pro-bin-compiler`, then the published platform binary. MION_BIN also covers the ESLint
   *  lane, so prefer it when both must match. */
  binary?: string;
  /** RunTypes generated-output root: gitignored modules under `<genDir>/types/`. */
  genDir?: string;
  /** What generated fn entries ship: 'code' (default) | 'both' | 'ts' ('both' as typed `.ts` modules).
   *
   *  ⚠️ EDGE TARGETS MUST USE 'both'. 'code' ships only the compiled fn's source string, which
   *  @mionjs/run-types turns into a function with `new Function` on first use; workerd, Vercel Edge and any CSP
   *  without 'unsafe-eval' refuse that, so initRoutes dies on the first route with "Code generation from
   *  strings disallowed for this context". 'both' emits the live factory ALONGSIDE the string, so nothing is
   *  compiled at runtime and the string is still there for the fetch-metadata middleware to serialize to clients.
   *  It costs bundle size, roughly +30% raw and +15% gzipped.
   *
   *  RunTypes' third mode, 'functions', omits `code` and throws here at config time: mion's client story is
   *  serializing compiled fns to the browser as strings, so an entry with no body cannot cross the wire.
   *  Guaranteeing `code` is what lets `MionTypeFn` type it as required (packages/core/src/types/general.types.ts). */
  emitMode?: 'code' | 'both' | 'ts';
  /** Cache-module grouping, see the runtypes core docs; 'allSingle' throws: one module would carry both sides. */
  moduleMode?: Exclude<TsRuntypesPluginOptions['moduleMode'], typeof MODULE_MODE_ALL_SINGLE>;
  inlineMode?: TsRuntypesPluginOptions['inlineMode'];
  transformMode?: TsRuntypesPluginOptions['transformMode'];
  /** Diagnostic codes to report as warnings instead of halting the build, or `'*'` for all of them. Strict by
   *  default: the RunTypes adapter is scanner-clean, so strict mode is safe monorepo-wide. */
  downgradeErrors?: TsRuntypesPluginOptions['downgradeErrors'];
  /** `'all'` also prints Info findings (a skipped method, a validator on `any`), hidden by default; never changes what stops the build. */
  levels?: TsRuntypesPluginOptions['levels'];
  /** `'lines'` prints one line per finding; the default `'grouped'` prints each message once with its sites. */
  logStyle?: TsRuntypesPluginOptions['logStyle'];
  /** How many mockSamples to generate for a TypeFormat pattern that declares none. Declared mockSamples always
   *  win over generation, and a pattern the generator cannot handle (usually lookarounds) fails the build with
   *  format-sample-generation-failed, asking for explicit mockSamples. */
  patternSampleCount?: TsRuntypesPluginOptions['patternSampleCount'];
  /** How many times to retry sample generation before failing with format-sample-generation-failed; the total budget is
   *  `patternSampleCount * patternSampleRetries`. Raise it for constrained patterns whose draws often miss. */
  patternSampleRetries?: TsRuntypesPluginOptions['patternSampleRetries'];
  /** Derive every route's request size limit from its types (default true): the compiler emits the largest
   *  JSON a bounded type allows and the router refuses anything past it. `false` turns the feature off, so every
   *  route takes its own `maxBodySize` or the platform adapter's number. Maps onto the resolver's
   *  `jsonMaxBytes` option (also settable in tsconfig). */
  derivedPayloadLimits?: boolean;
  /** Send every tuple at full length (default false), the tuple JSON a typed parser that refuses optional and rest
   *  items can read: a missing optional item becomes a marker (`0`, `null` or `false`) and a rest becomes one array
   *  in the last slot. It changes every type id, so a client and its server must share it. Also settable in
   *  tsconfig as `fixedTuples`. */
  fixedTuples?: boolean;
  /** Report every type passed to a run-types function that holds a value with no data form at any depth: a function,
   *  symbol, `Promise`, `RegExp` or binary data (default true). `false` only skips such members, with a warning.
   *  Generated code is the same either way. Also settable in tsconfig as `onlyDataTypes`. */
  onlyDataTypes?: boolean;
  /** Compile preset: 'js' (default) or 'scriptc' (emitMode 'ts', fixedTuples, native guardrails). */
  target?: TsRuntypesPluginOptions['target'];
  /** JS runtime for the pattern-checking sidecar; node and bun are found on PATH, so set this (or
   *  `MION_JS_RUNTIME`) only for another runtime. With no runtime the build fails closed with format-no-js-runtime. */
  jsRuntime?: TsRuntypesPluginOptions['jsRuntime'];
  /** Transform typed mion code inside Vue SFC `<script>` blocks (default true), the script being registered
   *  under a virtual path next to the .vue file and injected before @vitejs/plugin-vue compiles it (see
   *  vite/sfcTransform.ts). Off, a marker call inside an SFC gets no compiled fns and fails at runtime. */
  sfc?: boolean;
}

/** How the client gets each route's metadata and compiled functions. */
export interface MionClientOptions {
  /** 'bundle' (default) bundles every called route; an unseen one is fetched only with client `useFetchMetadata`.
   *  'fetch' gets every route from the server on first use: needs `useFetchMetadata` and server `mionFetchMetadata`. */
  routes?: TsRuntypesPluginOptions['clientRoutes'];
}

/** Resolves the mion resolver binary: explicit option, else @mionjs/bin-compiler getExePath(), which honours
 *  MION_BIN, then an installed `@mionkit/pro-bin-compiler` launcher, then the published platform package.
 *
 *  mion reads NO env var of its own: MION_BIN covers the transform lane and the ESLint lane, which run in
 *  SEPARATE processes, so a mion-side variable could never make the two agree.
 *
 *  ⚠️ No sibling-checkout fallback: the binary VERSION is folded into every typeId, so a locally built binary at
 *  another version silently produces caches that diverge from CI/user installs (the `<typeId>` half of every
 *  `<fnHash>_<typeId>` key stops matching). The same caution applies to MION_BIN. */
export function resolveRtBinary(explicit?: string): string | undefined {
  return explicit; // otherwise @mionjs/bin-compiler getExePath() takes over (MION_BIN → pro launcher → platform binary)
}

export interface MionPresetOptions {
  /** The ONE client + server tsconfig (absolute or vite-root-relative); unset, tsc's upward `tsconfig.json` search. */
  tsConfig?: string;
  client?: MionClientOptions;
  runTypes?: MionRunTypesOptions;
  /** Code built on the plugin: an extension binary's serve flags and the hooks it runs on the plugin's resolver. */
  extensions?: TsRuntypesPluginOptions['extensions'];
}

/** Host hooks (`onSiteFilesChanged`, `onGenerate`) are NOT set here: the vite preset adds them. */
export function toRunTypesOptions(options: MionPresetOptions = {}): TsRuntypesPluginOptions {
  const rt = options.runTypes ?? {};
  // The type says 'code' | 'both' | 'ts', but configs are plain JS/JSON often written by hand.
  if ((rt.emitMode as string) === 'functions') {
    throw new Error(
      `[mion] emitMode: 'functions' is not supported. mion serializes compiled fns to the client as ` +
        `code strings, and 'functions' omits the code, so every client would fail on first validate. ` +
        `Use 'code' (default) or 'both'.`
    );
  }
  if ((rt.moduleMode as string) === MODULE_MODE_ALL_SINGLE) {
    throw new Error(
      `[mion] moduleMode: 'allSingle' is not supported. It puts every type of the program in one module per ` +
        `family, so the client bundle would carry the server's types. Use 'default' or 'allModules'.`
    );
  }
  assertValidClientRoutes(options.client?.routes);
  assertValidTargetOptions(rt.target, rt.emitMode, rt.fixedTuples);
  // Project `references` in the tsconfig are fine: the resolver drops them when building its scan program.
  return {
    binary: resolveRtBinary(rt.binary),
    tsconfig: options.tsConfig,
    clientRoutes: options.client?.routes,
    genDir: rt.genDir,
    emitMode: rt.emitMode,
    moduleMode: rt.moduleMode,
    inlineMode: rt.inlineMode,
    transformMode: rt.transformMode,
    // Strict by default: Error-severity mion diagnostics halt the build, the documented contract. Passed
    // through UNDEFINED when unset, never defaulted, so a tsconfig-only `downgradeErrors` still reaches the
    // host: the echo can only win over an absent option.
    downgradeErrors: rt.downgradeErrors,
    // Undefined when unset, like downgradeErrors, so a tsconfig-only `levels` still reaches the host.
    levels: rt.levels,
    // Undefined when unset, so a tsconfig-only `logStyle` still reaches the host.
    logStyle: rt.logStyle,
    patternSampleCount: rt.patternSampleCount,
    patternSampleRetries: rt.patternSampleRetries,
    jsonMaxBytes: rt.derivedPayloadLimits,
    fixedTuples: rt.fixedTuples,
    onlyDataTypes: rt.onlyDataTypes,
    target: rt.target,
    jsRuntime: rt.jsRuntime,
    extensions: options.extensions,
  };
}
