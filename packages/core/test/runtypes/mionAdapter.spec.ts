/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, expect, it} from 'vitest';
import {InjectRunTypeId, InjectTypeFnArgs, RunTypeKind} from '@mionjs/run-types';
import type {RunType, RunTypeKindName} from '@mionjs/run-types';
import {getRTUtils, registerPureFnFactory} from '@mionjs/run-types/runtime';
import {
  addSerializedJitCaches,
  buildJitFnsFromMarker,
  getHeadersReflectionFromMarkers,
  getReflectionFromMarkers,
  getHeaderNamesFromRunType,
  getParamCountFromRunType,
  getParamsFromRunType,
  resolveInjectedRunType,
  resolveCompiledPureFn,
  RtMarkerPayload,
} from '../../src/runtypes/mionAdapter.ts';
import {getJitFnHashes} from '../../src/routerUtils.ts';
import type {Email, Transform} from '@mionjs/run-types/formats';
import {HeadersSubset} from '../../src/headers.ts';
import {fixedTuples} from '../support/fixedTuples.ts';

// A mion-route-like wrapper so the plugin injects real payloads for the tests.
type AnyHandler = (ctx: any, ...params: any[]) => any;
type HandlerParams<H extends AnyHandler> = Parameters<H> extends [any, ...infer P] ? P : [];
type HandlerReturn<H extends AnyHandler> = Awaited<ReturnType<H>>;

// `mutate` on both directions: one PARSE_MODES row, so both wires keep undeclared keys.
function fakeRoute<H extends AnyHandler>(
  handler: H,
  paramsFns?: InjectTypeFnArgs<
    HandlerParams<H>,
    'validate',
    'validationErrors',
    'formatTransform',
    'prepareForJsonMutate',
    'restoreFromJsonMutate',
    'parseMutate'
  >,
  returnFns?: InjectTypeFnArgs<
    HandlerReturn<H>,
    'validate',
    'validationErrors',
    'prepareForJsonMutate',
    'restoreFromJsonMutate',
    'parseMutate'
  >,
  paramsId?: InjectRunTypeId<HandlerParams<H>>,
  returnId?: InjectRunTypeId<HandlerReturn<H>>
): {handler: H; rtFns: RtMarkerPayload} {
  return {handler, rtFns: {paramsFns, returnFns, paramsId, returnId}};
}

// `compact` on both directions: only the compact pair is compiled.
function fakeCompactRoute<H extends AnyHandler>(
  handler: H,
  paramsFns?: InjectTypeFnArgs<
    HandlerParams<H>,
    'validateUnionKeys',
    'validationErrorsUnionKeys',
    'formatTransform',
    'compactForJson',
    'compactFromJson',
    'parseCompactUnionKeys'
  >,
  returnFns?: InjectTypeFnArgs<
    HandlerReturn<H>,
    'validateUnionKeys',
    'validationErrorsUnionKeys',
    'compactForJson',
    'compactFromJson',
    'parseCompactUnionKeys'
  >,
  paramsId?: InjectRunTypeId<HandlerParams<H>>,
  returnId?: InjectRunTypeId<HandlerReturn<H>>
): {handler: H; rtFns: RtMarkerPayload} {
  return {handler, rtFns: {paramsFns, returnFns, paramsId, returnId}};
}

// `clone` params, `mutate` return.
function fakeCloneRoute<H extends AnyHandler>(
  handler: H,
  paramsFns?: InjectTypeFnArgs<
    HandlerParams<H>,
    'validateUnionKeys',
    'validationErrorsUnionKeys',
    'formatTransform',
    'prepareForJsonClone',
    'restoreFromJsonClone',
    'parseCloneUnionKeys'
  >,
  returnFns?: InjectTypeFnArgs<
    HandlerReturn<H>,
    'validate',
    'validationErrors',
    'prepareForJsonMutate',
    'restoreFromJsonMutate',
    'parseMutate'
  >,
  paramsId?: InjectRunTypeId<HandlerParams<H>>,
  returnId?: InjectRunTypeId<HandlerReturn<H>>
): {handler: H; rtFns: RtMarkerPayload} {
  return {handler, rtFns: {paramsFns, returnFns, paramsId, returnId}};
}

// A mion-headersMiddleware-like wrapper; the param split mirrors HeaderHandlerParams<H> in @mionjs/router.
type AnyHeaderHandler = (ctx: any, headers: any, ...params: any[]) => any;
type HeaderHandlerParams<H extends AnyHeaderHandler> = Parameters<H> extends [any, any, ...infer P] ? P : [];
type HeaderHandlerHeaders<H extends AnyHeaderHandler> = Parameters<H> extends [any, infer Headers, ...any[]] ? Headers : never;

function fakeHeadersMiddleware<H extends AnyHeaderHandler>(
  handler: H,
  headersFns?: InjectTypeFnArgs<HeaderHandlerHeaders<H>, 'validate', 'validationErrors'>,
  paramsFns?: InjectTypeFnArgs<
    HeaderHandlerParams<H>,
    'validate',
    'validationErrors',
    'formatTransform',
    'prepareForJsonMutate',
    'restoreFromJsonMutate',
    'parseMutate'
  >,
  returnFns?: InjectTypeFnArgs<
    HandlerReturn<H>,
    'validate',
    'validationErrors',
    'prepareForJsonMutate',
    'restoreFromJsonMutate',
    'parseMutate'
  >,
  headersId?: InjectRunTypeId<HeaderHandlerHeaders<H>>,
  paramsId?: InjectRunTypeId<HeaderHandlerParams<H>>,
  returnId?: InjectRunTypeId<HandlerReturn<H>>
): {handler: H; rtFns: RtMarkerPayload} {
  return {handler, rtFns: {headersFns, paramsFns, returnFns, headersId, paramsId, returnId}};
}

interface Pet {
  name: string;
  born: Date;
}

describe('mionAdapter: reflection from injected markers', () => {
  const savePet = fakeRoute((ctx: unknown, pet: Pet, notes?: string): Pet => pet);
  const fireAndForget = fakeRoute(async (ctx: unknown): Promise<void> => undefined);

  it('builds full method reflection (arity, jit fns, hashes, flags)', () => {
    const reflection = getReflectionFromMarkers(savePet.rtFns, savePet.handler, 'savePet');
    expect(reflection.paramsCount).toBe(2);
    expect(reflection.hasReturnData).toBe(true);
    expect(reflection.isAsync).toBe(false);
    expect(reflection.paramsJitHash.length).toBeGreaterThan(0);
    expect(reflection.returnJitHash.length).toBeGreaterThan(0);
    expect(reflection.paramsJitHash).not.toBe(reflection.returnJitHash);
  });

  it('produces working validate/typeErrors for the params tuple', () => {
    const reflection = getReflectionFromMarkers(savePet.rtFns, savePet.handler, 'savePet');
    expect(reflection.paramsJitFns.isType.fn!([{name: 'rex', born: new Date(0)}])).toBe(true);
    expect(reflection.paramsJitFns.isType.fn!([{name: 7, born: new Date(0)}])).toBe(false);
    const errors = reflection.paramsJitFns.typeErrors.fn!([{name: 7, born: new Date(0)}]);
    expect(errors.length).toBeGreaterThan(0);
    expect(errors[0].path).toEqual([0, 'name']);
  });

  it('decodes JSON params and encodes returns with the strategy each side compiled', () => {
    const reflection = getReflectionFromMarkers(savePet.rtFns, savePet.handler, 'savePet');
    expect(reflection.paramsJitFns.json.strategy).toBe('mutate');
    expect(reflection.returnJitFns.json.strategy).toBe('mutate');
    // fixedTuples: full length, the missing `notes` as its absent marker 0
    const wire = JSON.parse(`[{"name":"rex","born":"1970-01-01T00:00:00.123Z"}${fixedTuples ? ',0' : ''}]`);
    const restored = reflection.paramsJitFns.json.decode.fn!(wire) as [Pet, string?];
    expect(restored[0].born).toBeInstanceOf(Date);
    expect(restored[1]).toBeUndefined();
    // return `mutate`: the encoder transforms in place and returns the JSON-safe value the
    // platform stringifies (a Date needs no rewrite, JSON.stringify calls its toJSON)
    const value = {name: 'rex', born: new Date(123)};
    const prepared = reflection.returnJitFns.json.encode.fn!(value);
    expect(prepared).toBe(value);
    expect(JSON.stringify(prepared)).toContain('1970-01-01T00:00:00.123Z');
  });

  // without fixedTuples no layout: the params go on the wire as written
  it('gives a fixedTuples params tuple its JSON length and the absent marker of each optional slot', () => {
    const reflection = getReflectionFromMarkers(savePet.rtFns, savePet.handler, 'savePet');
    expect(reflection.paramsWireLength).toBe(fixedTuples ? 2 : undefined);
    expect(reflection.paramsAbsent).toEqual(fixedTuples ? {1: 0} : undefined);
    const tagged = fakeRoute((ctx: unknown, id: number, size?: number, ...tags: string[]): number => id);
    const taggedReflection = getReflectionFromMarkers(tagged.rtFns, tagged.handler, 'tagged');
    expect(taggedReflection.paramsRest).toBe(true);
    expect(taggedReflection.paramsWireLength).toBe(fixedTuples ? 3 : undefined);
    expect(taggedReflection.paramsAbsent).toEqual(fixedTuples ? {1: null} : undefined);
    // a bare rest is a plain array, not a tuple: no fixed length in either mode
    const bare = fakeRoute((ctx: unknown, ...ids: number[]): number => ids.length);
    expect(getReflectionFromMarkers(bare.rtFns, bare.handler, 'bare').paramsWireLength).toBeUndefined();
  });

  it('flags async handlers and void returns', () => {
    const reflection = getReflectionFromMarkers(fireAndForget.rtFns, fireAndForget.handler, 'fireAndForget');
    expect(reflection.isAsync).toBe(true);
    expect(reflection.hasReturnData).toBe(false);
  });

  // Param arity comes from the params tuple runtype, never from parsing the handler source.
  it('takes the param COUNT (arity) from the params tuple runtype', () => {
    // savePet has 2 params (pet, notes?); the runtype arity is 2 regardless of handler source.
    expect(getParamCountFromRunType(resolveInjectedRunType(savePet.rtFns.paramsId))).toBe(2);
    const reflection = getReflectionFromMarkers(savePet.rtFns, savePet.handler, 'savePet');
    expect(reflection.paramsCount).toBe(2);
    // NAMES come from the params tuple's member labels, not from parsing handler.toString()
    expect(reflection.paramNames).toEqual(['pet', 'notes']);
    // both survive when the handler source is minified away — the whole point of using
    // reflection instead of a source parse
    const degraded = (() => undefined) as unknown as (ctx: any, pet: Pet, notes?: string) => Pet;
    const degradedReflection = getReflectionFromMarkers(savePet.rtFns, degraded, 'savePetDegraded');
    expect(degradedReflection.paramsCount).toBe(2);
    expect(degradedReflection.paramNames).toEqual(['pet', 'notes']);
  });

  it('reads param names + optionality from the tuple, and copes with unlabelled members', () => {
    // labelled: `(ctx, pet: Pet, notes?: string)` -> the params tuple carries both labels
    const labelled = getParamsFromRunType(resolveInjectedRunType(savePet.rtFns.paramsId));
    expect(labelled.map((param) => param.name)).toEqual(['pet', 'notes']);
    // optionality rides along, so a consumer can tell required from optional without the handler
    expect(labelled.map((param) => param.optional)).toEqual([undefined, true]);
    // a non-tuple params runtype (a bare rest param, a union of tuples) is one optional rest slot
    expect(getParamsFromRunType(resolveInjectedRunType(savePet.rtFns.returnId))).toEqual([{optional: true, rest: true}]);
  });

  it('resolves full jit entries (code/hash) from the mion cache via mion jit hashes', () => {
    // JIT_FUNCTION_IDS is derived from RunTypes getFnHash (same source the emitter uses),
    // so this verifies the derived `<fnHash>_<typeId>` keys resolve to real emitted entries.
    // A version bump re-hashes typeIds but getFnHash tracks it — no manual refresh needed.
    const reflection = getReflectionFromMarkers(savePet.rtFns, savePet.handler, 'savePet');
    const hashes = getJitFnHashes(reflection.paramsJitHash, 'mutate');
    const utl = getRTUtils();
    for (const key of ['isType', 'typeErrors', 'encode', 'decode'] as const) {
      const compiled = utl.getRT(hashes[key]);
      expect(compiled, `entry for ${key} (${hashes[key]})`).toBeDefined();
      expect(compiled!.rtFnHash).toBe(hashes[key]);
      // mion restricts emitMode to 'code' | 'both', so a non-noop entry ALWAYS carries a body
      if (!compiled!.isNoop) expect(compiled!.code, `code for ${key}`).toBeTruthy();
    }
    expect(reflection.paramsJitFns.isType.rtFnHash).toBe(hashes.isType);
    // rebuild validate from its emitted code (the client metadata lane)
    const compiledIsType = utl.getRT(hashes.isType)!;
    // Rebuilding a compiled fn from its emitted code IS the client metadata lane
    // this test covers.
    // oxlint-disable-next-line typescript/no-implied-eval
    const rebuilt = new Function('utl', compiledIsType.code!)(utl);
    expect(rebuilt([{name: 'rex', born: new Date(0)}, 'note'])).toBe(true);
    expect(rebuilt([{name: 7, born: new Date(0)}])).toBe(false);
  });

  it('throws a clear error when markers were not injected', () => {
    expect(() => getReflectionFromMarkers(undefined, () => 1, 'nope')).toThrow(/no injected type information/);
    expect(() => buildJitFnsFromMarker(undefined, 'x', 'nope')).toThrow(/vite plugin/);
  });
});

// ############# strategy read off the injected families #############
// The payload is projected by each tuple's FAMILY TAG (slot 0), never by position: the array is as
// short as the strategy demanded and its order is whatever the marker resolved to.
describe('mionAdapter: json strategy per compiled family set', () => {
  const compact = fakeCompactRoute((ctx: unknown, pet: Pet): Pet => pet);
  const clone = fakeCloneRoute((ctx: unknown, pet: Pet): Pet => pet);

  it('compact on both directions: the positional pair', () => {
    const reflection = getReflectionFromMarkers(compact.rtFns, compact.handler, 'compact');
    expect(reflection.paramsJitFns.json.strategy).toBe('compact');
    expect(reflection.returnJitFns.json.strategy).toBe('compact');
    // the wire is positional: an object rides as an array of its declared properties
    const encoded = reflection.returnJitFns.json.encode.fn!({name: 'rex', born: new Date(123)});
    expect(Array.isArray(encoded)).toBe(true);
    const decoded = reflection.returnJitFns.json.decode.fn!(JSON.parse(JSON.stringify(encoded))) as Pet;
    expect(decoded).toEqual({name: 'rex', born: new Date(123)});
  });

  it('clone params and mutate return: each side reads its own strategy', () => {
    const reflection = getReflectionFromMarkers(clone.rtFns, clone.handler, 'clone');
    expect(reflection.paramsJitFns.json.strategy).toBe('clone');
    expect(reflection.returnJitFns.json.strategy).toBe('mutate');
    const input = [{name: 'rex', born: new Date(123)}];
    const prepared = reflection.paramsJitFns.json.encode.fn!(input) as [{born: unknown}];
    expect(prepared[0].born).toBe('1970-01-01T00:00:00.123Z');
    expect(input[0].born).toBeInstanceOf(Date); // clone never mutates the input
  });

  // One PARSE_MODES row serves both wires, so a strategy names the same decoder wherever it is used.
  it('names one decoder per strategy, whichever wire asks', () => {
    expect(getJitFnHashes('x', 'mutate').decode).toBe(getJitFnHashes('x', 'mutate').decode);
    expect(getJitFnHashes('x', 'mutate').decode).not.toBe(getJitFnHashes('x', 'clone').decode);
  });

  it('names the strategy families in the hashes so the deps lane ships exactly them', () => {
    const reflection = getReflectionFromMarkers(compact.rtFns, compact.handler, 'compact');
    const hashes = getJitFnHashes(reflection.returnJitHash, 'compact');
    expect(hashes.encode).toBe(reflection.returnJitFns.json.encode.rtFnHash);
    expect(hashes.decode).toBe(reflection.returnJitFns.json.decode.rtFnHash);
    expect(hashes.parse).toBe(reflection.returnJitFns.json.parse.rtFnHash);
  });

  // An entry tuple's slot 0 is its SHORT family tag; keep them short here, spelling them out would skip the translation.
  const tuple = (tag: string) => [tag, () => [], undefined, `${tag}_fake`];

  // The adapter is the one place the short family tag and the readable fn key meet, so pin the translation directly.
  it('translates the short family tag a compiled entry carries into the readable fn key', () => {
    const fns = buildJitFnsFromMarker([tuple('vuk'), tuple('veuk'), tuple('pjs'), tuple('rjs'), tuple('pruk')], 'x', 'clone');
    expect(fns.isType).toBeDefined();
    expect(fns.typeErrors).toBeDefined();
    expect(fns.json.parse).toBeDefined();
    // The strategy comes back only once each tag is translated to the key PARSE_MODES names.
    expect(fns.json.strategy).toBe('clone');
  });

  // Anything but exactly ONE matching PARSE_MODES row is build skew; the whole row catches a foreign decoder.
  it('fails closed unless the payload matches exactly one parsing row', () => {
    const okValidators = [tuple('vuk'), tuple('veuk')];
    expect(() => buildJitFnsFromMarker([...okValidators, tuple('rj')], 'x', 'noEncode')).toThrow(/matches 0 parser strategies/);
    expect(() => buildJitFnsFromMarker([...okValidators, tuple('cj'), tuple('rj')], 'x', 'mismatch')).toThrow(
      /matches 0 parser strategies/
    );
    // clone requires the union-scoped validator, not plain validate.
    expect(() => buildJitFnsFromMarker([tuple('val'), tuple('verr'), tuple('pjs'), tuple('rjs')], 'x', 'wrongValidator')).toThrow(
      /matches 0 parser strategies/
    );
    expect(() => buildJitFnsFromMarker([tuple('val'), tuple('pj'), tuple('rj'), tuple('prm')], 'x', 'noVerr')).toThrow(
      /needs validationErrors beside validate/
    );
    expect(() => buildJitFnsFromMarker([tuple('val'), tuple('verr'), tuple('pj'), tuple('rj')], 'x', 'noParse')).toThrow(
      /needs parseMutate beside restoreFromJsonMutate/
    );
    // Two matching rows is skew just as much as none.
    expect(() =>
      buildJitFnsFromMarker([tuple('val'), tuple('verr'), tuple('vst'), tuple('vest'), tuple('pj'), tuple('rj')], 'x', 'twoRows')
    ).toThrow(/matches 2 parser strategies.*matched \[mutate, mutateStrict\]/);
  });

  // mutate and mutateStrict share encode/decode; validate distinguishes them, and both wires share one table.
  it('tells mutate from mutateStrict by the validate family', () => {
    const plain = buildJitFnsFromMarker([tuple('val'), tuple('verr'), tuple('pj'), tuple('rj'), tuple('prm')], 'x', 'mutate');
    expect(plain.json.strategy).toBe('mutate');

    const strict = buildJitFnsFromMarker([tuple('vst'), tuple('vest'), tuple('pj'), tuple('rj'), tuple('prmt')], 'x', 'strict');
    expect(strict.json.strategy).toBe('mutateStrict');

    const answer = buildJitFnsFromMarker([tuple('val'), tuple('verr'), tuple('pj'), tuple('rj'), tuple('prm')], 'x', 'answer');
    expect(answer.json.strategy).toBe('mutate');
  });
});

// mion resolves jit hashes and pure fns DIRECTLY from the @mionjs/run-types runtime cache — there
// is no wrapper and no installable backend. A lookup that isn't in the cache is a plain miss
// (undefined), never a throw. Pinned here from core's own test project.
describe('direct mion cache resolution', () => {
  it('unknown jit/pure lookups are plain misses (undefined), never throw', () => {
    expect(getRTUtils().getRT('isType_does_not_exist')).toBeUndefined();
    expect(resolveCompiledPureFn('@acme/app/src/fns:missing')).toBeUndefined();
  });

  it('resolves a pure fn registered through RunTypes', () => {
    const adapterSpecFn = registerPureFnFactory(() => (): number => 42);
    expect(resolveCompiledPureFn(adapterSpecFn)).toBeTruthy();
  });
});

// What the client does with a methods-metadata payload. These pin the RESTORE half of the wire
// contract — the half that used to drop data on the floor.
describe('addSerializedJitCaches (client restore lane)', () => {
  it('rebuilds a pure fn under the AUTHOR\'s parameter names, not a hardcoded "utl"', () => {
    // A factory written as `(rtu) => ...` records paramNames: ['rtu']. Binding the single
    // parameter as 'utl' instead would leave the body referencing an undeclared `rtu`.
    addSerializedJitCaches(
      {},
      {
        '@acme/app:specNamedParam': {
          id: '@acme/app:specNamedParam',
          paramNames: ['rtu'],
          code: 'return () => typeof rtu;',
          pureFnDependencies: [],
        },
      }
    );
    const restored = getRTUtils().getPureFnByKey('@acme/app:specNamedParam');
    expect(restored).toBeDefined();
    expect(restored!()).toBe('object'); // resolves `rtu` -> it was bound, not undeclared
  });

  it('restores an alwaysThrow entry so it surfaces its build-time message, not a TypeError', () => {
    // alwaysThrow entries carry no code — only the diagnostic, delivered through a throwing
    // createRTFn. Without alwaysThrowMessage on the wire there is neither code nor factory, so
    // materializeRTFn bails, leaves `fn` unset, and the caller gets "fn is not a function".
    // With it, upstream's contract surfaces the real message at materialization time.
    const message = '[RT9999] unsupported leaf (at spec.ts:1:1)';
    addSerializedJitCaches(
      {
        spec_always_throw: {
          typeName: 'SpecAlwaysThrow',
          fnID: 'val',
          familyTag: 'val',
          rtFnHash: 'spec_always_throw',
          args: {vλl: 'v'},
          defaultParamValues: {vλl: 'v'},
          alwaysThrowMessage: message,
        },
      },
      {}
    );
    expect(() => getRTUtils().getRT('spec_always_throw')).toThrow(message);
  });

  it('round-trips familyTag, which upstream gates type lookups on', () => {
    addSerializedJitCaches(
      {
        spec_family_tag: {
          typeName: 'SpecFamilyTag',
          // fnID and familyTag genuinely differ for JSON composites: the composite
          // borrows its host's fnID while familyTag names the emitting family
          fnID: 'pj',
          familyTag: 'jeMU',
          rtFnHash: 'spec_family_tag',
          args: {vλl: 'v'},
          defaultParamValues: {vλl: 'v'},
          code: 'return (v) => v;',
        },
      },
      {}
    );
    const entry = getRTUtils().getRT('spec_family_tag');
    expect(entry?.familyTag).toBe('jeMU');
    expect(entry?.fnID).toBe('pj');
  });

  // A union's error function looks up the union's validator, another family, shipped beside it.
  it('restores an entry listing another family in rtDependencies, so its lookup resolves', () => {
    const fn = (familyTag: string, rtFnHash: string, code: string, rtDependencies?: string[]) => ({
      typeName: 'SpecUnion',
      fnID: familyTag,
      familyTag,
      rtFnHash,
      args: {vλl: 'v'},
      defaultParamValues: {vλl: 'v'},
      code,
      rtDependencies,
    });
    addSerializedJitCaches(
      {
        spec_verr_union: fn(
          'verr',
          'spec_verr_union',
          "const spec_val_union = utl.getRT('spec_val_union'); return (v) => (spec_val_union.fn(v) ? [] : ['union']);",
          ['spec_val_union']
        ),
        spec_val_union: fn('val', 'spec_val_union', "return (v) => typeof v === 'string';"),
      },
      {}
    );
    const restored = getRTUtils().getRT('spec_verr_union');
    expect(restored?.rtDependencies).toEqual(['spec_val_union']);
    expect(restored?.fn(42)).toEqual(['union']);
    expect(restored?.fn('ok')).toEqual([]);
  });
});

describe('mionAdapter: formatTransform (sanitizeParams) fn', () => {
  type CleanEmail = Transform<Email, {trim: true; lowercase: true}>;
  const cleanRoute = fakeRoute((ctx: unknown, email: CleanEmail): CleanEmail => email);
  const plainRoute = fakeRoute((ctx: unknown, name: string): string => name);

  it('is exposed on the params fn set only when the params type declares a transform', () => {
    const clean = getReflectionFromMarkers(cleanRoute.rtFns, cleanRoute.handler, 'cleanRoute');
    expect(clean.paramsJitFns.formatTransform).toBeDefined();
    expect(clean.paramsJitFns.formatTransform!.isNoop).toBe(false);
    expect(clean.paramsJitFns.formatTransform!.fn([' John@Example.COM '])).toEqual(['john@example.com']);
    const plain = getReflectionFromMarkers(plainRoute.rtFns, plainRoute.handler, 'plainRoute');
    expect(plain.paramsJitFns.formatTransform).toBeUndefined();
  });

  it('is never exposed on the return fn set, even when the return type declares one', () => {
    const clean = getReflectionFromMarkers(cleanRoute.rtFns, cleanRoute.handler, 'cleanRoute');
    expect(clean.returnJitFns.formatTransform).toBeUndefined();
  });

  it('names the fmt hash so the deps lane can ship it', () => {
    const clean = getReflectionFromMarkers(cleanRoute.rtFns, cleanRoute.handler, 'cleanRoute');
    const hashes = getJitFnHashes(clean.paramsJitHash, 'mutate');
    expect(hashes.formatTransform).toBe(clean.paramsJitFns.formatTransform!.rtFnHash);
  });
});

describe('mionAdapter: headers middleware reflection', () => {
  const authAndSave = fakeHeadersMiddleware(
    (ctx: unknown, headers: HeadersSubset<'authorization', 'x-trace'>, pet: Pet, notes?: string): void => undefined
  );
  const authOnly = fakeHeadersMiddleware((ctx: unknown, headers: HeadersSubset<'authorization'>): void => undefined);

  // paramsCount rides the client methods-metadata payload, so its value here is public behaviour
  it('counts the body params only, never ctx or the HeadersSubset', () => {
    const reflection = getHeadersReflectionFromMarkers(authAndSave.rtFns, authAndSave.handler, 'authAndSave');
    expect(reflection.paramsCount).toBe(2);
    expect(reflection.paramNames).toEqual(['pet', 'notes']);
    const headersOnly = getHeadersReflectionFromMarkers(authOnly.rtFns, authOnly.handler, 'authOnly');
    expect(headersOnly.paramsCount).toBe(0);
    expect(headersOnly.paramNames).toEqual([]);
  });

  // `paramsId` is HeaderHandlerParams<H> on both paths, so there is no separate body arity
  it('keeps the arity the shared reflection built, with no second walk of the params tuple', () => {
    const shared = getReflectionFromMarkers(authAndSave.rtFns, authAndSave.handler, 'authAndSave');
    const headers = getHeadersReflectionFromMarkers(authAndSave.rtFns, authAndSave.handler, 'authAndSave');
    expect(headers.paramsCount).toBe(shared.paramsCount);
    expect(headers.paramsCount).toBe(getParamCountFromRunType(resolveInjectedRunType(authAndSave.rtFns.paramsId)));
  });

  it('exposes the declared header names and a working validator on headersParam', () => {
    const reflection = getHeadersReflectionFromMarkers(authAndSave.rtFns, authAndSave.handler, 'authAndSave');
    expect(reflection.headersParam?.headerNames).toEqual(['authorization', 'x-trace']);
    expect(reflection.headersParam!.jitFns.isType.fn!(new HeadersSubset({authorization: 'Bearer t'}))).toBe(true);
    expect(reflection.headersParam!.jitFns.isType.fn!(new HeadersSubset({} as any))).toBe(false);
  });
});

describe('headerNamesVisitor every kind has a row', () => {
  const node = (kind: number, extra: Record<string, unknown> = {}) => ({id: 'n', kind, ...extra}) as unknown as RunType;
  const prop = (name: string, child?: RunType) => node(RunTypeKind.property, {name, child});
  const headersClass = (typeName = 'HeadersSubset') =>
    node(RunTypeKind.class, {
      typeName,
      children: [prop('headers', node(RunTypeKind.objectLiteral, {children: [prop('a'), prop('b')]}))],
    });
  // Only a HeadersSubset class names headers, or a union reaching one; every other kind has none.
  const withNames: RunTypeKindName[] = ['union', 'class'];
  const fixture = (name: RunTypeKindName): RunType => {
    if (name === 'class') return headersClass();
    if (name === 'union') return node(RunTypeKind.union, {children: [node(RunTypeKind.string), headersClass()]});
    return node(RunTypeKind[name], {children: [headersClass()], child: headersClass()});
  };

  it('answers every kind', () => {
    for (const name of Object.keys(RunTypeKind) as RunTypeKindName[]) {
      expect(getHeaderNamesFromRunType(fixture(name)), name).toEqual(withNames.includes(name) ? ['a', 'b'] : undefined);
    }
  });
  it('answers the class and union sub-shapes', () => {
    expect(getHeaderNamesFromRunType(headersClass('Other'))).toBeUndefined();
    expect(getHeaderNamesFromRunType(node(RunTypeKind.class, {typeName: 'HeadersSubset', children: []}))).toEqual([]);
    expect(getHeaderNamesFromRunType(node(RunTypeKind.union, {children: [node(RunTypeKind.string)]}))).toBeUndefined();
  });
});
