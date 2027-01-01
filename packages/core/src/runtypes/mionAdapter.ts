/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {getRunTypeId, RunTypeKind} from '@mionjs/run-types';
import {FAMILY_TAG_TO_FN_KEY, getRTFunction, getRTUtils} from '@mionjs/run-types/runtime';
import {getRunType} from '@mionjs/run-types';
import type {GetValidationErrorsFn, InjectRunTypeId, RunType, RunTypeKindValue, ValidateFn} from '@mionjs/run-types';
import type {FnHashKey} from '@mionjs/run-types/runtime';
import {buildPureFnFactoryFromCode} from '@mionjs/run-types/runtime';
import {getJitFnHashes} from '../routerUtils.ts';
import {PARSE_MODES, type ParseModeRow} from '../constants.ts';
import type {
  AnyFn,
  MionTypeFn,
  CompiledFnData,
  JitCompiledFunctions,
  JitFunctionsHashes,
  JsonEncodeFn,
  ParamsJitFunctions,
  ParserStrategy,
  PureFnsDataCache,
} from '../types/general.types.ts';
import type {CompiledPureFunction} from '../types/pureFunctions.types.ts';
import type {AbsentMarker, ParamsAbsentMarkers} from '../types/method.types.ts';

// ############# mion <-> mion adapter #############
// Turns the marker payloads the devtools plugin fills at build time into the JitCompiledFunctions / reflection
// shapes the router already consumes, so dispatch and JSON round trip code stay untouched.

/** The VOCABULARY of fn keys a route marker may name; the helpers pick which ones each call requests from its
 *  `parser`. Order is irrelevant, the payload is projected by fn key.
 *  ⚠️ Helper signatures must spell the marker out as InjectTypeFnArgs<T, 'validate', …>: the scanner does not
 *  recognize a local alias over it (verified 2026-07-11). */
export const MION_FN_KEYS = [
  'validate',
  'validationErrors',
  // One validate pair per parser strategy; PARSE_MODES picks which pair a route requests.
  'validateUnionKeys',
  'validationErrorsUnionKeys',
  'validateStrict',
  'validationErrorsStrict',
  'formatTransform',
  'prepareForJsonClone',
  'prepareForJsonMutate',
  'compactForJson',
  'restoreFromJsonMutate',
  'restoreFromJsonClone',
  'compactFromJson',
  'parseCloneUnionKeys',
  'parseMutate',
  'parseMutateStrict',
  'parseCompactUnionKeys',
] as const satisfies readonly FnHashKey[];

/** An entry carries the SHORT family tag (tuple slot 0, or `familyTag` in emitMode ts), a marker the readable key.
 *  No positional contract: the array only holds the families the strategy asked for. */
function byFnKey(injected: unknown[]): Partial<Record<FnHashKey, unknown>> {
  const out: Record<string, unknown> = {};
  for (const tuple of injected) {
    if (typeof tuple !== 'object' || tuple === null) continue;
    const tag: unknown = Array.isArray(tuple) ? tuple[0] : (tuple as {familyTag?: unknown}).familyTag;
    if (typeof tag !== 'string') continue;
    // An unmapped tag is a composite (jeCL, jdCL, …) or build skew, kept as-is so the checks below report it.
    out[FAMILY_TAG_TO_FN_KEY[tag as keyof typeof FAMILY_TAG_TO_FN_KEY] ?? tag] = tuple;
  }
  return out as Partial<Record<FnHashKey, unknown>>;
}

/** An id slot holds the entry the build injected, or an id string forwarded by a wrapper. */
type InjectedId = InjectRunTypeId<unknown> | string;

/** Injected marker payloads stashed on a route/middleware definition by the factory helpers. */
export interface RtMarkerPayload {
  paramsFns?: unknown;
  returnFns?: unknown;
  paramsId?: InjectedId;
  returnId?: InjectedId;
  /** Id of a build-time `true`/`false` literal: whether the handler answers with a promise.
   *  `returnId` is the AWAITED type, so it cannot answer this. */
  isAsyncId?: InjectedId;
  /** Id of the handler's `[params, return]` pair, compared by client and server by the route sync middleware. */
  syncId?: InjectedId;
  /** headers middlewares only: fns + id for the handler's HeadersSubset param */
  headersFns?: unknown;
  headersId?: InjectedId;
}

/** Header validation fns + metadata derived from a HeadersSubset marker/runtype. */
export interface RtHeadersReflection {
  headerNames: string[];
  jitHash: string;
  jitFns: Pick<JitCompiledFunctions, 'isType' | 'typeErrors'>;
}

/** Reflection data derived exclusively from injected markers (no runtime type reflection). */
export interface RtMethodReflection {
  paramsCount: number;
  /** Parameter names from reflection, '' for an unlabelled tuple member. Rides the client
   *  methods-metadata payload so a client can name the parameter that failed. */
  paramNames: string[];
  /** the last param is a rest param: it takes any number of values from its position on */
  paramsRest?: boolean;
  /** Tuple params only: the JSON params array's fixed length, the rest params counting as one slot. */
  paramsWireLength?: number;
  /** Per optional param slot, the value a missing one is written as in JSON (see `RunType.absent`). */
  paramsAbsent?: ParamsAbsentMarkers;
  paramsJitFns: ParamsJitFunctions;
  returnJitFns: JitCompiledFunctions;
  paramsJitHash: string;
  returnJitHash: string;
  hasReturnData: boolean;
  isAsync: boolean;
  /** The build-time compact-JSON maximum of the params tuple / return value (see `jsonMaxBytes` on
   *  RunType); undefined when the type has an unbounded part. */
  paramsJsonMaxBytes?: number;
  /** The build's `encoderOnly` flag on the params root: a plain value can read as the wrong union member. */
  paramsEncoderOnly?: boolean;
  headersParam?: RtHeadersReflection;
  headersReturn?: RtHeadersReflection;
  syncId?: string;
}

const identity = (value: unknown) => value;
const alwaysTrue = (() => true) as unknown as ValidateFn;
const noErrors: GetValidationErrorsFn = () => [];

// ############# serialized cache restore (client metadata lane) #############

/** Registers serialized fn caches + pure fns (from server methods-metadata payloads) into the mion runtime
 *  cache. Fns materialize lazily from their code strings; entries already present are never overwritten. */
export function addSerializedJitCaches(deps: Record<string, CompiledFnData>, pureFnDeps: PureFnsDataCache): void {
  const utl = getRTUtils();
  for (const [rtFnHash, data] of Object.entries(deps)) {
    if (utl.hasRTFn(rtFnHash)) continue;
    utl.addToRTCache({
      typeName: data.typeName,
      fnID: data.fnID,
      familyTag: data.familyTag,
      rtFnHash,
      args: data.args,
      defaultParamValues: data.defaultParamValues,
      isNoop: data.isNoop,
      code: data.code,
      rtDependencies: data.rtDependencies,
      pureFnDependencies: data.pureFnDependencies,
      // alwaysThrow entries carry no code, only a throwing factory built from the build-time diagnostic.
      // Without rebuilding it materializeRTFn bails and the call site gets "fn is not a function" instead.
      alwaysThrowMessage: data.alwaysThrowMessage,
      createRTFn: data.alwaysThrowMessage !== undefined ? utl.alwaysThrowFactory(data.alwaysThrowMessage) : undefined,
    } as never);
  }
  for (const [id, pureFnData] of Object.entries(pureFnDeps)) {
    if (utl.hasPureFnByKey(id)) continue;
    // paramNames are the AUTHOR's own factory parameter names, recorded verbatim at build time:
    // hardcoding 'utl' would make any factory written as `(rtu) => ...` ReferenceError on first call.
    utl.addPureFn(id, {
      ...pureFnData,
      createPureFn: buildPureFnFactoryFromCode(pureFnData.paramNames, pureFnData.code),
    } as never);
  }
}

/** Reads the compiled pure fn an id names, for wire serialization. The UNTRACKED lookup, not
 *  `getCompiledPureFn`, which needs a branded id readable at build time; this id comes off a compiled entry. */
export function resolveCompiledPureFn(id: string): CompiledPureFunction | undefined {
  return getRTUtils().getCompiledPureFnByKey(id);
}

/** True when the injected value looks like the multi-key marker payload (array of entry tuples). */
function isInjectedFnsArray(injected: unknown): injected is unknown[] {
  return Array.isArray(injected);
}

/** Fabricates an entry for a fn with no mion cache entry (marker present, tuple elided).
 *  No upstream equivalent — upstream never needs to invent an entry, it always has one. */
function fabricateEntry<Fn extends AnyFn>(fn: Fn, fnID: string, typeName: string, rtFnHash: string): MionTypeFn<Fn> {
  return {
    typeName,
    fnID,
    rtFnHash,
    args: {vλl: 'v'},
    defaultParamValues: {vλl: 'v'},
    isNoop: false,
    code: '',
    createRTFn: () => fn,
    fn,
  };
}

/** Resolves one fn, preferring the real mion cache entry (real code/isNoop/deps) when present. */
function resolveFn<Fn extends AnyFn>(fn: Fn, fnID: string, label: string, rtFnHash: string): MionTypeFn<Fn> {
  const entry = getRTUtils().getRT(rtFnHash);
  if (entry) return entry as MionTypeFn<Fn>;
  return fabricateEntry(fn, fnID, label, rtFnHash);
}

// No row matches a payload from a different build, so version skew fails closed here rather than at call time.
// `mutate` and `mutateStrict` share an encoder and a decoder, so only the whole row tells their validators apart.
/** The strategy a fn set was compiled for: the ONE PARSE_MODES row whose encoder, decoder and validator are present. */
function strategyFromFamilies(fns: Partial<Record<FnHashKey, unknown>>, label: string): ParserStrategy {
  const matched = (Object.keys(PARSE_MODES) as ParserStrategy[]).filter((strategy) => {
    const row: ParseModeRow = PARSE_MODES[strategy];
    return fns[row.encode] !== undefined && fns[row.decode] !== undefined && fns[row.validate] !== undefined;
  });
  if (matched.length !== 1)
    throw new Error(
      `RunTypes: the compiled-fn payload for '${label}' matches ${matched.length} parser strategies ` +
        `(got [${Object.keys(fns).join(', ')}]${matched.length ? `, matched [${matched.join(', ')}]` : ''}). ` +
        `Rebuild with a matching @mionjs/devtools + RunTypes version.`
    );
  return matched[0];
}

/** Builds the fn set of a return from its injected marker payload. */
export function buildJitFnsFromMarker(injected: unknown, typeId: string, label: string): JitCompiledFunctions {
  return readFnSet(injected, typeId, label).jitFns;
}

/** Builds the fn set of params: that of a return, plus the parse and the rewrite. */
export function buildParamsJitFnsFromMarker(injected: unknown, typeId: string, label: string): ParamsJitFunctions {
  const {jitFns, fns, row, hashes} = readFnSet(injected, typeId, label);
  if (fns[row.parse] === undefined)
    throw new Error(
      `RunTypes: incomplete compiled-fn payload for '${label}' (got ${Object.keys(fns).length} entries; ${jitFns.json.strategy} ` +
        `needs ${row.parse} beside ${row.decode}). ` +
        `Rebuild with a matching @mionjs/devtools + RunTypes version.`
    );
  const parse = getRTFunction<'parseClone'>(fns[row.parse], identity as never);
  if (fns.formatTransform !== undefined) getRTFunction<'formatTransform'>(fns.formatTransform);
  const formatTransform = getRTUtils().getRT(hashes.formatTransform);
  return {
    ...jitFns,
    json: {...jitFns.json, parse: resolveFn(parse as AnyFn, row.parse, label, hashes.parse)},
    ...(formatTransform && !formatTransform.isNoop ? {formatTransform} : {}),
  } as ParamsJitFunctions;
}

function readFnSet(injected: unknown, typeId: string, label: string) {
  if (!isInjectedFnsArray(injected))
    throw new Error(
      `RunTypes: no compiled type functions injected for '${label}'. ` +
        `The @mionjs/devtools vite plugin (via @mionjs/devtools mionVitePlugin) must be active at build time.`
    );
  const fns = byFnKey(injected);
  // Fail closed on short payloads: version skew would otherwise silently skip validation and JSON codecs.
  const strategy = strategyFromFamilies(fns, label);
  const row: ParseModeRow = PARSE_MODES[strategy];
  if (fns[row.validationErrors] === undefined)
    throw new Error(
      `RunTypes: incomplete compiled-fn payload for '${label}' (got ${injected.length} entries; ${strategy} ` +
        `needs ${row.validationErrors} beside ${row.validate}). ` +
        `Rebuild with a matching @mionjs/devtools + RunTypes version.`
    );
  const isType = getRTFunction<'validate'>(fns[row.validate], alwaysTrue);
  const typeErrors = getRTFunction<'validationErrors'>(fns[row.validationErrors], noErrors);
  const encode = getRTFunction<'prepareForJsonMutate'>(fns[row.encode], identity as JsonEncodeFn);
  const decode = getRTFunction<'restoreFromJsonMutate'>(fns[row.decode], identity as never);
  // getRTFunction above registered the tuples in the RT cache, so getJitFnHashes resolves them.
  const hashes: JitFunctionsHashes = getJitFnHashes(typeId, strategy);
  const jitFns = {
    isType: resolveFn(isType as AnyFn, 'isType', label, hashes.isType),
    typeErrors: resolveFn(typeErrors as AnyFn, 'typeErrors', label, hashes.typeErrors) as JitCompiledFunctions['typeErrors'],
    json: {
      strategy,
      encode: resolveFn(encode as AnyFn, row.encode, label, hashes.encode),
      decode: resolveFn(decode as AnyFn, row.decode, label, hashes.decode),
    },
  } as JitCompiledFunctions;
  return {jitFns, fns, row, hashes};
}

/** Registers the injected InjectRunTypeId handle and returns its stable type id string. */
export function resolveInjectedTypeId(idHandle: unknown, label: string): string {
  if (idHandle === undefined)
    throw new Error(
      `RunTypes: no type id injected for '${label}'. ` +
        `The @mionjs/devtools vite plugin (via @mionjs/devtools mionVitePlugin) must be active at build time.`
    );
  return getRunTypeId<unknown>(undefined, idHandle as InjectRunTypeId<unknown>);
}

/** Returns the traversable RunType node for an injected InjectRunTypeId handle. */
export function resolveInjectedRunType(idHandle: unknown): RunType<unknown> {
  return getRunType<unknown>(undefined, idHandle as InjectRunTypeId<unknown>);
}

// ############# param arity (from the params tuple runtype) #############

/** Arity comes from the params tuple runtype (HandlerParams<H> / HeaderHandlerParams<H> are tuples, an array for a bare rest param),
 *  which is build-time-known and transpile-stable. The client gates pre-validation and param serialization on arity > 0. */
export function getParamCountFromRunType(paramsRunType: RunType<unknown>): number {
  return getParamsFromRunType(paramsRunType).length;
}

/** Handler parameters read from the params tuple runtype: member LABELS survive into the run-type graph, so
 *  names never come from parsing handler.toString(), which is unreliable under minified bundles.
 *  `name` is undefined for an unlabelled member (`[string, number]` rather than `[pet: Pet, notes?: string]`). */
export function getParamsFromRunType(paramsRunType: RunType<unknown>): ParamFromRunType[] {
  const root = paramsRunType as RtNodeLike;
  // not a tuple: a bare rest param `(ctx, ...ids: number[])` (an array) or a union of tuples, one slot that may be empty
  if (root.kind !== RunTypeKind.tuple) return [{optional: true, rest: true}];
  return (root.children ?? []).map((child) => {
    const member = child as {
      kind?: unknown;
      name?: unknown;
      optional?: unknown;
      flags?: unknown;
      absent?: AbsentMarker;
      child?: {kind?: unknown};
    };
    const isRest =
      member.kind === RunTypeKind.rest ||
      member.child?.kind === RunTypeKind.rest ||
      (Array.isArray(member.flags) && member.flags.includes('rest'));
    const param: ParamFromRunType = {
      name: typeof member.name === 'string' ? member.name : undefined,
      optional: member.optional === true ? true : undefined,
      rest: isRest ? true : undefined,
    };
    if (member.absent !== undefined) param.absent = member.absent;
    return param;
  });
}

const NO_DATA_KINDS: unknown[] = [RunTypeKind.void, RunTypeKind.never, RunTypeKind.undefined];

/** True when a return RunType carries actual data (not void/never/undefined). */
export function runTypeHasData(returnRunType: RunType<unknown>): boolean {
  return !NO_DATA_KINDS.includes((returnRunType as {kind: unknown}).kind);
}

/** Runtime-only async detection: true for an `async function`, false for anything else. It cannot
 *  see a plain function that returns a promise (`(ctx, id) => db.find(id)`), which is why the build
 *  injects the answer as well. Kept as the fallback for a handler with no injected marker. */
export function isAsyncHandler(handler: AnyFn): boolean {
  return handler.constructor?.name === 'AsyncFunction';
}

/** The build-time answer, read off the injected literal runtype. Falls back to the runtime check
 *  when the marker is absent, so a handler declared outside the helpers still resolves. */
function resolveIsAsync(isAsyncId: InjectedId | undefined, handler: AnyFn): boolean {
  if (isAsyncId) {
    const literal = resolveInjectedRunType(isAsyncId) as {kind?: unknown; literal?: unknown};
    if (literal?.kind === RunTypeKind.literal) return literal.literal === true;
  }
  return isAsyncHandler(handler);
}

/** Builds the full mion method reflection from the marker payload stashed on a route/middleware definition. */
export function getReflectionFromMarkers(
  rtFns: RtMarkerPayload | undefined,
  handler: AnyFn,
  methodId: string
): RtMethodReflection {
  if (!rtFns)
    throw new Error(
      `RunTypes: route/middleware '${methodId}' has no injected type information. ` +
        `Handlers must be declared through the helpers createMionRouter returns (mion.route() / mion.middleware()) ` +
        `and built with mionVitePlugin active.`
    );
  const paramsTypeId = resolveInjectedTypeId(rtFns.paramsId, `${methodId}#params`);
  const returnTypeId = resolveInjectedTypeId(rtFns.returnId, `${methodId}#return`);
  const returnRunType = resolveInjectedRunType(rtFns.returnId);
  const paramsRunType = resolveInjectedRunType(rtFns.paramsId);
  const params = getParamsFromRunType(paramsRunType);
  const paramsArity = params.length;
  const paramsJitFns = buildParamsJitFnsFromMarker(rtFns.paramsFns, paramsTypeId, `${methodId}#params`);
  const returnJitFns = buildJitFnsFromMarker(rtFns.returnFns, returnTypeId, `${methodId}#return`);
  const reflection: RtMethodReflection = {
    paramsCount: paramsArity,
    paramNames: params.map((param) => param.name ?? ''),
    paramsJitFns,
    returnJitFns,
    paramsJitHash: paramsTypeId,
    returnJitHash: returnTypeId,
    hasReturnData: runTypeHasData(returnRunType),
    isAsync: resolveIsAsync(rtFns.isAsyncId, handler),
  };
  if (params.at(-1)?.rest) reflection.paramsRest = true;
  // a fixedTuples build writes params full length, which a client lays out by hand before it has the encoder
  if ((paramsRunType as RtNodeLike).kind === RunTypeKind.tuple && (paramsRunType as RunType).fixedWire) {
    reflection.paramsWireLength = paramsArity;
    const absent: ParamsAbsentMarkers = {};
    params.forEach((param, slot) => {
      if (param.absent !== undefined) absent[slot] = param.absent;
    });
    if (Object.keys(absent).length) reflection.paramsAbsent = absent;
  }
  if (rtFns.syncId !== undefined) reflection.syncId = resolveInjectedTypeId(rtFns.syncId, `${methodId}#sync`);
  // the size maxima sit on the reflection ROOT rows the markers already inject: one property read, no walk
  if (typeof paramsRunType?.jsonMaxBytes === 'number') reflection.paramsJsonMaxBytes = paramsRunType.jsonMaxBytes;
  const paramsFlags = (paramsRunType as {flags?: unknown})?.flags;
  if (Array.isArray(paramsFlags) && paramsFlags.includes('encoderOnly')) reflection.paramsEncoderOnly = true;
  // any handler returning a HeadersSubset (directly or in a union) sets response headers, so the declared
  // names + validation fns are exposed for dispatch to apply and validate
  const returnHeaderNames = getHeaderNamesFromRunType(returnRunType);
  if (returnHeaderNames) {
    reflection.headersReturn = {
      headerNames: returnHeaderNames,
      jitHash: returnTypeId,
      jitFns: {isType: reflection.returnJitFns.isType, typeErrors: reflection.returnJitFns.typeErrors},
    };
  }
  return reflection;
}

// ############# headers middlewares #############

interface ParamFromRunType {
  name?: string;
  optional?: boolean;
  rest?: boolean;
  absent?: AbsentMarker;
}

/** Node shape used while walking the runtype graph for header names. */
interface RtNodeLike {
  kind?: unknown;
  typeName?: unknown;
  name?: unknown;
  optional?: unknown;
  child?: RtNodeLike;
  children?: RtNodeLike[];
}

/** Header names of a HeadersSubset runtype, or of a union's first HeadersSubset member; undefined when none. */
export function getHeaderNamesFromRunType(runType: RunType<unknown>): string[] | undefined {
  return headerNamesVisitor(runType as RtNodeLike);
}

function headerNamesVisitor(node: RtNodeLike): string[] | undefined {
  const kind = node.kind as RunTypeKindValue;
  switch (kind) {
    case RunTypeKind.union:
      for (const member of node.children ?? []) {
        const names = headerNamesVisitor(member);
        if (names) return names;
      }
      return undefined;
    case RunTypeKind.class: {
      if (node.typeName !== 'HeadersSubset') return undefined;
      const headersProp = node.children?.find((child) => child.name === 'headers');
      const propNodes = headersProp?.child?.children;
      if (!propNodes) return [];
      return propNodes.map((prop) => prop.name).filter((name): name is string => typeof name === 'string');
    }
    case RunTypeKind.never:
    case RunTypeKind.any:
    case RunTypeKind.unknown:
    case RunTypeKind.void:
    case RunTypeKind.object:
    case RunTypeKind.string:
    case RunTypeKind.number:
    case RunTypeKind.boolean:
    case RunTypeKind.symbol:
    case RunTypeKind.bigint:
    case RunTypeKind.null:
    case RunTypeKind.undefined:
    case RunTypeKind.regexp:
    case RunTypeKind.literal:
    case RunTypeKind.templateLiteral:
    case RunTypeKind.property:
    case RunTypeKind.method:
    case RunTypeKind.function:
    case RunTypeKind.parameter:
    case RunTypeKind.promise:
    case RunTypeKind.typeParameter:
    case RunTypeKind.enum:
    case RunTypeKind.intersection:
    case RunTypeKind.array:
    case RunTypeKind.tuple:
    case RunTypeKind.tupleMember:
    case RunTypeKind.enumMember:
    case RunTypeKind.rest:
    case RunTypeKind.objectLiteral:
    case RunTypeKind.indexSignature:
    case RunTypeKind.propertySignature:
    case RunTypeKind.methodSignature:
    case RunTypeKind.infer:
    case RunTypeKind.callSignature:
    case RunTypeKind.ref:
      return undefined;
    default: {
      kind satisfies never;
      return undefined;
    }
  }
}

/** The unresolved validate pair of a HeadersSubset marker payload; throws on a missing or partial one. */
export function headerCheckFnsFromMarker(
  injected: unknown,
  label: string
): {isType: ValidateFn; typeErrors: GetValidationErrorsFn} {
  if (!isInjectedFnsArray(injected))
    throw new Error(
      `RunTypes: no compiled header type functions injected for '${label}'. ` +
        `The @mionjs/devtools vite plugin (via @mionjs/devtools mionVitePlugin) must be active at build time.`
    );
  const fns = byFnKey(injected);
  // fail closed on partial payloads (see buildJitFnsFromMarker)
  if (fns.validate === undefined || fns.validationErrors === undefined)
    throw new Error(
      `RunTypes: incomplete compiled-fn payload for '${label}' (val/verr required). ` +
        `Rebuild with a matching @mionjs/devtools + RunTypes version.`
    );
  return {
    isType: getRTFunction<'validate'>(fns.validate, alwaysTrue),
    typeErrors: getRTFunction<'validationErrors'>(fns.validationErrors, noErrors),
  };
}

/** Builds the isType/typeErrors pair from a 2-key ('validate','validationErrors') HeadersSubset marker payload. */
export function buildHeaderJitFnsFromMarker(
  injected: unknown,
  typeId: string,
  label: string
): Pick<JitCompiledFunctions, 'isType' | 'typeErrors'> {
  const {isType, typeErrors} = headerCheckFnsFromMarker(injected, label);
  const hashes: JitFunctionsHashes = getJitFnHashes(typeId, 'mutate');
  return {
    isType: resolveFn(isType as AnyFn, 'isType', label, hashes.isType),
    typeErrors: resolveFn(typeErrors as AnyFn, 'typeErrors', label, hashes.typeErrors) as JitCompiledFunctions['typeErrors'],
  };
}

/** Headers middleware reflection: the shared one plus headersParam; headersReturn already rides the shared call. */
export function getHeadersReflectionFromMarkers(
  rtFns: RtMarkerPayload | undefined,
  handler: AnyFn,
  methodId: string
): RtMethodReflection {
  if (!rtFns || rtFns.headersId === undefined)
    throw new Error(
      `RunTypes: headers middleware '${methodId}' has no injected header type information. ` +
        `Handlers must be declared through the mion.headersMiddleware() helper createMionRouter returns (2nd param a HeadersSubset) ` +
        `and built with mionVitePlugin active.`
    );
  const headersTypeId = resolveInjectedTypeId(rtFns.headersId, `${methodId}#headers`);
  const headersRunType = resolveInjectedRunType(rtFns.headersId);
  const headerNames = getHeaderNamesFromRunType(headersRunType);
  if (!headerNames)
    throw new Error(
      `RunTypes: headers middleware '${methodId}' must declare its 2nd param as HeadersSubset<Required, Optional>.`
    );
  // `paramsId` holds HeaderHandlerParams<H>, so the shared paramsCount is already the body arity
  const reflection = getReflectionFromMarkers(rtFns, handler, methodId);
  reflection.headersParam = {
    headerNames,
    jitHash: headersTypeId,
    jitFns: buildHeaderJitFnsFromMarker(rtFns.headersFns, headersTypeId, `${methodId}#headers`),
  };
  return reflection;
}
