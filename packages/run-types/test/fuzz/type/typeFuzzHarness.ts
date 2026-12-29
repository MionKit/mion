// Compiles generated typeGen.ts types through `go-daemon --sources ops` into real runtime factories for fuzz oracles.
// Non-serialisable types intentionally emit Error diagnostics and degrade to `alwaysThrow`, so the harness records
// diagnostics and wire outcomes for the runner to pick the right oracle tier.

import path from 'node:path';
import {
  createValidateFn,
  createGetValidationErrorsFn,
  createJsonEncoderFn,
  createJsonDecoderFn,
  createParseFn,
  createJsonParseFn,
  createRemoveUnknownKeysFn,
  createFormatTransformFn,
  type ParseFn,
  type JsonParseFn,
  type RemoveUnknownKeysFn,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {initFromTuple} from '../../../src/runtypes/entryTuple.ts';
import type {GeneratedMockFn, MockCall, MockOptions} from '../../../src/mocking/mockTypes.ts';
import {ResolverClient} from '../../../../devtools/src/core/resolver-client.ts';
import {
  MARKER_PACKAGE_OVERLAY,
  evalEntryModules,
  instantiateRunTypes,
  BIN,
  hasBinary,
} from '../../../../devtools/test/helpers/inline.ts';
import {Severity, type Diagnostic, type Site} from '../../../../devtools/src/core/protocol.ts';
import {stripTypeScript} from '../../../../devtools/test/helpers/typedEmit.ts';
import {mkdirSync, mkdtempSync, symlinkSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {FIXTURE_SITES, VALIDATE_DATA_ONLY, renderSite, siteFactories} from '../core/fnSites.ts';
import {renderGenerated, describeType, type GeneratedType} from '../core/typeGen.ts';
import type {FuzzTarget} from '../value/fuzzOracle.ts';

export {hasBinary, BIN};

const REPO_ROOT = path.resolve(__dirname, '../../../..');
const FIXTURE = 'g.ts';

const PACKAGE_ROOT = path.resolve(__dirname, '../../..');

/** A fresh run dir where `@mionjs/run-types` resolves to this package, for the strictest type check. **/
export function makeTypeCheckDir(prefix: string): string {
  const runDir = mkdtempSync(path.join(tmpdir(), prefix));
  const scope = path.join(runDir, 'node_modules', '@mionjs');
  mkdirSync(scope, {recursive: true});
  symlinkSync(PACKAGE_ROOT, path.join(scope, 'run-types'), 'dir');
  return runDir;
}

/** Rewrites a served module's virtual specifiers to the on-disk `.ts` layout under one run dir. **/
export function onDisk(name: string, source: string): string {
  return source.replace(/from 'rtmod:\/([^']+)\.js'/g, (_match, target: string) => {
    let relative = path.posix.relative(path.posix.dirname(name), target);
    if (!relative.startsWith('.')) relative = `./${relative}`;
    return `from '${relative}.ts'`;
  });
}

/** Writes a typed module under `dir` for the type check; an entry module also comes back as JS, ready to eval. **/
export function writeTypedModule(dir: string, name: string, code: string): string | null {
  const file = path.join(dir, `${name}.ts`);
  mkdirSync(path.dirname(file), {recursive: true});
  writeFileSync(file, onDisk(name, code));
  if (name.startsWith('t/') || name.startsWith('w/') || name.startsWith('c/')) return null;
  return stripTypeScript(code)
    .replace(/^import type [^\n]*\n/gm, '')
    .replace(/export const (__rt_[\w$]+)\s*=/g, 'export const $1=');
}

/** `mock` is the REAL product mock (nonDataTypes on), the behaviour tier's value source, so it is not in FN_KEYS. **/
export type WiredFns = Partial<
  Pick<
    FuzzTarget,
    'validate' | 'getValidationErrors' | 'jsonEncode' | 'jsonDecode' | 'compactEncode' | 'compactDecode' | 'mock'
  > & {
    mutateEncode: FuzzTarget['jsonEncode'];
    mutateDecode: FuzzTarget['jsonDecode'];
    parseClone: ParseFn;
    parseCloneStrict: ParseFn;
    parseCloneUnionKeys: ParseFn;
    parseMutate: ParseFn;
    parseMutateStrict: ParseFn;
    parseMutateUnionKeys: ParseFn;
    parseCompact: ParseFn;
    parseCompactUnionKeys: ParseFn;
    jsonParseClone: JsonParseFn;
    jsonParseCloneStrict: JsonParseFn;
    jsonParseCloneUnionKeys: JsonParseFn;
    jsonParseMutate: JsonParseFn;
    jsonParseMutateStrict: JsonParseFn;
    jsonParseMutateUnionKeys: JsonParseFn;
    jsonParseCompact: JsonParseFn;
    jsonParseCompactUnionKeys: JsonParseFn;
    removeUnknownKeys: RemoveUnknownKeysFn;
    validateStrict: FuzzTarget['validate'];
    validateUnionKeys: FuzzTarget['validate'];
    removeUnknownKeysShared: RemoveUnknownKeysFn;
    removeUnknownKeysRefuse: RemoveUnknownKeysFn;
    formatTransform: (value: unknown) => unknown;
    /** The mock with every optional member drawn, so D3 sees the members a plain mock may leave out. **/
    mockFull: FuzzTarget['mock'];
    /** A mock with the options of the call. **/
    mockWith: (options: Partial<MockOptions>) => unknown;
    /** `createValidateFn<DataOnly<T>>()`, which D4 holds against `validate`. **/
    validateDataOnly: FuzzTarget['validate'];
  }
>;

type FnKey = Exclude<keyof WiredFns, 'mock' | 'mockFull' | 'mockWith'>;
type FnFactory = (value: undefined, options: undefined, tuple: never) => unknown;

/** Entry-tuple tag to the function it builds and its factory. **/
const WIRED_BY_TAG: Partial<Record<string, [FnKey, FnFactory]>> = {
  val: ['validate', createValidateFn as FnFactory],
  verr: ['getValidationErrors', createGetValidationErrorsFn as FnFactory],
  jeCL: ['jsonEncode', createJsonEncoderFn as FnFactory],
  jdCL: ['jsonDecode', createJsonDecoderFn as FnFactory],
  jeCO: ['compactEncode', createJsonEncoderFn as FnFactory],
  jdCO: ['compactDecode', createJsonDecoderFn as FnFactory],
  jeMU: ['mutateEncode', createJsonEncoderFn as FnFactory],
  jdMU: ['mutateDecode', createJsonDecoderFn as FnFactory],
  prs: ['parseClone', createParseFn as FnFactory],
  prst: ['parseCloneStrict', createParseFn as FnFactory],
  pruk: ['parseCloneUnionKeys', createParseFn as FnFactory],
  prm: ['parseMutate', createParseFn as FnFactory],
  prmt: ['parseMutateStrict', createParseFn as FnFactory],
  prmk: ['parseMutateUnionKeys', createParseFn as FnFactory],
  prc: ['parseCompact', createParseFn as FnFactory],
  prck: ['parseCompactUnionKeys', createParseFn as FnFactory],
  jpCL: ['jsonParseClone', createJsonParseFn as FnFactory],
  jpCLS: ['jsonParseCloneStrict', createJsonParseFn as FnFactory],
  jpCLU: ['jsonParseCloneUnionKeys', createJsonParseFn as FnFactory],
  jpMU: ['jsonParseMutate', createJsonParseFn as FnFactory],
  jpMUS: ['jsonParseMutateStrict', createJsonParseFn as FnFactory],
  jpMUU: ['jsonParseMutateUnionKeys', createJsonParseFn as FnFactory],
  jpCO: ['jsonParseCompact', createJsonParseFn as FnFactory],
  jpCOU: ['jsonParseCompactUnionKeys', createJsonParseFn as FnFactory],
  ruk: ['removeUnknownKeys', createRemoveUnknownKeysFn as FnFactory],
  vst: ['validateStrict', createValidateFn as FnFactory],
  vuk: ['validateUnionKeys', createValidateFn as FnFactory],
  ruks: ['removeUnknownKeysShared', createRemoveUnknownKeysFn as FnFactory],
  rukr: ['removeUnknownKeysRefuse', createRemoveUnknownKeysFn as FnFactory],
  // The option-less families take the tuple second.
  fmt: ['formatTransform', ((_value, _options, tuple) => createFormatTransformFn(undefined, tuple)) as FnFactory],
};

/** The compiled functions every fixture has a call site for; the second `val` site is the DataOnly one. **/
const WIRED: [FnKey, FnFactory][] = [
  ...(Object.values(WIRED_BY_TAG) as [FnKey, FnFactory][]),
  ['validateDataOnly', createValidateFn as FnFactory],
];
export const FN_KEYS: FnKey[] = WIRED.map(([key]) => key);

type FnSites = Partial<Record<FnKey, {site: Site; tuple: readonly unknown[]}>>;

export interface CompiledType {
  gen: GeneratedType;
  title: string;
  source: string;
  // --- resolver / emit observations ---
  diagnostics: Diagnostic[];
  errorDiagnostics: Diagnostic[];
  warningDiagnostics: Diagnostic[];
  sites: Site[];
  fnSiteCount: number;
  reflectionSiteCount: number;
  entryModuleCount: number;
  resolverError?: string;
  evalError?: string;
  // --- factory wiring ---
  /** The factories that materialised without throwing. **/
  wired: WiredFns;
  /** Per-family controlled wire failures (alwaysThrow factories may throw). **/
  wireErrors: Partial<Record<keyof WiredFns, string>>;
  /** The line of each function's call site in `source`, where its diagnostics are reported. **/
  siteLines: Partial<Record<keyof WiredFns, number>>;
  /** The reflection ids of `createMockDataFn<T>()` and `getRunTypeId<DataOnly<T>>()`. **/
  reflectionIds: {type?: string; dataOnly?: string};
  /** The generated modules by name, as the resolver served them. **/
  entryModules: Record<string, string>;
  /** Set when the build served a generated mock for T: `runs` counts how often `mock` and `mockFull` called it. **/
  generatedMock?: {runs: number};
  /** Each wired function's cache key, which names its module. **/
  fnCacheKeys: Partial<Record<keyof WiredFns, string>>;
}

export function openClient(emitMode: 'both' | 'ts' = 'both', fixedTuples = false, target?: 'scriptc'): ResolverClient {
  if (!hasBinary()) throw new Error(`mion binary not built: ${BIN}`);
  // Generated types hold non-data members on purpose, so `onlyDataTypes` is off.
  return new ResolverClient(BIN, REPO_ROOT, '', {
    serverMode: true,
    emitMode,
    fixedTuples,
    onlyDataTypes: false,
    ...(target ? {target} : {}),
  });
}

/** The generated modules for a fixture, without evaluating or wiring them. **/
export async function generateModules(
  client: ResolverClient,
  source: string
): Promise<{modules: Record<string, string>; errors: Diagnostic[]}> {
  await client.setSources({...MARKER_PACKAGE_OVERLAY, [FIXTURE]: source});
  const resp = await client.scanFiles([FIXTURE], {includeEntryModules: true});
  return {modules: resp.entryModules ?? {}, errors: (resp.diagnostics ?? []).filter((d) => d.severity === Severity.Error)};
}

/** Seeded, so every build draws the same samples for a pattern: the process keeps the first run type of an id. **/
export const SEEDED_MOCK = 'createMockDataFn<T>(undefined, {mock: {seed: 1}});';

/** One call site per family, then the T and DataOnly<T> reflection sites: compileType tells them apart by order.
 *  The T one is a mock site, so the build also loads what a mock of T needs. **/
export function renderFixture(gen: GeneratedType, dataOnly: {name: string; decl?: string} = {name: 'DataOnly'}): string {
  const {decls, rootExpr} = renderGenerated(gen);
  return `import {
  ${siteFactories(FIXTURE_SITES).join(',\n  ')},
  getRunTypeId,
  type DataOnly,
} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
${decls}${dataOnly.decl ? `\n${dataOnly.decl}` : ''}
type T = ${rootExpr};
${FIXTURE_SITES.map((site) => `${renderSite(site)};`).join('\n')}
${SEEDED_MOCK}
${renderSite(VALIDATE_DATA_ONLY, dataOnly.name)};
getRunTypeId<${dataOnly.name}<T>>();
`;
}

/** Never throws: every failure mode is captured on the result. **/
export async function compileType(
  client: ResolverClient,
  gen: GeneratedType,
  dataOnly: {name: string; decl?: string} = {name: 'DataOnly'}
): Promise<CompiledType> {
  const source = renderFixture(gen, dataOnly);
  const title = describeType(gen);
  const base: CompiledType = {
    gen,
    title,
    source,
    diagnostics: [],
    errorDiagnostics: [],
    warningDiagnostics: [],
    sites: [],
    fnSiteCount: 0,
    reflectionSiteCount: 0,
    entryModuleCount: 0,
    wired: {},
    wireErrors: {},
    siteLines: {},
    reflectionIds: {},
    entryModules: {},
    fnCacheKeys: {},
  };

  let resp;
  try {
    await client.setSources({...MARKER_PACKAGE_OVERLAY, [FIXTURE]: source});
    resp = await client.scanFiles([FIXTURE], {includeEntryModules: true});
  } catch (err) {
    return {...base, resolverError: errMsg(err)};
  }

  const diagnostics = resp.diagnostics ?? [];
  const sites = resp.sites ?? [];
  // Source order tells the two `val` sites and the two reflection sites apart.
  const fnSites = sites.filter((site) => site.fnId).sort((left, right) => left.pos - right.pos);
  const reflectionSites = sites.filter((site) => !site.fnId).sort((left, right) => left.pos - right.pos);
  const entryModules = resp.entryModules ?? {};
  const partial: CompiledType = {
    ...base,
    diagnostics,
    errorDiagnostics: diagnostics.filter((d) => d.severity === Severity.Error),
    // A dropped member is Info, and the oracles only care that something was dropped.
    warningDiagnostics: diagnostics.filter((d) => d.severity === Severity.Warning || d.severity === Severity.Info),
    sites,
    fnSiteCount: fnSites.length,
    reflectionSiteCount: reflectionSites.length,
    entryModuleCount: Object.keys(entryModules).length,
    entryModules,
  };

  // Evaluating catches invalid-JS emit, instantiateRunTypes catches dangling refs; either throwing is a finding.
  let tuples: Record<string, readonly unknown[]>;
  try {
    tuples = evalEntryModules(entryModules);
    instantiateRunTypes(tuples);
  } catch (err) {
    return {...partial, evalError: errMsg(err)};
  }

  // An alwaysThrow factory may throw a controlled error here: record it per family, the runner decides if it is expected.
  const byKey = classifyFnSites(fnSites, tuples);
  const wired: WiredFns = {};
  const wireErrors: CompiledType['wireErrors'] = {};
  const siteLines: CompiledType['siteLines'] = {};
  // Site positions are UTF-8 byte offsets; lines break where TypeScript's do.
  const sourceBytes = Buffer.from(source, 'utf8');
  for (const [key, {site}] of Object.entries(byKey) as [FnKey, {site: Site}][]) {
    siteLines[key] = sourceBytes
      .subarray(0, site.pos)
      .toString('utf8')
      .split(/\r\n|[\n\r\u2028\u2029]/).length;
  }
  for (const [key, factory] of WIRED) {
    wire(wired, wireErrors, key, () => factory(undefined, undefined, byKey[key]?.tuple as never) as never);
  }
  const reflectionIds = {type: reflectionSites[0]?.id, dataOnly: reflectionSites[1]?.id};
  const fnCacheKeys: CompiledType['fnCacheKeys'] = {};
  for (const [key, {tuple}] of Object.entries(byKey) as [FnKey, {tuple: readonly unknown[]}][])
    fnCacheKeys[key] = tuple[3] as string;

  // Pass the reflection entry tuple as the plugin does: the function factories' caches never link the reflection graph.
  // nonDataTypes:true makes the value carry the stripped members, so the encoders exercise their drop / fail paths.
  const reflectionId = reflectionSites[0]?.id;
  const reflectionTuple = reflectionId !== undefined ? tuples[reflectionId] : undefined;
  let generatedMock: CompiledType['generatedMock'];
  if (reflectionId !== undefined && reflectionTuple !== undefined) {
    const counter = countGeneratedMock(reflectionId, reflectionTuple, tuples);
    generatedMock = counter?.generatedMock;
    wire(wired, wireErrors, 'mock', () => {
      const mockFn = createMockDataFn(undefined, {mock: {nonDataTypes: true}}, reflectionTuple as never);
      return (() => mockFn()) as WiredFns['mock'];
    });
    wire(wired, wireErrors, 'mockFull', () => {
      const mockFn = createMockDataFn(undefined, {mock: {nonDataTypes: true, optionalProbability: 1}}, reflectionTuple as never);
      return (() => mockFn()) as WiredFns['mockFull'];
    });
    counter?.restore();
    wire(wired, wireErrors, 'mockWith', () => {
      // Without nonDataTypes a promise of non-data rejects later, with nobody waiting for it.
      const mockFn = createMockDataFn(undefined, {mock: {nonDataTypes: true}}, reflectionTuple as never);
      return (options) => mockFn({mock: options});
    });
  }

  return {...partial, wired, wireErrors, siteLines, reflectionIds, fnCacheKeys, generatedMock};
}

/** Counts the root calls of T's generated mock in every mock function created before `restore`: the registry outlives
 *  one type, so the wrapper must not stay. Undefined when the build served none. **/
function countGeneratedMock(
  typeId: string,
  typeTuple: readonly unknown[],
  tuples: Record<string, readonly unknown[]>
): {generatedMock: {runs: number}; restore: () => void} | undefined {
  // A kind with no generated mock leaves a stub, whose first place is a number.
  if (!Object.entries(tuples).some(([key, tuple]) => tuple[0] === 'mk' && key.endsWith(`_${typeId}`))) return undefined;
  const generatedMock = {runs: 0};
  let entry: ReturnType<ReturnType<typeof getRTUtils>['findRTForType']>;
  try {
    initFromTuple(typeTuple);
    entry = getRTUtils().findRTForType('mk', typeId);
  } catch {
    // Building the mock below fails the same way, and that failure is recorded.
  }
  // Served but not found: `runs` stays 0, which the runner reports.
  if (!entry) return {generatedMock, restore: () => {}};
  const original = entry.fn as GeneratedMockFn;
  entry.fn = (call: MockCall) => {
    generatedMock.runs++;
    return original(call);
  };
  return {generatedMock, restore: () => void (entry.fn = original)};
}

function wire<K extends keyof WiredFns>(
  wired: WiredFns,
  errs: CompiledType['wireErrors'],
  key: K,
  build: () => WiredFns[K]
): void {
  try {
    wired[key] = build();
  } catch (err) {
    errs[key] = errMsg(err);
  }
}

function classifyFnSites(fnSites: Site[], tuples: Record<string, readonly unknown[]>): FnSites {
  const out: FnSites = {};
  for (const site of fnSites) {
    const tuple = tuples[`${site.fnId}_${site.id}`];
    const tagged = tuple && typeof tuple[0] === 'string' ? WIRED_BY_TAG[tuple[0]]?.[0] : undefined;
    const key = tagged === 'validate' && out.validate ? 'validateDataOnly' : tagged;
    if (key) out[key] = {site, tuple};
  }
  return out;
}

function errMsg(err: unknown): string {
  return err instanceof Error ? err.message : String(err);
}
