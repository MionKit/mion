import {describe, expect, it} from 'vitest';
import {
  CircularReferenceError,
  createJsonEncoderFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
} from '@mionjs/run-types';
import {assertParseMatchesOracle, createReferenceParse, encodeToWire, expectValidationError} from './oracle.ts';
import {deepCloneForRoundTrip} from '../../util/equalsHelpers.ts';

interface UserObj {
  name: string;
  createdAt: Date;
  note?: string;
}

interface NestedObj {
  user: UserObj;
  tags: string[];
  link: URL;
  count: bigint;
}

type DiscUnion = {kind: 'a'; x: number; at: Date} | {kind: 'b'; y: string; note?: string};

type NonDiscDateUnion = {at: Date; val: number} | {at: Date; val: string};

type SubsetDateUnion = {at: Date; a: number} | {at: Date; a: number; b: string};

type StrArrOrString = string[] | string;

type NonDiscCompactUnion = {a: number; at: Date} | {b: string; at: Date};

type EnvelopedSubWrapUnion = {kind: 'a'; payload: Date} | {kind: 'b'; payload: string} | string[];

type MixedIndexUnion = {id: string; inner: {n: number}} | Record<string, number>;

interface RecNode {
  val: number;
  next?: RecNode;
}

interface HybridRec {
  id: string;
  [k: `d_${string}`]: Date;
}

const ISO = '2026-07-01T12:00:00.000Z';

describe('parse phase 6: mutate strategy', () => {
  it('static and reflection forms resolve to the same function', () => {
    const sample: UserObj = {name: 'Ada', createdAt: new Date(ISO)};
    expect(createParseFn<UserObj>(undefined, {strategy: 'mutate'})).toBe(createParseFn(sample, {strategy: 'mutate'}));
    expect(createParseFn<UserObj>(undefined, {strategy: 'mutate', checkUnknowns: true})).toBe(
      createParseFn(sample, {strategy: 'mutate', checkUnknowns: true})
    );
    const uSample = {kind: 'a', x: 1, at: new Date(ISO)} as DiscUnion;
    expect(createParseFn<DiscUnion>(undefined, {strategy: 'mutate', checkUnionUnknowns: true})).toBe(
      createParseFn(uSample, {strategy: 'mutate', checkUnionUnknowns: true})
    );
  });

  it('mutates objects and nested containers in place while keeping unknown keys (static & reflection)', () => {
    const parseStatic = createParseFn<NestedObj>(undefined, {strategy: 'mutate'});
    const sample: NestedObj = {
      user: {name: 'Ada', createdAt: new Date(ISO)},
      tags: ['a'],
      link: new URL('https://mion.io'),
      count: 10n,
    };
    const parseRefl = createParseFn(sample, {strategy: 'mutate'});
    const oracle = createReferenceParse<NestedObj>(
      createRestoreFromJsonFn<NestedObj>(undefined, {strategy: 'mutate'}),
      createValidateFn<NestedObj>()
    );

    const validWire = {
      user: {name: 'Ada', createdAt: ISO, extraUser: 'keep-me'},
      tags: ['x', 'y'],
      link: 'https://mion.io/docs',
      count: '42',
      extraRoot: 99,
    };
    const inPlace = deepCloneForRoundTrip(validWire) as Record<string, unknown>;
    const userBefore = inPlace.user;
    const tagsBefore = inPlace.tags;
    const result = parseStatic(inPlace) as Record<string, unknown>;
    expect(result).toBe(inPlace);
    expect(result.user).toBe(userBefore);
    expect(result.tags).toBe(tagsBefore);
    expect((result.user as Record<string, unknown>).extraUser).toBe('keep-me');
    expect(result.extraRoot).toBe(99);
    expect((result.user as UserObj).createdAt).toBeInstanceOf(Date);
    expect(result.link instanceof URL).toBe(true);
    expect(result.count).toBe(42n);

    const inputs: unknown[] = [
      validWire,
      {user: {name: 'Ada', createdAt: 'not-a-date'}, tags: [], link: 'https://mion.io', count: '1'},
      {user: {name: 'Ada', createdAt: ISO}, tags: [123], link: 'https://mion.io', count: '1'},
      {user: {name: 'Ada', createdAt: ISO}, tags: [], link: 'https://mion.io', count: 'not-bigint'},
    ];
    for (const input of inputs) {
      assertParseMatchesOracle(parseStatic, oracle, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseRefl, oracle, deepCloneForRoundTrip(input), {allowInputMutation: true});
    }
    expectValidationError(parseStatic, null, 'object');
    expectValidationError(parseRefl, null, 'object');
  });

  it('enforces checkUnknowns in mutate mode (static & reflection)', () => {
    const parseStrict = createParseFn<UserObj>(undefined, {strategy: 'mutate', checkUnknowns: true});
    const sample: UserObj = {name: 'Ada', createdAt: new Date(ISO)};
    const parseStrictRefl = createParseFn(sample, {strategy: 'mutate', checkUnknowns: true});
    const oracle = createReferenceParse<UserObj>(
      createRestoreFromJsonFn<UserObj>(undefined, {strategy: 'mutate'}),
      createValidateFn<UserObj>(undefined, {checkUnknowns: true})
    );

    const inputs: unknown[] = [
      {name: 'Ada', createdAt: ISO},
      {name: 'Ada', createdAt: ISO, note: 'hi'},
      {name: 'Ada', createdAt: ISO, rogue: 1},
      {name: 'Ada', createdAt: 123},
    ];
    for (const input of inputs) {
      assertParseMatchesOracle(parseStrict, oracle, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseStrictRefl, oracle, deepCloneForRoundTrip(input), {allowInputMutation: true});
    }
    expectValidationError(parseStrict, {name: 'Ada', createdAt: ISO, rogue: 1}, 'never');
  });

  it('reads a ReadonlyMap and a ReadonlySet as their writable twins (static & reflection)', () => {
    type Shelves = {byName: ReadonlyMap<string, UserObj>; dates: ReadonlySet<Date>};
    const makeSample = (): Shelves => ({
      byName: new Map([['k', {name: 'Ada', createdAt: new Date(ISO)}]]),
      dates: new Set([new Date(ISO)]),
    });
    const sample = makeSample();
    const encode = createJsonEncoderFn<Shelves>(undefined, {strategy: 'mutate'});
    const parse = createParseFn<Shelves>(undefined, {strategy: 'mutate'});
    expect(createParseFn(sample, {strategy: 'mutate'})).toBe(parse);
    const oracle = createReferenceParse<Shelves>(
      createRestoreFromJsonFn<Shelves>(undefined, {strategy: 'mutate'}),
      createValidateFn<Shelves>()
    );
    const wire = encodeToWire(encode, makeSample());
    assertParseMatchesOracle(parse, oracle, deepCloneForRoundTrip(wire), {allowInputMutation: true});
    expect(parse(wire)).toEqual(sample);
  });

  it('mutates arrays, maps, sets, and records in place (static & reflection)', () => {
    const parseArr = createParseFn<Date[]>(undefined, {strategy: 'mutate'});
    const arrSample: Date[] = [new Date(ISO)];
    const parseArrRefl = createParseFn(arrSample, {strategy: 'mutate'});
    const rawArr = [ISO];
    expect(parseArr(rawArr)).toBe(rawArr);
    expect(rawArr[0]).toBeInstanceOf(Date);
    const rawArrRefl = [ISO];
    expect(parseArrRefl(rawArrRefl)).toBe(rawArrRefl);
    expect(rawArrRefl[0]).toBeInstanceOf(Date);

    const parseMap = createParseFn<Map<string, UserObj>>(undefined, {strategy: 'mutate'});
    const mapSample: Map<string, UserObj> = new Map([['k', {name: 'Ada', createdAt: new Date(ISO)}]]);
    const parseMapRefl = createParseFn(mapSample, {strategy: 'mutate'});
    const oracleMap = createReferenceParse<Map<string, UserObj>>(
      createRestoreFromJsonFn<Map<string, UserObj>>(undefined, {strategy: 'mutate'}),
      createValidateFn<Map<string, UserObj>>()
    );
    const mapWire = [['k1', {name: 'Ada', createdAt: ISO, extra: 1}]];
    assertParseMatchesOracle(parseMap, oracleMap, deepCloneForRoundTrip(mapWire), {allowInputMutation: true});
    assertParseMatchesOracle(parseMapRefl, oracleMap, deepCloneForRoundTrip(mapWire), {allowInputMutation: true});

    const parseSet = createParseFn<Set<Date>>(undefined, {strategy: 'mutate'});
    const setSample: Set<Date> = new Set([new Date(ISO)]);
    const parseSetRefl = createParseFn(setSample, {strategy: 'mutate'});
    const oracleSet = createReferenceParse<Set<Date>>(
      createRestoreFromJsonFn<Set<Date>>(undefined, {strategy: 'mutate'}),
      createValidateFn<Set<Date>>()
    );
    for (const input of [[ISO], ['bad-date']]) {
      assertParseMatchesOracle(parseSet, oracleSet, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseSetRefl, oracleSet, deepCloneForRoundTrip(input), {allowInputMutation: true});
    }

    const parseRec = createParseFn<HybridRec>(undefined, {strategy: 'mutate'});
    const recSample: HybridRec = {id: 'r1', d_at: new Date(ISO)};
    const parseRecRefl = createParseFn(recSample, {strategy: 'mutate'});
    const oracleRec = createReferenceParse<HybridRec>(
      createRestoreFromJsonFn<HybridRec>(undefined, {strategy: 'mutate'}),
      createValidateFn<HybridRec>()
    );
    for (const input of [
      {id: 'r1', d_at: ISO},
      {id: 'r1', d_at: 'bad'},
      {id: 'r1', rogue: ISO},
    ]) {
      assertParseMatchesOracle(parseRec, oracleRec, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseRecRefl, oracleRec, deepCloneForRoundTrip(input), {allowInputMutation: true});
    }
  });

  it('handles discriminated, non-discriminated, and enveloped unions without corrupting earlier arms', () => {
    const parseDisc = createParseFn<DiscUnion>(undefined, {strategy: 'mutate'});
    const discSample = {kind: 'a', x: 1, at: new Date(ISO)} as DiscUnion;
    const parseDiscRefl = createParseFn(discSample, {strategy: 'mutate'});
    const parseDiscUnionKeys = createParseFn<DiscUnion>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
    const parseDiscUnionKeysRefl = createParseFn(discSample, {strategy: 'mutate', checkUnionUnknowns: true});
    const oracleDisc = createReferenceParse<DiscUnion>(
      createRestoreFromJsonFn<DiscUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<DiscUnion>()
    );
    const oracleDiscUnionKeys = createReferenceParse<DiscUnion>(
      createRestoreFromJsonFn<DiscUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<DiscUnion>(undefined, {checkUnionUnknowns: true})
    );

    const discInputs: unknown[] = [
      {kind: 'a', x: 1, at: ISO},
      {kind: 'a', x: 1, at: ISO, y: 'foreign'},
      {kind: 'b', y: 'ok', note: 'n'},
      {kind: 'b', y: 'ok', x: 99},
      {kind: 'c'},
    ];
    for (const input of discInputs) {
      assertParseMatchesOracle(parseDisc, oracleDisc, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseDiscRefl, oracleDisc, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseDiscUnionKeys, oracleDiscUnionKeys, deepCloneForRoundTrip(input), {
        allowInputMutation: true,
      });
      assertParseMatchesOracle(parseDiscUnionKeysRefl, oracleDiscUnionKeys, deepCloneForRoundTrip(input), {
        allowInputMutation: true,
      });
    }

    // Arm 1 failing on `val` must not mutate shared `at` before arm 2 runs.
    const parseNonDisc = createParseFn<NonDiscDateUnion>(undefined, {strategy: 'mutate'});
    const nonDiscSample = {at: new Date(ISO), val: 'hi'} as NonDiscDateUnion;
    const parseNonDiscRefl = createParseFn(nonDiscSample, {strategy: 'mutate'});
    const arm2Wire: unknown = {at: ISO, val: 'hello', extra: 7};
    const parsedArm2 = parseNonDisc(deepCloneForRoundTrip(arm2Wire)) as Record<string, unknown>;
    expect(parsedArm2.at).toBeInstanceOf(Date);
    expect(parsedArm2.val).toBe('hello');
    expect(parsedArm2.extra).toBe(7);
    const parsedArm2Refl = parseNonDiscRefl(deepCloneForRoundTrip(arm2Wire)) as Record<string, unknown>;
    expect(parsedArm2Refl.at).toBeInstanceOf(Date);
    expect(parsedArm2Refl.extra).toBe(7);

    // Arm 0 must reject extra key `b` before mutating `at` so arm 1 succeeds.
    const parseSubset = createParseFn<SubsetDateUnion>(undefined, {strategy: 'mutate', checkUnionUnknowns: true});
    const subsetSample = {at: new Date(ISO), a: 1, b: 'ok'} as SubsetDateUnion;
    const parseSubsetRefl = createParseFn(subsetSample, {strategy: 'mutate', checkUnionUnknowns: true});
    const oracleSubset = createReferenceParse<SubsetDateUnion>(
      createRestoreFromJsonFn<SubsetDateUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<SubsetDateUnion>(undefined, {checkUnionUnknowns: true})
    );
    const subsetInputs: unknown[] = [
      {at: ISO, a: 1},
      {at: ISO, a: 1, b: 'hello'},
      {at: ISO, a: 1, b: 'hello', rogue: true},
    ];
    for (const input of subsetInputs) {
      assertParseMatchesOracle(parseSubset, oracleSubset, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseSubsetRefl, oracleSubset, deepCloneForRoundTrip(input), {allowInputMutation: true});
    }

    const parseArrUnion = createParseFn<StrArrOrString>(undefined, {strategy: 'mutate'});
    const arrUnionSample = ['a'] as StrArrOrString;
    const parseArrUnionRefl = createParseFn(arrUnionSample, {strategy: 'mutate'});
    const oracleArrUnion = createReferenceParse<StrArrOrString>(
      createRestoreFromJsonFn<StrArrOrString>(undefined, {strategy: 'mutate'}),
      createValidateFn<StrArrOrString>()
    );
    for (const input of [['a', 'b'], ['a', 123], 'hello', 123]) {
      assertParseMatchesOracle(parseArrUnion, oracleArrUnion, deepCloneForRoundTrip(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseArrUnionRefl, oracleArrUnion, deepCloneForRoundTrip(input), {allowInputMutation: true});
    }

    const encEnv = createJsonEncoderFn<EnvelopedSubWrapUnion>(undefined, {strategy: 'mutate'});
    const parseEnv = createParseFn<EnvelopedSubWrapUnion>(undefined, {strategy: 'mutate'});
    const envSample = {kind: 'a', payload: new Date(ISO)} as EnvelopedSubWrapUnion;
    const parseEnvRefl = createParseFn(envSample, {strategy: 'mutate'});
    const oracleEnv = createReferenceParse<EnvelopedSubWrapUnion>(
      createRestoreFromJsonFn<EnvelopedSubWrapUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<EnvelopedSubWrapUnion>()
    );
    const envValues: EnvelopedSubWrapUnion[] = [
      {kind: 'a', payload: new Date(ISO)},
      {kind: 'b', payload: 'text'},
      ['one', 'two'],
    ];
    for (const value of envValues) {
      const wire = encodeToWire(encEnv, deepCloneForRoundTrip(value));
      assertParseMatchesOracle(parseEnv, oracleEnv, deepCloneForRoundTrip(wire), {allowInputMutation: true});
      assertParseMatchesOracle(parseEnvRefl, oracleEnv, deepCloneForRoundTrip(wire), {allowInputMutation: true});
    }
  });

  it('handles recursive types and circular-reference guard in mutate mode', () => {
    const parseRec = createParseFn<RecNode>(undefined, {strategy: 'mutate', rejectCircularRefs: true});
    const sample: RecNode = {val: 1, next: {val: 2}};
    const parseRecRefl = createParseFn(sample, {strategy: 'mutate', rejectCircularRefs: true});

    const wire = {val: 1, next: {val: 2, extra: true}};
    const parsed = parseRec(wire) as RecNode & {next?: {extra?: boolean}};
    expect(parsed).toBe(wire);
    expect(parsed.next?.extra).toBe(true);
    expect(parseRecRefl({val: 3})).toEqual({val: 3});

    const cyclic: Record<string, unknown> = {val: 1};
    cyclic.next = cyclic;
    expect(() => parseRec(cyclic)).toThrow(CircularReferenceError);
    expect(() => parseRecRefl(cyclic)).toThrow(CircularReferenceError);
  });
});

describe('parse phase 6: compact strategy', () => {
  it('static and reflection forms resolve to the same function', () => {
    const sample: UserObj = {name: 'Ada', createdAt: new Date(ISO)};
    expect(createParseFn<UserObj>(undefined, {strategy: 'compact'})).toBe(createParseFn(sample, {strategy: 'compact'}));
    const uSample = {kind: 'a', x: 1, at: new Date(ISO)} as DiscUnion;
    expect(createParseFn<DiscUnion>(undefined, {strategy: 'compact', checkUnionUnknowns: true})).toBe(
      createParseFn(uSample, {strategy: 'compact', checkUnionUnknowns: true})
    );
  });

  it('decodes and validates compact positional objects and rejects wrong arity (static & reflection)', () => {
    const enc = createJsonEncoderFn<NestedObj>(undefined, {strategy: 'compact'});
    const parseStatic = createParseFn<NestedObj>(undefined, {strategy: 'compact'});
    const sample: NestedObj = {
      user: {name: 'Ada', createdAt: new Date(ISO)},
      tags: ['a'],
      link: new URL('https://mion.io'),
      count: 10n,
    };
    const parseRefl = createParseFn(sample, {strategy: 'compact'});
    const oracle = createReferenceParse<NestedObj>(
      createRestoreFromJsonFn<NestedObj>(undefined, {strategy: 'compact'}),
      createValidateFn<NestedObj>()
    );

    const values: NestedObj[] = [
      sample,
      {
        user: {name: 'Grace', createdAt: new Date(ISO), note: 'pioneer'},
        tags: ['x', 'y'],
        link: new URL('https://mion.io/runtypes'),
        count: 99n,
      },
    ];
    for (const value of values) {
      const wire = encodeToWire(enc, value);
      assertParseMatchesOracle(parseStatic, oracle, wire);
      assertParseMatchesOracle(parseRefl, oracle, wire);
    }

    expectValidationError(parseStatic, {user: ['Ada', ISO, 0], tags: [], link: 'https://mion.io', count: '1'}, 'object');
    expectValidationError(parseStatic, [['Ada', ISO, 0], [], 'https://mion.io'], 'object');
    expectValidationError(parseStatic, [['Ada', ISO, 0], [], 'https://mion.io', '1', 'extra-slot'], 'object');
    expectValidationError(parseStatic, [['Ada', 'not-a-date', 0], [], 'https://mion.io', '1'], 'date');
  });

  it('reads a ReadonlyMap and a ReadonlySet as their writable twins (static & reflection)', () => {
    type Shelves = {byName: ReadonlyMap<string, UserObj>; dates: ReadonlySet<Date>};
    const makeSample = (): Shelves => ({
      byName: new Map([['k', {name: 'Ada', createdAt: new Date(ISO)}]]),
      dates: new Set([new Date(ISO)]),
    });
    const sample = makeSample();
    const encode = createJsonEncoderFn<Shelves>(undefined, {strategy: 'compact'});
    const parse = createParseFn<Shelves>(undefined, {strategy: 'compact'});
    expect(createParseFn(sample, {strategy: 'compact'})).toBe(parse);
    const oracle = createReferenceParse<Shelves>(
      createRestoreFromJsonFn<Shelves>(undefined, {strategy: 'compact'}),
      createValidateFn<Shelves>()
    );
    const wire = encodeToWire(encode, makeSample());
    assertParseMatchesOracle(parse, oracle, deepCloneForRoundTrip(wire));
    expect(parse(wire)).toEqual(sample);
  });

  it('handles compact arrays, tuples, maps, sets, and keyed index-signature objects', () => {
    const encArr = createJsonEncoderFn<UserObj[]>(undefined, {strategy: 'compact'});
    const parseArr = createParseFn<UserObj[]>(undefined, {strategy: 'compact'});
    const arrSample: UserObj[] = [{name: 'Ada', createdAt: new Date(ISO)}];
    const parseArrRefl = createParseFn(arrSample, {strategy: 'compact'});
    const oracleArr = createReferenceParse<UserObj[]>(
      createRestoreFromJsonFn<UserObj[]>(undefined, {strategy: 'compact'}),
      createValidateFn<UserObj[]>()
    );
    const arrWire = encodeToWire(encArr, arrSample);
    assertParseMatchesOracle(parseArr, oracleArr, arrWire);
    assertParseMatchesOracle(parseArrRefl, oracleArr, arrWire);

    const encTup = createJsonEncoderFn<[UserObj, Date]>(undefined, {strategy: 'compact'});
    const parseTup = createParseFn<[UserObj, Date]>(undefined, {strategy: 'compact'});
    const tupSample: [UserObj, Date] = [{name: 'Ada', createdAt: new Date(ISO)}, new Date(ISO)];
    const parseTupRefl = createParseFn(tupSample, {strategy: 'compact'});
    const oracleTup = createReferenceParse<[UserObj, Date]>(
      createRestoreFromJsonFn<[UserObj, Date]>(undefined, {strategy: 'compact'}),
      createValidateFn<[UserObj, Date]>()
    );
    const tupWire = encodeToWire(encTup, tupSample);
    assertParseMatchesOracle(parseTup, oracleTup, tupWire);
    assertParseMatchesOracle(parseTupRefl, oracleTup, tupWire);
    assertParseMatchesOracle(parseTup, oracleTup, [['Ada', 'bad-date', 0], ISO]);

    const encMap = createJsonEncoderFn<Map<string, UserObj>>(undefined, {strategy: 'compact'});
    const parseMap = createParseFn<Map<string, UserObj>>(undefined, {strategy: 'compact'});
    const mapSample: Map<string, UserObj> = new Map([['u', {name: 'Ada', createdAt: new Date(ISO)}]]);
    const parseMapRefl = createParseFn(mapSample, {strategy: 'compact'});
    const oracleMap = createReferenceParse<Map<string, UserObj>>(
      createRestoreFromJsonFn<Map<string, UserObj>>(undefined, {strategy: 'compact'}),
      createValidateFn<Map<string, UserObj>>()
    );
    const mapWire = encodeToWire(encMap, mapSample);
    assertParseMatchesOracle(parseMap, oracleMap, mapWire);
    assertParseMatchesOracle(parseMapRefl, oracleMap, mapWire);

    const encSet = createJsonEncoderFn<Set<UserObj>>(undefined, {strategy: 'compact'});
    const parseSet = createParseFn<Set<UserObj>>(undefined, {strategy: 'compact'});
    const setSample: Set<UserObj> = new Set<UserObj>([{name: 'Ada', createdAt: new Date(ISO)}]);
    const parseSetRefl = createParseFn(setSample, {strategy: 'compact'});
    const oracleSet = createReferenceParse<Set<UserObj>>(
      createRestoreFromJsonFn<Set<UserObj>>(undefined, {strategy: 'compact'}),
      createValidateFn<Set<UserObj>>()
    );
    const setWire = encodeToWire(encSet, setSample);
    assertParseMatchesOracle(parseSet, oracleSet, setWire);
    assertParseMatchesOracle(parseSetRefl, oracleSet, setWire);
    assertParseMatchesOracle(parseSet, oracleSet, [['Ada', 'bad-date', 0]]);

    const encRec = createJsonEncoderFn<HybridRec>(undefined, {strategy: 'compact'});
    const parseRec = createParseFn<HybridRec>(undefined, {strategy: 'compact'});
    const recSample: HybridRec = {id: 'h1', d_at: new Date(ISO)};
    const parseRecRefl = createParseFn(recSample, {strategy: 'compact'});
    const oracleRec = createReferenceParse<HybridRec>(
      createRestoreFromJsonFn<HybridRec>(undefined, {strategy: 'compact'}),
      createValidateFn<HybridRec>()
    );
    const recWire = encodeToWire(encRec, recSample);
    assertParseMatchesOracle(parseRec, oracleRec, recWire);
    assertParseMatchesOracle(parseRecRefl, oracleRec, recWire);
    assertParseMatchesOracle(parseRec, oracleRec, {id: 'h1', rogue: ISO});
  });

  it('handles compact discriminated, non-discriminated, enveloped, and index-signature unions + checkUnionUnknowns', () => {
    const encDisc = createJsonEncoderFn<DiscUnion>(undefined, {strategy: 'compact'});
    const parseDisc = createParseFn<DiscUnion>(undefined, {strategy: 'compact'});
    const parseDiscUnionKeys = createParseFn<DiscUnion>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
    const parseDiscStrict = createParseFn<DiscUnion>(undefined, {strategy: 'compact', checkUnknowns: true});
    const discSample = {kind: 'a', x: 1, at: new Date(ISO)} as DiscUnion;
    const parseDiscRefl = createParseFn(discSample, {strategy: 'compact'});
    const oracleDisc = createReferenceParse<DiscUnion>(
      createRestoreFromJsonFn<DiscUnion>(undefined, {strategy: 'compact'}),
      createValidateFn<DiscUnion>()
    );
    const oracleDiscUnionKeys = createReferenceParse<DiscUnion>(
      createRestoreFromJsonFn<DiscUnion>(undefined, {strategy: 'compact'}),
      createValidateFn<DiscUnion>(undefined, {checkUnionUnknowns: true})
    );

    const discValues: DiscUnion[] = [
      {kind: 'a', x: 7, at: new Date(ISO)},
      {kind: 'b', y: 'hello'},
      {kind: 'b', y: 'hello', note: 'extra'},
    ];
    for (const value of discValues) {
      const wire = encodeToWire(encDisc, value);
      assertParseMatchesOracle(parseDisc, oracleDisc, wire);
      assertParseMatchesOracle(parseDiscRefl, oracleDisc, wire);
      assertParseMatchesOracle(parseDiscUnionKeys, oracleDiscUnionKeys, wire);
      assertParseMatchesOracle(parseDiscStrict, oracleDiscUnionKeys, wire);
    }

    const wireWithForeignSlot = encodeToWire(encDisc, {kind: 'a', x: 7, at: new Date(ISO)}) as unknown[];
    const absentIdx = wireWithForeignSlot.findIndex((el) => el === 0 || el === null);
    expect(absentIdx).toBeGreaterThanOrEqual(0);
    wireWithForeignSlot[absentIdx] = 'foreign-b-value';
    expectValidationError(parseDiscUnionKeys, wireWithForeignSlot, 'union');
    expectValidationError(parseDiscStrict, wireWithForeignSlot, 'union');

    const encNonDisc = createJsonEncoderFn<NonDiscCompactUnion>(undefined, {strategy: 'compact'});
    const parseNonDisc = createParseFn<NonDiscCompactUnion>(undefined, {strategy: 'compact'});
    const nonDiscSample = {a: 1, at: new Date(ISO)} as NonDiscCompactUnion;
    const parseNonDiscRefl = createParseFn(nonDiscSample, {strategy: 'compact'});
    const parseNonDiscKeys = createParseFn<NonDiscCompactUnion>(undefined, {strategy: 'compact', checkUnionUnknowns: true});
    const oracleNonDisc = createReferenceParse<NonDiscCompactUnion>(
      createRestoreFromJsonFn<NonDiscCompactUnion>(undefined, {strategy: 'compact'}),
      createValidateFn<NonDiscCompactUnion>()
    );
    const oracleNonDiscKeys = createReferenceParse<NonDiscCompactUnion>(
      createRestoreFromJsonFn<NonDiscCompactUnion>(undefined, {strategy: 'compact'}),
      createValidateFn<NonDiscCompactUnion>(undefined, {checkUnionUnknowns: true})
    );
    for (const value of [
      {a: 1, at: new Date(ISO)},
      {b: 'ok', at: new Date(ISO)},
    ] as NonDiscCompactUnion[]) {
      const wire = encodeToWire(encNonDisc, value);
      assertParseMatchesOracle(parseNonDisc, oracleNonDisc, wire);
      assertParseMatchesOracle(parseNonDiscRefl, oracleNonDisc, wire);
      assertParseMatchesOracle(parseNonDiscKeys, oracleNonDiscKeys, wire);
    }
    const nonDiscForeign = encodeToWire(encNonDisc, {a: 1, at: new Date(ISO)}) as unknown[];
    const ndAbsent = nonDiscForeign.findIndex((el) => el === 0 || el === null);
    expect(ndAbsent).toBeGreaterThanOrEqual(0);
    nonDiscForeign[ndAbsent] = 'extra-b';
    expectValidationError(parseNonDiscKeys, nonDiscForeign, 'union');

    const encEnv = createJsonEncoderFn<EnvelopedSubWrapUnion>(undefined, {strategy: 'compact'});
    const parseEnv = createParseFn<EnvelopedSubWrapUnion>(undefined, {strategy: 'compact'});
    const envSample = {kind: 'a', payload: new Date(ISO)} as EnvelopedSubWrapUnion;
    const parseEnvRefl = createParseFn(envSample, {strategy: 'compact'});
    const oracleEnv = createReferenceParse<EnvelopedSubWrapUnion>(
      createRestoreFromJsonFn<EnvelopedSubWrapUnion>(undefined, {strategy: 'compact'}),
      createValidateFn<EnvelopedSubWrapUnion>()
    );
    for (const value of [
      {kind: 'a', payload: new Date(ISO)},
      {kind: 'b', payload: 'text'},
      ['p', 'q'],
    ] as EnvelopedSubWrapUnion[]) {
      const wire = encodeToWire(encEnv, value);
      assertParseMatchesOracle(parseEnv, oracleEnv, wire);
      assertParseMatchesOracle(parseEnvRefl, oracleEnv, wire);
    }

    // Index-signature member keeps the top level keyed while nested objects positionalize.
    const encMixed = createJsonEncoderFn<MixedIndexUnion>(undefined, {strategy: 'compact'});
    const parseMixed = createParseFn<MixedIndexUnion>(undefined, {strategy: 'compact'});
    const mixedSample = {id: 'm1', inner: {n: 5}} as MixedIndexUnion;
    const parseMixedRefl = createParseFn(mixedSample, {strategy: 'compact'});
    const oracleMixed = createReferenceParse<MixedIndexUnion>(
      createRestoreFromJsonFn<MixedIndexUnion>(undefined, {strategy: 'compact'}),
      createValidateFn<MixedIndexUnion>()
    );
    for (const value of [
      {id: 'm1', inner: {n: 5}},
      {a: 1, b: 2},
    ] as MixedIndexUnion[]) {
      const wire = encodeToWire(encMixed, value);
      assertParseMatchesOracle(parseMixed, oracleMixed, wire);
      assertParseMatchesOracle(parseMixedRefl, oracleMixed, wire);
    }
  });

  it('handles recursive compact types and rejects circular positional arrays', () => {
    const enc = createJsonEncoderFn<RecNode>(undefined, {strategy: 'compact'});
    const parseRec = createParseFn<RecNode>(undefined, {strategy: 'compact', rejectCircularRefs: true});
    const sample: RecNode = {val: 1, next: {val: 2}};
    const parseRecRefl = createParseFn(sample, {strategy: 'compact', rejectCircularRefs: true});
    const oracle = createReferenceParse<RecNode>(
      createRestoreFromJsonFn<RecNode>(undefined, {strategy: 'compact'}),
      createValidateFn<RecNode>()
    );

    const wire = encodeToWire(enc, {val: 1, next: {val: 2, next: {val: 3}}});
    assertParseMatchesOracle(parseRec, oracle, wire);
    assertParseMatchesOracle(parseRecRefl, oracle, wire);

    const cyclicPositional: unknown[] = [1, null];
    cyclicPositional[1] = cyclicPositional;
    expect(() => parseRec(cyclicPositional)).toThrow(CircularReferenceError);
    expect(() => parseRecRefl(cyclicPositional)).toThrow(CircularReferenceError);
  });
});
