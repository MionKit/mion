// Runtime chain equals build chain: one router shape is written as source into a temp project inside this package
// (so `@mionjs/router` resolves), the real `mion compile` emits its JS and `<genDir>/api/chain.json` once, the JS is
// loaded in a fresh module graph, and the router's public getters are compared with the file.

import fs from 'node:fs';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {vi} from 'vitest';
import {getRoutePath, HandlerType} from '@mionjs/core';

const PACKAGE_DIR = path.resolve(__dirname, '../..');
const REPO_ROOT = path.resolve(PACKAGE_DIR, '../..');
export const BIN = path.join(REPO_ROOT, 'mion-bin', 'mion');
/** Gitignored; every project is removed once its case ran. */
const GEN_ROOT = path.join(__dirname, 'gen');

export const hasBinary = (): boolean => fs.existsSync(BIN);

// ####### the file's one declared type #######

export type LooseSlot = {slot: 'rawRequest' | 'rawResponse' | 'context'; text: string};
export type ChainOptions = {[key: string]: string | number | boolean | ChainOptions};

interface MemberCommon {
  type: number;
  pointer: string[];
  nestLevel: number;
  internal: boolean;
  isAsync: boolean;
  isPublic: boolean;
  onDemand: boolean;
  handlerParams: number;
  returnsError: boolean;
  loose: LooseSlot[];
  options: ChainOptions;
  widenedOptions: string[];
}
export interface RawMemberRow extends MemberCommon {
  rawRequestType: 'none' | 'class' | 'loose';
  rawResponseType: 'none' | 'class' | 'loose';
}
export interface TypedMemberRow extends MemberCommon {
  paramsId: string | null;
  returnId: string | null;
  headersId: string | null;
  paramsCount: number;
  paramsRequired: number;
  paramNames: string[];
  paramsRest: boolean;
  hasReturnData: boolean;
  headerNames: string[];
  returnHeaderNames: string[];
  paramsJsonMaxBytes: number | null;
}
export type MemberRow = RawMemberRow | TypedMemberRow;
export interface RouteRow {
  path: string | null;
  routeIndex: number;
  methods: string[];
  declaredBodySize: number | null;
}
export interface RouterRow {
  file: string;
  complete: boolean;
  router: {
    basePath: string | null;
    suffix: string | null;
    pathTransform: boolean;
    sharedDataFactory: boolean;
    alwaysAwait: boolean | null;
    maxBodySizeFactor: number | null;
    releaseRawBody: boolean | null;
    widened: string[];
    sharedLoose: boolean;
  };
  start: string[];
  end: string[];
  members: Record<string, MemberRow>;
  routes: Record<string, RouteRow>;
  notFound: Record<string, string[]>;
  unproven: {code: string; id: string; reason: string}[];
}
/** The whole of chain.json: a consumer can copy this type. */
export interface ChainFile {
  kind: 'chain';
  version: 1;
  routers: RouterRow[];
}

// ####### the strict reader: a missing or extra key fails #######

type Check = (value: unknown, at: string) => void;
const fail = (at: string, what: string): never => {
  throw new Error(`chain.json ${at}: ${what}`);
};
const isString: Check = (value, at) => typeof value !== 'string' && fail(at, 'not a string');
const isNumber: Check = (value, at) => typeof value !== 'number' && fail(at, 'not a number');
const isBool: Check = (value, at) => typeof value !== 'boolean' && fail(at, 'not a boolean');
const nullable =
  (check: Check): Check =>
  (value, at) =>
    value !== null && check(value, at);
const oneOf =
  (...values: string[]): Check =>
  (value, at) =>
    !values.includes(value as string) && fail(at, `not one of ${values.join(', ')}`);
const list =
  (check: Check): Check =>
  (value, at) => {
    if (!Array.isArray(value)) fail(at, 'not a list');
    (value as unknown[]).forEach((item, i) => check(item, `${at}[${i}]`));
  };
const record =
  (check: Check): Check =>
  (value, at) => {
    if (typeof value !== 'object' || value === null || Array.isArray(value)) fail(at, 'not a record');
    for (const [key, item] of Object.entries(value as object)) check(item, `${at}.${key}`);
  };
const exact =
  (shape: Record<string, Check>): Check =>
  (value, at) => {
    if (typeof value !== 'object' || value === null || Array.isArray(value)) fail(at, 'not an object');
    const keys = Object.keys(value as object).sort();
    const want = Object.keys(shape).sort();
    if (keys.join() !== want.join()) fail(at, `keys [${keys}] are not [${want}]`);
    for (const key of want) shape[key]((value as Record<string, unknown>)[key], `${at}.${key}`);
  };
const optionValue: Check = (value, at) =>
  typeof value === 'object'
    ? record(optionValue)(value, at)
    : ['string', 'number', 'boolean'].includes(typeof value) || fail(at, 'not an option');

const memberCommon = {
  type: isNumber,
  pointer: list(isString),
  nestLevel: isNumber,
  internal: isBool,
  isAsync: isBool,
  isPublic: isBool,
  onDemand: isBool,
  handlerParams: isNumber,
  returnsError: isBool,
  loose: list(exact({slot: oneOf('rawRequest', 'rawResponse', 'context'), text: isString})),
  options: record(optionValue),
  widenedOptions: list(isString),
};
const rawParam = oneOf('none', 'class', 'loose');
const rawMember = exact({...memberCommon, rawRequestType: rawParam, rawResponseType: rawParam});
const typedMember = exact({
  ...memberCommon,
  paramsId: nullable(isString),
  returnId: nullable(isString),
  headersId: nullable(isString),
  paramsCount: isNumber,
  paramsRequired: isNumber,
  paramNames: list(isString),
  paramsRest: isBool,
  hasReturnData: isBool,
  headerNames: list(isString),
  returnHeaderNames: list(isString),
  paramsJsonMaxBytes: nullable(isNumber),
});
const member: Check = (value, at) =>
  ((value as {type?: unknown})?.type === HandlerType.rawMiddleware ? rawMember : typedMember)(value, at);
const routerRow = exact({
  file: isString,
  complete: isBool,
  router: exact({
    basePath: nullable(isString),
    suffix: nullable(isString),
    pathTransform: isBool,
    sharedDataFactory: isBool,
    alwaysAwait: nullable(isBool),
    maxBodySizeFactor: nullable(isNumber),
    releaseRawBody: nullable(isBool),
    widened: list(isString),
    sharedLoose: isBool,
  }),
  start: list(isString),
  end: list(isString),
  members: record(member),
  routes: record(
    exact({path: nullable(isString), routeIndex: isNumber, methods: list(isString), declaredBodySize: nullable(isNumber)})
  ),
  notFound: record(list(isString)),
  unproven: list(exact({code: isString, id: isString, reason: isString})),
});
const chainFile = exact({
  kind: oneOf('chain'),
  version: (value, at) => value !== 1 && fail(at, 'not version 1'),
  routers: list(routerRow),
});

/** Reads chain.json through the one declared type; throws on any shape drift. */
export function readChainFile(text: string): ChainFile {
  const parsed: unknown = JSON.parse(text);
  chainFile(parsed, '$');
  return parsed as ChainFile;
}

// ####### building one shape #######

export interface Shape {
  name: string;
  /** Source files under src/, the router module is `routes.ts`. */
  files: Record<string, string>;
  /** Extra tsconfig compiler options, e.g. a non-strict project. */
  compilerOptions?: Record<string, unknown>;
  /** `mion compile --emit-mode`, e.g. `static` for a native build. */
  emitMode?: 'static';
}

export interface Built {
  dir: string;
  chainText: string;
  chain: ChainFile;
  manifest: {methods: Record<string, {middlewareIds?: string[]}>} | undefined;
  diagnostics: string;
  manifestText: string | undefined;
}

/** Writes the shape as a project and runs the real `mion compile` once. */
export function buildShape(shape: Shape): Built {
  const dir = path.join(GEN_ROOT, shape.name);
  fs.rmSync(dir, {recursive: true, force: true});
  fs.mkdirSync(path.join(dir, 'src'), {recursive: true});
  const compilerOptions = {
    noEmit: false,
    rootDir: 'src',
    outDir: 'dist',
    declaration: false,
    sourceMap: false,
    ...shape.compilerOptions,
  };
  fs.writeFileSync(
    path.join(dir, 'tsconfig.json'),
    JSON.stringify({extends: '../../../../tsconfig.json', compilerOptions, include: ['src']})
  );
  for (const [rel, source] of Object.entries(shape.files)) fs.writeFileSync(path.join(dir, 'src', rel), source);
  const emitMode = shape.emitMode ? ['--emit-mode', shape.emitMode] : [];
  const result = spawnSync(BIN, ['compile', '--cwd', dir, '--tsconfig', 'tsconfig.json', '--gen-dir', 'gen-mion', ...emitMode], {
    encoding: 'utf8',
  });
  if (result.status !== 0) {
    fs.rmSync(dir, {recursive: true, force: true});
    throw new Error(`mion compile failed for ${shape.name}:\n${result.stdout}\n${result.stderr}`);
  }
  const apiDir = path.join(dir, 'gen-mion', 'api');
  const chainText = fs.readFileSync(path.join(apiDir, 'chain.json'), 'utf8');
  const manifestPath = path.join(apiDir, 'manifest.json');
  const manifestText = fs.existsSync(manifestPath) ? fs.readFileSync(manifestPath, 'utf8') : undefined;
  return {
    dir,
    chainText,
    chain: readChainFile(chainText),
    manifestText,
    manifest: manifestText ? JSON.parse(manifestText) : undefined,
    diagnostics: `${result.stdout}\n${result.stderr}`,
  };
}

export function removeShape(built: Built | undefined): void {
  if (built) fs.rmSync(built.dir, {recursive: true, force: true});
}

// ####### the runtime dump #######

type Router = typeof import('@mionjs/router');
type AnyExecutable =
  | NonNullable<ReturnType<Router['getAnyExecutable']>>
  | NonNullable<ReturnType<Router['getNotFoundExecutionChain']>>['methods'][number];

export interface RuntimeDump {
  router: Router;
  /** What the module threw at start, when the runtime refuses the routes. */
  thrown?: Error;
}

/** Loads the emitted JS in a fresh module graph, so each shape starts from a new router. */
export async function loadShape(built: Built): Promise<RuntimeDump> {
  vi.resetModules();
  const router = (await import('@mionjs/router')) as Router;
  try {
    await import(path.join(built.dir, 'dist', 'routes.js'));
  } catch (error) {
    return {router, thrown: error as Error};
  }
  return {router};
}

// ####### the compare #######

/** Every difference between the runtime router and one chain.json entry, as readable lines. */
export function compareChains(runtime: Router, row: RouterRow, manifest: Built['manifest']): string[] {
  const diffs: string[] = [];
  const same = (what: string, actual: unknown, expected: unknown) => {
    if (JSON.stringify(actual) !== JSON.stringify(expected))
      diffs.push(`${what}: runtime ${JSON.stringify(actual)}, chain.json ${JSON.stringify(expected)}`);
  };
  // an unproven start or end list leaves the lists, and every chain holding them, out of the file
  const listsProven = !row.unproven.some((entry) => entry.code === 'static-chain-global-middlewares-unproven');
  if (listsProven) {
    same(
      'start',
      runtime.startMiddlewares.map((method) => method.id),
      row.start
    );
    same(
      'end',
      runtime.endMiddlewares.map((method) => method.id),
      row.end
    );
  }
  const ids = [...new Set([...runtime.getAllExecutablesIds(), ...Object.keys(row.notFound)])].sort();
  const builtIds = Object.keys(row.members).sort();
  if (row.complete) same('member ids', ids, builtIds);
  else for (const id of builtIds) if (!ids.includes(id)) diffs.push(`member ${id}: chain.json lists a member the runtime lacks`);
  for (const id of ids) {
    const executable = runtime.getAnyExecutable(id) ?? runtime.getNotFoundExecutionChain(id)?.methods[0];
    const built = row.members[id];
    if (!executable || !built) continue;
    compareMember(id, executable, built, same, runtime.isPublicExecutable);
  }
  const options = runtime.getRouterOptions();
  for (const id of ids) {
    const route = runtime.getRouteExecutable(id);
    if (!route) continue;
    const chain = runtime.getRouteExecutionChain(getRoutePath(route.pointer, options));
    const built = row.routes[id];
    if (!chain) {
      diffs.push(`route ${id}: no runtime chain`);
      continue;
    }
    if (!built) {
      if (row.complete) diffs.push(`route ${id}: missing from chain.json`);
      continue;
    }
    same(
      `route ${id} methods`,
      chain.methods.map((method) => method.id),
      built.methods
    );
    same(`route ${id} routeIndex`, chain.routeIndex, built.routeIndex);
    same(`route ${id} declaredBodySize`, chain.declaredBodySize ?? null, built.declaredBodySize);
    if (built.path !== null) same(`route ${id} path`, chain.path, built.path);
    if (manifest?.methods[id]) {
      same(
        `route ${id} middlewareIds (set; the second side is manifest.json)`,
        [...(route.middlewareIds ?? [])].sort(),
        [...(manifest.methods[id].middlewareIds ?? [])].sort()
      );
    }
  }
  for (const id of Object.keys(row.routes))
    if (!runtime.getRouteExecutable(id)) diffs.push(`route ${id}: chain.json lists a route the runtime lacks`);
  for (const [id, methods] of Object.entries(row.notFound)) {
    if (!listsProven) break;
    same(
      `notFound ${id}`,
      runtime.getNotFoundExecutionChain(id)?.methods.map((method) => method.id),
      methods
    );
  }
  return diffs;
}

/** `handler.length` stops at a default value or a rest parameter, so it is compared only without either. */
function plainLength(handler: (...args: never[]) => unknown): number | undefined {
  const source = handler.toString();
  const head = source.slice(0, source.indexOf(')') + 1);
  if (head.includes('=') || head.includes('...')) return undefined;
  return handler.length;
}

function compareMember(
  id: string,
  executable: AnyExecutable,
  built: MemberRow,
  same: (what: string, actual: unknown, expected: unknown) => void,
  isPublicExecutable: Router['isPublicExecutable']
) {
  const at = `member ${id}`;
  same(`${at} type`, executable.type, built.type);
  same(`${at} pointer`, executable.pointer, built.pointer);
  same(`${at} nestLevel`, executable.nestLevel, built.nestLevel);
  if (!built.widenedOptions.includes('alwaysRun'))
    same(`${at} alwaysRun`, executable.alwaysRun, built.options.alwaysRun ?? false);
  const length = plainLength(executable.handler as (...args: never[]) => unknown);
  if (length !== undefined) same(`${at} handlerParams`, length, built.handlerParams);
  if (executable.type === HandlerType.rawMiddleware) {
    // the runtime reads a raw member's async flag off `AsyncFunction`, the build off its type: they differ only for
    // a plain function typed to return a promise, which the runtime reads as sync until its first run
    const typedAsyncPlainFn = built.isAsync && executable.handler.constructor?.name !== 'AsyncFunction';
    same(`${at} isAsync`, executable.isAsync, typedAsyncPlainFn ? false : built.isAsync);
    same(`${at} isPublic`, false, built.isPublic);
    return;
  }
  const typed = built as TypedMemberRow;
  same(`${at} isAsync`, executable.isAsync, built.isAsync);
  same(`${at} hasReturnData`, executable.hasReturnData, typed.hasReturnData);
  same(`${at} paramsCount`, executable.paramsCount, typed.paramsCount);
  same(`${at} paramNames`, executable.paramNames, typed.paramNames);
  same(`${at} paramsRest`, executable.paramsRest === true, typed.paramsRest);
  if (typed.paramsId !== null) same(`${at} paramsId`, executable.paramsJitHash, typed.paramsId);
  if (typed.returnId !== null) same(`${at} returnId`, executable.returnJitHash, typed.returnId);
  same(`${at} headerNames`, executable.headersParam?.headerNames ?? [], typed.headerNames);
  same(`${at} parser`, (executable.options as {parser?: unknown}).parser, built.options.parser);
  same(`${at} sanitizeParams`, (executable.options as {sanitizeParams?: unknown}).sanitizeParams, built.options.sanitizeParams);
  same(`${at} isPublic`, isPublicExecutable(executable), typed.isPublic);
}
