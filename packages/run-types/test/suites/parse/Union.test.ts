import {describe, expect, it} from 'vitest';
import {
  createJsonDecoderFn,
  createJsonEncoderFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {unregisterClassSerializer} from '../../../src/runtypes/classSerializerRegistry.ts';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {
  assertParseMatchesOracle,
  createReferenceParse,
  encodeToWire,
  expectThrowsTypeError,
  expectValidationError,
} from './oracle.ts';

type AtomicUnion = string | number;
type LiteralUnion = 'open' | 'closed' | 0 | true;
type NullableUnion = string | null;
type OptionalUnion = string | undefined;
type NullableOptionalUnion = string | null | undefined;
interface OptionalHolder {
  opt: OptionalUnion;
  both: NullableOptionalUnion;
}
type FormattedUnion = TF.Email | TF.String<{minLength: 10}>;
type SharedNumFmtUnion = TF.Number<{lt: 10}> | TF.Number<{gt: 20}>;
type SharedObjFmtUnion = {age: TF.Number<{lt: 10}>} | {age: TF.Number<{gt: 20}>};
type SharedDatedObjFmtUnion = {joined: Date; age: TF.Number<{lt: 10}>} | {joined: Date; age: TF.Number<{gt: 20}>};
type SharedMixedObjFmtUnion = {age: TF.Number<{lt: 10}>} | {age: TF.Number<{gt: 20}>} | {label: string};
type SharedArrFmtUnion = TF.Number<{lt: 10}>[] | TF.Number<{gt: 20}>[];
type SharedTupFmtUnion = [TF.Number<{lt: 10}>, TF.String<{minLength: 3}>?] | [TF.Number<{gt: 20}>, TF.String<{maxLength: 2}>?];
type SharedContainsUnion =
  | TF.FormattedArray<number[], {contains: TF.Number<{lt: 10}>}>
  | TF.FormattedArray<number[], {contains: TF.Number<{gt: 20}>}>;
type SharedUnconstrainedObjUnion = {age: TF.Number<{gt: 20}>} | {age: number};

interface DiscA {
  kind: 'a';
  x: number;
}
interface DiscB {
  kind: 'b';
  y: string;
}
type DiscObjUnion = DiscA | DiscB;
type AtomicOrDiscUnion = string | DiscA | DiscB;

interface SubDate {
  kind: 'date';
  data: Date;
}
interface SubBigInt {
  kind: 'big';
  data: bigint;
}
type SubWrapDiscUnion = SubDate | SubBigInt;

interface OptSubDate {
  kind: 'date';
  data?: Date;
}
interface OptSubBigInt {
  kind: 'big';
  data?: bigint;
}
type OptSubWrapUnion = OptSubDate | OptSubBigInt;

interface PlainSubDate {
  data: Date;
}
interface PlainSubBigInt {
  data: bigint;
}
type SubWrapNonDiscUnion = PlainSubDate | PlainSubBigInt;
// `v` is also the generated fn's argument name.
type SubWrapNamedV = {v: Date} | {v: bigint};
const expectUnionAt = (fn: () => unknown, path: string, got: string) =>
  expect(fn).toThrow(`rt-parse-validation-error: expected union at ${path}, got ${got}`);
// A native binary's checked JSON read refuses the bad wire first, at the same path, as the pair array it expected.
const expectDecodeUnionAt = (fn: () => unknown, path: string, got: string) => {
  const escapedPath = path.replace(/[$.[\]]/g, '\\$&');
  expect(fn).toThrow(new RegExp(`^rt-parse-validation-error: expected (union|array) at ${escapedPath}, got ${got}$`));
};

interface User {
  name: string;
  joined: Date;
}
type MixedUnion = Date | User | bigint;

interface NestedA {
  kind: 'a';
  payload: Date | string;
}
interface NestedB {
  kind: 'b';
  payload: number | boolean;
}
type NestedUnion = NestedA | NestedB;
type TupleBesideStamp = Date | string | [number, string];
type TupleOrString = [number, string] | string;
type TagTupleBesideStamp = [0, string] | Date | string;
type TagTupleOrNumber = [0, string] | number;
type StampTupleOrString = [Date | string, number] | string;
type StampTuples = [Date, number] | [string, number];
const at0 = new Date(0);
const iso0 = '1970-01-01T00:00:00.000Z';

interface OnlyA {
  a: string;
  nested?: {tag: string};
}
interface OnlyB {
  b: number;
}
type NonDiscObjUnion = OnlyA | OnlyB;

interface WeakA {
  a?: string;
}
interface WeakB {
  b?: number;
}
type WeakObjUnion = WeakA | WeakB;

type SingleObjUnion = OnlyA | number;

class TagItem {
  constructor(public tag: string) {}
}
type ClassOrObjUnion = TagItem | OnlyB;

describe('parse phase 4: unions (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample = {name: 'Ada', joined: new Date('2026-01-01T00:00:00.000Z')} as MixedUnion;
    expect(getRunTypeId<MixedUnion>()).toBe(getRunTypeId(sample));
    expect(createParseFn<MixedUnion>()).toBe(createParseFn(sample));
  });

  it('bare atomic union string | number (static)', () => {
    const parse = createParseFn<AtomicUnion>();
    const oracle = createReferenceParse<AtomicUnion>(createRestoreFromJsonFn<AtomicUnion>(), createValidateFn<AtomicUnion>());
    for (const input of ['hello', 0, 42, -3.5, true, null, undefined, {}, []]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, Number.NaN, 'union');
    expectValidationError(parse, Number.POSITIVE_INFINITY, 'union');
    expectValidationError(parse, true, 'union');
  });

  it('bare atomic union string | number (reflection)', () => {
    const sample = 'hi' as AtomicUnion;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<AtomicUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of ['hello', 42, false, null, {}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, Number.NaN, 'union');
  });

  it('literal union dispatches bare (static)', () => {
    const parse = createParseFn<LiteralUnion>();
    const oracle = createReferenceParse<LiteralUnion>(createRestoreFromJsonFn<LiteralUnion>(), createValidateFn<LiteralUnion>());
    for (const input of ['open', 'closed', 0, true, 'other', 1, false, null]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, 'other', 'union');
  });

  it('literal union dispatches bare (reflection)', () => {
    const sample = 'open' as LiteralUnion;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<LiteralUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of ['open', 'closed', 0, true, 'other', 1]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('nullable and optional unions (static)', () => {
    const parseNull = createParseFn<NullableUnion>();
    const oracleNull = createReferenceParse<NullableUnion>(
      createRestoreFromJsonFn<NullableUnion>(),
      createValidateFn<NullableUnion>()
    );
    for (const input of ['ok', null, 123, undefined]) {
      assertParseMatchesOracle(parseNull, oracleNull, input);
    }

    const encOpt = createJsonEncoderFn<OptionalUnion>();
    const parseOpt = createParseFn<OptionalUnion>();
    const oracleOpt = createReferenceParse<OptionalUnion>(
      createRestoreFromJsonFn<OptionalUnion>(),
      createValidateFn<OptionalUnion>()
    );
    for (const val of ['ok', undefined] as OptionalUnion[]) {
      assertParseMatchesOracle(parseOpt, oracleOpt, encodeToWire(encOpt, val));
    }
    // No member collides: the string is its own wire and a pair spelling is refused.
    assertParseMatchesOracle(parseOpt, oracleOpt, 'bare-string');
    expect(parseOpt('bare-string')).toBe('bare-string');
    expect(() => parseOpt([0, 'x'])).toThrow('rt-parse-validation-error: expected union at $, got array');

    const encBoth = createJsonEncoderFn<NullableOptionalUnion>();
    const parseBoth = createParseFn<NullableOptionalUnion>();
    const oracleBoth = createReferenceParse<NullableOptionalUnion>(
      createRestoreFromJsonFn<NullableOptionalUnion>(),
      createValidateFn<NullableOptionalUnion>()
    );
    for (const val of ['ok', null, undefined] as NullableOptionalUnion[]) {
      assertParseMatchesOracle(parseBoth, oracleBoth, encodeToWire(encBoth, val));
    }
  });

  it('nullable and optional unions (reflection)', () => {
    const sampleNull = 'ok' as NullableUnion;
    const parseNull = createParseFn(sampleNull);
    const oracleNull = createReferenceParse<NullableUnion>(createRestoreFromJsonFn(sampleNull), createValidateFn(sampleNull));
    for (const input of ['ok', null, 123, undefined]) {
      assertParseMatchesOracle(parseNull, oracleNull, input);
    }

    const holderSample: OptionalHolder = {opt: 'ok', both: null};
    const encHolder = createJsonEncoderFn(holderSample);
    const parseHolder = createParseFn(holderSample);
    const oracleHolder = createReferenceParse<OptionalHolder>(
      createRestoreFromJsonFn(holderSample),
      createValidateFn(holderSample)
    );
    for (const val of [
      {opt: 'ok', both: 'ok'},
      {opt: undefined, both: null},
      {opt: undefined, both: undefined},
    ] as OptionalHolder[]) {
      assertParseMatchesOracle(parseHolder, oracleHolder, encodeToWire(encHolder, val));
    }
  });

  it('formatted atomic union rejects invalid strings and non-strings with parse validation error (static)', () => {
    const parse = createParseFn<FormattedUnion>();
    expect(parse('user@example.com')).toBe('user@example.com');
    expect(parse('0123456789')).toBe('0123456789');
    expectValidationError(parse, 'short', 'union');
    expectValidationError(parse, 42, 'union');
  });

  it('formatted atomic union rejects invalid strings and non-strings with parse validation error (reflection)', () => {
    const sample = 'user@example.com' as FormattedUnion;
    const parse = createParseFn(sample);
    expect(parse('user@example.com')).toBe('user@example.com');
    expect(parse('0123456789')).toBe('0123456789');
    expectValidationError(parse, 'short', 'union');
    expectValidationError(parse, 42, 'union');
  });

  it('discriminated bare object union (static)', () => {
    const parse = createParseFn<DiscObjUnion>();
    const oracle = createReferenceParse<DiscObjUnion>(createRestoreFromJsonFn<DiscObjUnion>(), createValidateFn<DiscObjUnion>());
    const discInputs: unknown[] = [
      {kind: 'a', x: 10},
      {kind: 'b', y: 'hi'},
      {kind: 'a', x: 10, extra: true},
      {kind: 'c', x: 1},
      {kind: 'a', x: 'bad'},
      null,
      42,
      [],
    ];
    for (const input of discInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, {kind: 'a', x: Number.NaN}, 'number');
    const noMember: unknown[] = [{kind: 'c'}, {x: 1}, [], 'a', null];
    for (const input of noMember) expectValidationError(parse, input, 'union');
  });

  it('discriminated bare object union (reflection)', () => {
    const sample = {kind: 'a', x: 1} as DiscObjUnion;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<DiscObjUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    const discReflInputs: unknown[] = [{kind: 'a', x: 10}, {kind: 'b', y: 'hi'}, {kind: 'c', x: 1}, null];
    for (const input of discReflInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('mixed atomic + object union Date | User | bigint pairs every member (static)', () => {
    const enc = createJsonEncoderFn<MixedUnion>();
    const parse = createParseFn<MixedUnion>();
    const oracle = createReferenceParse<MixedUnion>(createRestoreFromJsonFn<MixedUnion>(), createValidateFn<MixedUnion>());

    const validValues: MixedUnion[] = [
      new Date('2026-06-01T12:00:00.000Z'),
      {name: 'Ada', joined: new Date('2026-01-01T00:00:00.000Z')},
      9007199254740993n,
    ];
    for (const val of validValues) {
      assertParseMatchesOracle(parse, oracle, encodeToWire(enc, val));
    }

    const badInputs: unknown[] = [
      'not-an-envelope',
      null,
      [],
      [0],
      [0, 'a', 'extra'],
      ['0', '2026-01-01T00:00:00.000Z'],
      [99, '2026-01-01T00:00:00.000Z'],
      [-2, {}],
      [-1, null],
      [-1, 'not-an-object'],
      [-1, []],
    ];
    for (const bad of badInputs) {
      assertParseMatchesOracle(parse, oracle, bad);
    }
    // Date and bigint both write a string, so every member is a pair, the object under -1.
    const dateIdx = (encodeToWire(enc, new Date('2026-06-01T12:00:00.000Z')) as [number, unknown])[0];
    const bigintIdx = (encodeToWire(enc, 1n) as [number, unknown])[0];
    expect(() => parse([99, 'x'])).toThrow('rt-parse-validation-error: expected union at $[0], got number');
    expectValidationError(parse, [-1, null], 'object');
    expectValidationError(parse, [dateIdx, 'not-a-date'], 'date');
    expectValidationError(parse, [bigintIdx, 'not-a-bigint'], 'bigint');
    expectValidationError(parse, 'not-it', 'union');
    // a pair is exactly two items, on every target
    expectValidationError(parse, [dateIdx, '2026-01-01T00:00:00.000Z', 'extra'], 'union');
  });

  it('mixed atomic + object union Date | User | bigint pairs every member (reflection)', () => {
    const sample = 1n as MixedUnion;
    const enc = createJsonEncoderFn(sample);
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<MixedUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    const validValues: MixedUnion[] = [
      new Date('2026-06-01T12:00:00.000Z'),
      {name: 'Ada', joined: new Date('2026-01-01T00:00:00.000Z')},
      42n,
    ];
    for (const val of validValues) {
      assertParseMatchesOracle(parse, oracle, encodeToWire(enc, val));
    }
  });

  it('merged props pick their candidate by discriminant, else pair each candidate, and keep input immutable (static)', () => {
    const enc = createJsonEncoderFn<SubWrapDiscUnion>();
    const parse = createParseFn<SubWrapDiscUnion>();
    const oracle = createReferenceParse<SubWrapDiscUnion>(
      createRestoreFromJsonFn<SubWrapDiscUnion>(),
      createValidateFn<SubWrapDiscUnion>()
    );

    // The discriminant picks the candidate, so neither Date nor bigint is a pair.
    const wireDate = encodeToWire(enc, {kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')});
    const wireBig = encodeToWire(enc, {kind: 'big', data: 12345678901234567890n});
    expect(wireDate).toEqual({kind: 'date', data: '2026-01-01T00:00:00.000Z'});
    assertParseMatchesOracle(parse, oracle, wireDate);
    assertParseMatchesOracle(parse, oracle, wireBig);
    for (const bad of [
      {kind: 'date', data: [0, '2026-01-01T00:00:00.000Z']},
      {kind: 'date', data: 'not-a-date'},
      {kind: 'big', data: 'x'},
    ]) {
      assertParseMatchesOracle(parse, oracle, bad);
    }
    expectValidationError(parse, {kind: 'date', data: 'not-a-date'}, 'date');
    expectValidationError(parse, {kind: 'big', data: 'x'}, 'bigint');
    expect(() => parse([-1, {kind: 'date', data: '2026-01-01T00:00:00.000Z'}])).toThrow(
      'rt-parse-validation-error: expected union at $, got array'
    );

    // With no discriminant, Date and bigint collide on the string: each candidate is `[subIdx, value]`.
    const encND = createJsonEncoderFn<SubWrapNonDiscUnion>();
    const parseND = createParseFn<SubWrapNonDiscUnion>();
    const oracleND = createReferenceParse<SubWrapNonDiscUnion>(
      createRestoreFromJsonFn<SubWrapNonDiscUnion>(),
      createValidateFn<SubWrapNonDiscUnion>()
    );
    const wireNDDate = encodeToWire(encND, {data: new Date('2026-01-01T00:00:00.000Z')}) as {data: unknown};
    const wireNDBig = encodeToWire(encND, {data: 42n}) as {data: unknown};
    expect(Array.isArray(wireNDDate.data) && Array.isArray(wireNDBig.data)).toBe(true);
    assertParseMatchesOracle(parseND, oracleND, wireNDDate);
    assertParseMatchesOracle(parseND, oracleND, wireNDBig);
    const subIdx = (wireNDDate.data as [number, unknown])[0];
    for (const bad of [{data: [5, 'x']}, {data: [subIdx, 'bad']}, {data: [1 - subIdx, 'bad']}, {data: 5}]) {
      assertParseMatchesOracle(parseND, oracleND, bad);
    }
    expect(() => parseND({data: [5, 'x']})).toThrow('rt-parse-validation-error: expected union at $.data[0], got number');
    expectValidationError(parseND, {data: [subIdx, 'bad']}, 'union');
  });

  it('merged props pick their candidate by discriminant (reflection)', () => {
    const sample = {kind: 'big', data: 1n} as SubWrapDiscUnion;
    const enc = createJsonEncoderFn(sample);
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<SubWrapDiscUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    assertParseMatchesOracle(parse, oracle, encodeToWire(enc, {kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')}));
    assertParseMatchesOracle(parse, oracle, encodeToWire(enc, {kind: 'big', data: 42n}));
  });

  // A non-pair was never unwrapped, so the error names the prop, not the pair's value slot.
  it('a sub-wrapped merged prop that is not a pair throws at the prop, every restore (static)', () => {
    const restore = createRestoreFromJsonFn<SubWrapNonDiscUnion>();
    expectUnionAt(() => restore({data: 5}), '$.data', 'number');
    expectUnionAt(() => restore({data: 'x'}), '$.data', 'string');
    expectDecodeUnionAt(
      () => createJsonDecoderFn<SubWrapNonDiscUnion>(undefined, {strategy: 'clone'})('{"data":5}'),
      '$.data',
      'number'
    );
    expectDecodeUnionAt(
      () => createJsonDecoderFn<SubWrapNonDiscUnion>(undefined, {strategy: 'mutate'})('{"data":5}'),
      '$.data',
      'number'
    );
    expectDecodeUnionAt(
      () => createJsonDecoderFn<SubWrapNonDiscUnion>(undefined, {strategy: 'compact'})('[5]'),
      '$[0]',
      'number'
    );
    expectUnionAt(() => createRestoreFromJsonFn<SubWrapNamedV>()({v: 5}), '$.v', 'number');
    // A bad index is still read from the pair.
    expectUnionAt(() => restore({data: [7, 'x']}), '$.data[0]', 'number');
  });

  it('a sub-wrapped merged prop that is not a pair throws at the prop, every restore (reflection)', () => {
    const sample = {data: 1n} as SubWrapNonDiscUnion;
    const restore = createRestoreFromJsonFn(sample);
    expectUnionAt(() => restore({data: 5}), '$.data', 'number');
    expectDecodeUnionAt(() => createJsonDecoderFn(sample, {strategy: 'clone'})('{"data":5}'), '$.data', 'number');
    expectDecodeUnionAt(() => createJsonDecoderFn(sample, {strategy: 'mutate'})('{"data":5}'), '$.data', 'number');
    expectDecodeUnionAt(() => createJsonDecoderFn(sample, {strategy: 'compact'})('[5]'), '$[0]', 'number');
    expectUnionAt(() => createRestoreFromJsonFn({v: 1n} as SubWrapNamedV)({v: 5}), '$.v', 'number');
  });

  // Compact writes an object as an array, so a bad value's path is its slot, not a key.
  it('a compact union member error points at the wire slot (static)', () => {
    const encode = createJsonEncoderFn<Trips>(undefined, {strategy: 'compact'});
    expectBadSlotNamed(encode, createParseFn<Trips>(undefined, {strategy: 'compact'}));
  });

  it('a compact union member error points at the wire slot (reflection)', () => {
    const sample = {trips: []} as Trips;
    expectBadSlotNamed(createJsonEncoderFn(sample, {strategy: 'compact'}), createParseFn(sample, {strategy: 'compact'}));
  });

  it('nested unions decode inner and outer pairs cleanly (static)', () => {
    const enc = createJsonEncoderFn<NestedUnion>();
    const parse = createParseFn<NestedUnion>();
    const oracle = createReferenceParse<NestedUnion>(createRestoreFromJsonFn<NestedUnion>(), createValidateFn<NestedUnion>());
    for (const val of [
      {kind: 'a', payload: new Date('2026-02-02T00:00:00.000Z')},
      {kind: 'a', payload: 'hello'},
      {kind: 'b', payload: 7},
      {kind: 'b', payload: true},
    ] as NestedUnion[]) {
      assertParseMatchesOracle(parse, oracle, encodeToWire(enc, val));
    }
  });

  it('nested unions decode inner and outer pairs cleanly (reflection)', () => {
    const sample = {kind: 'b', payload: true} as NestedUnion;
    const enc = createJsonEncoderFn(sample);
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<NestedUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    assertParseMatchesOracle(parse, oracle, encodeToWire(enc, {kind: 'a', payload: new Date('2026-02-02T00:00:00.000Z')}));
    assertParseMatchesOracle(parse, oracle, encodeToWire(enc, {kind: 'b', payload: 7}));
  });

  // A tuple member shaped like `[index, value]`: a colliding union wraps it, `[2, [1, "x"]]`; a union with no collision
  // writes it as is. Parse picks the member by value, and by index only in a colliding union.
  it('a pair-shaped tuple member round trips and bad wires are refused, clone and compact (static)', () => {
    const p1s = [createParseFn<TupleBesideStamp>(), createParseFn<TupleBesideStamp>(undefined, {strategy: 'compact'})];
    const p2s = [createParseFn<TupleOrString>(), createParseFn<TupleOrString>(undefined, {strategy: 'compact'})];
    const p3s = [createParseFn<TagTupleBesideStamp>(), createParseFn<TagTupleBesideStamp>(undefined, {strategy: 'compact'})];
    const p4s = [createParseFn<TagTupleOrNumber>(), createParseFn<TagTupleOrNumber>(undefined, {strategy: 'compact'})];
    const p5s = [createParseFn<StampTupleOrString>(), createParseFn<StampTupleOrString>(undefined, {strategy: 'compact'})];
    const p6s = [createParseFn<StampTuples>(), createParseFn<StampTuples>(undefined, {strategy: 'compact'})];
    for (const i of [0, 1]) {
      const p1 = p1s[i];
      expect(p1([2, iso0])).toEqual(at0);
      expect(p1([0, 'x'])).toBe('x');
      expect(p1([1, [1, 'x']])).toEqual([1, 'x']);
      for (const bad of [[1, 'x'], [1, [1]], 'x', [3, 'x'], [1, [1, 'x', 3]]]) expectValidationError((v: unknown) => p1(v), bad);
      const p2 = p2s[i];
      expect(p2([1, 'x'])).toEqual([1, 'x']);
      expect(p2('x')).toBe('x');
      for (const bad of [[0, ['x']], [1], ['a', 'b']]) expectValidationError((v: unknown) => p2(v), bad);
      const p3 = p3s[i];
      expect(p3([1, [0, 'x']])).toEqual([0, 'x']);
      expect(p3([2, iso0])).toEqual(at0);
      expect(p3([0, 'x'])).toBe('x');
      for (const bad of [[0, [1, 'x']], [1, [1, 'x']], 'x']) expectValidationError((v: unknown) => p3(v), bad);
      const p4 = p4s[i];
      expect(p4([0, 'x'])).toEqual([0, 'x']);
      expect(p4(5)).toBe(5);
      for (const bad of [[1, 'x'], [0, 5], 'x']) expectValidationError((v: unknown) => p4(v), bad);
      const p5 = p5s[i];
      expect(p5([[1, iso0], 1])).toEqual([at0, 1]);
      expect(p5([[0, 'x'], 1])).toEqual(['x', 1]);
      expect(p5('x')).toBe('x');
      for (const bad of [
        [['x'], 1],
        [[0, 'x'], 'a'],
        ['x', 1],
      ])
        expectValidationError((v: unknown) => p5(v), bad);
      const p6 = p6s[i];
      expect(p6([1, [iso0, 1]])).toEqual([at0, 1]);
      expect(p6([0, ['x', 1]])).toEqual(['x', 1]);
      for (const bad of [
        ['x', 1],
        [2, ['x', 1]],
        [0, ['x']],
      ])
        expectValidationError((v: unknown) => p6(v), bad);
    }
  });

  it('a pair-shaped tuple member round trips and bad wires are refused, clone and compact (reflection)', () => {
    const p1s = [createParseFn('x' as TupleBesideStamp), createParseFn('x' as TupleBesideStamp, {strategy: 'compact'})];
    const p2s = [createParseFn('x' as TupleOrString), createParseFn('x' as TupleOrString, {strategy: 'compact'})];
    const p3s = [createParseFn('x' as TagTupleBesideStamp), createParseFn('x' as TagTupleBesideStamp, {strategy: 'compact'})];
    const p4s = [createParseFn(5 as TagTupleOrNumber), createParseFn(5 as TagTupleOrNumber, {strategy: 'compact'})];
    const p5s = [createParseFn('x' as StampTupleOrString), createParseFn('x' as StampTupleOrString, {strategy: 'compact'})];
    const p6s = [createParseFn(['x', 1] as StampTuples), createParseFn(['x', 1] as StampTuples, {strategy: 'compact'})];
    for (const i of [0, 1]) {
      const p1 = p1s[i];
      expect(p1([1, [1, 'x']])).toEqual([1, 'x']);
      expectValidationError((v: unknown) => p1(v), [1, 'x']);
      const p2 = p2s[i];
      expect(p2([1, 'x'])).toEqual([1, 'x']);
      expectValidationError((v: unknown) => p2(v), [0, ['x']]);
      const p3 = p3s[i];
      expect(p3([1, [0, 'x']])).toEqual([0, 'x']);
      expectValidationError((v: unknown) => p3(v), [0, [1, 'x']]);
      const p4 = p4s[i];
      expect(p4([0, 'x'])).toEqual([0, 'x']);
      expectValidationError((v: unknown) => p4(v), [1, 'x']);
      const p5 = p5s[i];
      expect(p5([[1, iso0], 1])).toEqual([at0, 1]);
      expectValidationError((v: unknown) => p5(v), ['x', 1]);
      const p6 = p6s[i];
      expect(p6([0, ['x', 1]])).toEqual(['x', 1]);
      expectValidationError((v: unknown) => p6(v), ['x', 1]);
    }
  });

  it('weak all-optional object union rejects disjoint objects (static)', () => {
    const parse = createParseFn<WeakObjUnion>();
    const oracle = createReferenceParse<WeakObjUnion>(createRestoreFromJsonFn<WeakObjUnion>(), createValidateFn<WeakObjUnion>());
    const oracleMutate = createReferenceParse<WeakObjUnion>(
      createRestoreFromJsonFn<WeakObjUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<WeakObjUnion>()
    );
    for (const input of [{}, {a: 'ok'}, {b: 1}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    assertParseMatchesOracle(parse, oracleMutate, {c: 'unknown'});
    expectValidationError(parse, {c: 'unknown'}, 'union');
    const notObjects: unknown[] = [[], 'a', 42, null];
    for (const input of notObjects) expectValidationError(parse, input, 'union');
  });

  it('weak all-optional object union rejects disjoint objects (reflection)', () => {
    const sample = {a: 'ok'} as WeakObjUnion;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<WeakObjUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    const oracleMutate = createReferenceParse<WeakObjUnion>(
      createRestoreFromJsonFn(sample, {strategy: 'mutate'}),
      createValidateFn(sample)
    );
    for (const input of [{}, {a: 'ok'}, {b: 1}]) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    assertParseMatchesOracle(parse, oracleMutate, {c: 'unknown'});
    expectValidationError(parse, {c: 'unknown'}, 'union');
    const notObjects: unknown[] = [[], 'a', 42, null];
    for (const input of notObjects) expectValidationError(parse, input, 'union');
  });

  it('mixed atomic + discriminated object union falls through on unknown discriminant (static)', () => {
    const parse = createParseFn<AtomicOrDiscUnion>();
    const oracle = createReferenceParse<AtomicOrDiscUnion>(
      createRestoreFromJsonFn<AtomicOrDiscUnion>(),
      createValidateFn<AtomicOrDiscUnion>()
    );
    const mixedInputs: unknown[] = ['plain', {kind: 'a', x: 7}, {kind: 'b', y: 'hi'}, {kind: 'c'}, 42, null];
    for (const input of mixedInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
    expectValidationError(parse, {kind: 'c'}, 'union');
  });

  it('mixed atomic + discriminated object union falls through on unknown discriminant (reflection)', () => {
    const sample = 'plain' as AtomicOrDiscUnion;
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<AtomicOrDiscUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    const mixedReflInputs: unknown[] = ['plain', {kind: 'a', x: 7}, {kind: 'b', y: 'hi'}, {kind: 'c'}, 42];
    for (const input of mixedReflInputs) {
      assertParseMatchesOracle(parse, oracle, input);
    }
  });

  it('optional merged prop handles absent and present values (static)', () => {
    const enc = createJsonEncoderFn<OptSubWrapUnion>();
    const parse = createParseFn<OptSubWrapUnion>();
    const oracle = createReferenceParse<OptSubWrapUnion>(
      createRestoreFromJsonFn<OptSubWrapUnion>(),
      createValidateFn<OptSubWrapUnion>()
    );
    for (const val of [
      {kind: 'date'},
      {kind: 'date', data: new Date('2026-03-01T00:00:00.000Z')},
      {kind: 'big'},
      {kind: 'big', data: 99n},
    ] as OptSubWrapUnion[]) {
      assertParseMatchesOracle(parse, oracle, encodeToWire(enc, val));
    }
  });

  it('optional merged prop handles absent and present values (reflection)', () => {
    const sample = {kind: 'date'} as OptSubWrapUnion;
    const enc = createJsonEncoderFn(sample);
    const parse = createParseFn(sample);
    const oracle = createReferenceParse<OptSubWrapUnion>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const val of [
      {kind: 'date'},
      {kind: 'date', data: new Date('2026-03-01T00:00:00.000Z')},
      {kind: 'big', data: 99n},
    ] as OptSubWrapUnion[]) {
      assertParseMatchesOracle(parse, oracle, encodeToWire(enc, val));
    }
  });

  it('checkUnionUnknowns rejects undeclared keys on matched union members (static)', () => {
    const parseDisc = createParseFn<DiscObjUnion>(undefined, {checkUnionUnknowns: true});
    const oracleDisc = createReferenceParse<DiscObjUnion>(
      createRestoreFromJsonFn<DiscObjUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<DiscObjUnion>(undefined, {checkUnionUnknowns: true})
    );
    assertParseMatchesOracle(parseDisc, oracleDisc, {kind: 'a', x: 1});
    expectValidationError(parseDisc, {kind: 'a', x: 1, y: 'sibling'}, 'union');
    expectValidationError(parseDisc, {kind: 'a', x: 1, extra: true}, 'union');

    const parseNonDisc = createParseFn<NonDiscObjUnion>(undefined, {checkUnionUnknowns: true});
    expect(parseNonDisc({a: 'hi', nested: {tag: 't', extraNested: 1}})).toEqual({a: 'hi', nested: {tag: 't'}});
    expect(parseNonDisc({b: 5})).toEqual({b: 5});
    expectValidationError(parseNonDisc, {a: 'hi', b: 5}, 'union');

    const encSub = createJsonEncoderFn<SubWrapDiscUnion>();
    const parseSub = createParseFn<SubWrapDiscUnion>(undefined, {checkUnionUnknowns: true});
    const wireDate = encodeToWire(encSub, {kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')}) as {
      kind: 'date';
      data: string;
    };
    expect(parseSub(wireDate)).toEqual({kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')});
    expectValidationError(parseSub, {...wireDate, extra: 1}, 'union');

    const encClass = createJsonEncoderFn<ClassOrObjUnion>();
    const parseClass = createParseFn<ClassOrObjUnion>(undefined, {checkUnionUnknowns: true});
    const wireCls = encodeToWire(encClass, new TagItem('ok')) as [number, {tag: string}];
    expect(parseClass(wireCls)).toEqual({tag: 'ok'});
    expectValidationError(parseClass, [wireCls[0], {tag: 'ok', extra: 1}], 'union');
    expectValidationError(parseClass, {b: 1, tag: 'sibling'}, 'union');

    registerClassSerializer<TagItem, string>(TagItem, {
      serialize: (item) => item.tag,
      deserialize: (raw) => new TagItem(raw),
    });
    try {
      const customWire = encodeToWire(encClass, new TagItem('custom'));
      const parsed = parseClass(customWire);
      expect(parsed instanceof TagItem).toBe(true);
      if ('tag' in parsed) expect(parsed.tag).toBe('custom');
    } finally {
      unregisterClassSerializer(TagItem);
    }

    // Single key-bearing member skips the union-keys check.
    const parseSingle = createParseFn<SingleObjUnion>(undefined, {checkUnionUnknowns: true});
    expect(parseSingle({a: 'hi', extra: 1})).toEqual({a: 'hi'});
    expect(parseSingle(42)).toBe(42);
  });

  it('checkUnionUnknowns rejects undeclared keys on matched union members (reflection)', () => {
    const sample = {kind: 'a', x: 1} as DiscObjUnion;
    const parseDisc = createParseFn(sample, {checkUnionUnknowns: true});
    const oracleDisc = createReferenceParse<DiscObjUnion>(
      createRestoreFromJsonFn(sample, {strategy: 'mutate'}),
      createValidateFn(sample, {checkUnionUnknowns: true})
    );
    assertParseMatchesOracle(parseDisc, oracleDisc, {kind: 'b', y: 'ok'});
    expectValidationError(parseDisc, {kind: 'b', y: 'ok', x: 1}, 'union');

    const subSample = {kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')} as SubWrapDiscUnion;
    const encSub = createJsonEncoderFn(subSample);
    const parseSub = createParseFn(subSample, {checkUnionUnknowns: true});
    const wireDate = encodeToWire(encSub, {kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')}) as {
      kind: 'date';
      data: string;
    };
    expect(parseSub(wireDate)).toEqual({kind: 'date', data: new Date('2026-01-01T00:00:00.000Z')});
    expectValidationError(parseSub, {...wireDate, extra: 1}, 'union');
  });

  it('union try/catch rethrows non-validation decode errors instead of swallowing them (static & reflection)', () => {
    type UrlOrNumObj = {link: URL} | {b: number};
    const parseStatic = createParseFn<UrlOrNumObj>();
    const sample = {b: 1} as UrlOrNumObj;
    const parseRefl = createParseFn(sample);

    for (const parse of [parseStatic, parseRefl]) {
      expect(parse({link: 'https://example.com'})).toEqual({link: new URL('https://example.com')});
      expect(parse({b: 42})).toEqual({b: 42});
      expectThrowsTypeError(() => parse({link: 'not-a-url'}));
      expectValidationError(parse, {link: 123}, 'union');
    }
  });

  it('shared-shape grouped format unions match oracle (static)', () => {
    const parseNum = createParseFn<SharedNumFmtUnion>();
    const oracleNum = createReferenceParse<SharedNumFmtUnion>(
      createRestoreFromJsonFn<SharedNumFmtUnion>(),
      createValidateFn<SharedNumFmtUnion>()
    );
    const numInputs: unknown[] = [5, 25, 15, Number.NaN, '25', null];
    for (const input of numInputs) {
      assertParseMatchesOracle(parseNum, oracleNum, input);
    }
    expectValidationError(parseNum, 15, 'union');
    expectValidationError(parseNum, '25', 'union');

    const parseObj = createParseFn<SharedObjFmtUnion>();
    const oracleObj = createReferenceParse<SharedObjFmtUnion>(
      createRestoreFromJsonFn<SharedObjFmtUnion>(),
      createValidateFn<SharedObjFmtUnion>()
    );
    const objInputs: unknown[] = [{age: 5}, {age: 25}, {age: 15}, {age: 'bad'}, {}, null, 42];
    for (const input of objInputs) {
      assertParseMatchesOracle(parseObj, oracleObj, input);
    }
    expectValidationError(parseObj, {age: 15}, 'union');

    const encEnv = createJsonEncoderFn<SharedDatedObjFmtUnion>();
    const parseEnv = createParseFn<SharedDatedObjFmtUnion>();
    const oracleEnv = createReferenceParse<SharedDatedObjFmtUnion>(
      createRestoreFromJsonFn<SharedDatedObjFmtUnion>(),
      createValidateFn<SharedDatedObjFmtUnion>()
    );
    for (const val of [
      {joined: new Date('2026-01-01T00:00:00.000Z'), age: 5 as TF.Number<{lt: 10}>},
      {joined: new Date('2026-06-01T00:00:00.000Z'), age: 25 as TF.Number<{gt: 20}>},
    ] as SharedDatedObjFmtUnion[]) {
      assertParseMatchesOracle(parseEnv, oracleEnv, encodeToWire(encEnv, val));
    }
    assertParseMatchesOracle(parseEnv, oracleEnv, {joined: '2026-01-01T00:00:00.000Z', age: 15});
    assertParseMatchesOracle(parseEnv, oracleEnv, {joined: 'not-a-date', age: 25});

    const parseMixed = createParseFn<SharedMixedObjFmtUnion>();
    const oracleMixed = createReferenceParse<SharedMixedObjFmtUnion>(
      createRestoreFromJsonFn<SharedMixedObjFmtUnion>(),
      createValidateFn<SharedMixedObjFmtUnion>()
    );
    const mixedInputs: unknown[] = [{age: 5}, {age: 25}, {age: 15}, {label: 'ok'}, null];
    for (const input of mixedInputs) {
      assertParseMatchesOracle(parseMixed, oracleMixed, input);
    }
    expect(parseMixed({age: 'bad', label: 'ok'})).toEqual({label: 'ok'});
    expect(parseMixed({age: 15, label: 'ok'})).toEqual({label: 'ok'});

    const parseMixedMutate = createParseFn<SharedMixedObjFmtUnion>(undefined, {strategy: 'mutate'});
    const oracleMixedMutate = createReferenceParse<SharedMixedObjFmtUnion>(
      createRestoreFromJsonFn<SharedMixedObjFmtUnion>(undefined, {strategy: 'mutate'}),
      createValidateFn<SharedMixedObjFmtUnion>()
    );
    const mutateInputs: unknown[] = [{age: 5, extra: 7}, {age: 15, label: 'ok', extra: 9}, {age: 15}];
    for (const input of mutateInputs) {
      assertParseMatchesOracle(parseMixedMutate, oracleMixedMutate, input, {allowInputMutation: true});
    }

    const parseArr = createParseFn<SharedArrFmtUnion>();
    const oracleArr = createReferenceParse<SharedArrFmtUnion>(
      createRestoreFromJsonFn<SharedArrFmtUnion>(),
      createValidateFn<SharedArrFmtUnion>()
    );
    const arrInputs: unknown[] = [[1, 2], [25, 30], [5, 25], [15], 'bad', null];
    for (const input of arrInputs) {
      assertParseMatchesOracle(parseArr, oracleArr, input);
    }

    const parseTup = createParseFn<SharedTupFmtUnion>();
    const oracleTup = createReferenceParse<SharedTupFmtUnion>(
      createRestoreFromJsonFn<SharedTupFmtUnion>(),
      createValidateFn<SharedTupFmtUnion>()
    );
    const tupInputs: unknown[] = [[5], [5, 'abcd'], [5, 'a'], [25], [25, 'ab'], [25, 'abcd'], [15, 'ab'], 'bad'];
    for (const input of tupInputs) {
      assertParseMatchesOracle(parseTup, oracleTup, input);
    }

    const parseContains = createParseFn<SharedContainsUnion>();
    const oracleContains = createReferenceParse<SharedContainsUnion>(
      createRestoreFromJsonFn<SharedContainsUnion>(),
      createValidateFn<SharedContainsUnion>()
    );
    const containsInputs: unknown[] = [[15, 5], [15, 25], [15, 16], [], 'bad'];
    for (const input of containsInputs) {
      assertParseMatchesOracle(parseContains, oracleContains, input);
    }

    const parseUnc = createParseFn<SharedUnconstrainedObjUnion>();
    const oracleUnc = createReferenceParse<SharedUnconstrainedObjUnion>(
      createRestoreFromJsonFn<SharedUnconstrainedObjUnion>(),
      createValidateFn<SharedUnconstrainedObjUnion>()
    );
    const uncInputs: unknown[] = [{age: 5}, {age: 25}, {age: 'bad'}, {}];
    for (const input of uncInputs) {
      assertParseMatchesOracle(parseUnc, oracleUnc, input);
    }
  });

  it('shared-shape grouped format unions match oracle (reflection)', () => {
    const sampleNum = 25 as SharedNumFmtUnion;
    const parseNum = createParseFn(sampleNum);
    const oracleNum = createReferenceParse<SharedNumFmtUnion>(createRestoreFromJsonFn(sampleNum), createValidateFn(sampleNum));
    const numReflInputs: unknown[] = [5, 25, 15, Number.NaN, '25'];
    for (const input of numReflInputs) {
      assertParseMatchesOracle(parseNum, oracleNum, input);
    }

    const sampleObj = {age: 25} as SharedObjFmtUnion;
    const parseObj = createParseFn(sampleObj);
    const oracleObj = createReferenceParse<SharedObjFmtUnion>(createRestoreFromJsonFn(sampleObj), createValidateFn(sampleObj));
    const objReflInputs: unknown[] = [{age: 5}, {age: 25}, {age: 15}, {age: 'bad'}, {}];
    for (const input of objReflInputs) {
      assertParseMatchesOracle(parseObj, oracleObj, input);
    }

    const sampleEnv = {
      joined: new Date('2026-01-01T00:00:00.000Z'),
      age: 5 as TF.Number<{lt: 10}>,
    } as SharedDatedObjFmtUnion;
    const encEnv = createJsonEncoderFn(sampleEnv);
    const parseEnv = createParseFn(sampleEnv);
    const oracleEnv = createReferenceParse<SharedDatedObjFmtUnion>(
      createRestoreFromJsonFn(sampleEnv),
      createValidateFn(sampleEnv)
    );
    for (const val of [
      {joined: new Date('2026-01-01T00:00:00.000Z'), age: 5 as TF.Number<{lt: 10}>},
      {joined: new Date('2026-06-01T00:00:00.000Z'), age: 25 as TF.Number<{gt: 20}>},
    ] as SharedDatedObjFmtUnion[]) {
      assertParseMatchesOracle(parseEnv, oracleEnv, encodeToWire(encEnv, val));
    }
    assertParseMatchesOracle(parseEnv, oracleEnv, {joined: '2026-01-01T00:00:00.000Z', age: 15});

    const sampleMixed = {label: 'ok'} as SharedMixedObjFmtUnion;
    const parseMixed = createParseFn(sampleMixed);
    const oracleMixed = createReferenceParse<SharedMixedObjFmtUnion>(
      createRestoreFromJsonFn(sampleMixed),
      createValidateFn(sampleMixed)
    );
    const mixedReflInputs: unknown[] = [{age: 5}, {age: 25}, {age: 15}, {label: 'ok'}];
    for (const input of mixedReflInputs) {
      assertParseMatchesOracle(parseMixed, oracleMixed, input);
    }
    expect(parseMixed({age: 'bad', label: 'ok'})).toEqual({label: 'ok'});

    const parseMixedMutate = createParseFn(sampleMixed, {strategy: 'mutate'});
    const oracleMixedMutate = createReferenceParse<SharedMixedObjFmtUnion>(
      createRestoreFromJsonFn(sampleMixed, {strategy: 'mutate'}),
      createValidateFn(sampleMixed)
    );
    const mutateReflInputs: unknown[] = [
      {age: 5, extra: 7},
      {age: 15, label: 'ok', extra: 9},
    ];
    for (const input of mutateReflInputs) {
      assertParseMatchesOracle(parseMixedMutate, oracleMixedMutate, input, {allowInputMutation: true});
    }

    const sampleArr = [25] as SharedArrFmtUnion;
    const parseArr = createParseFn(sampleArr);
    const oracleArr = createReferenceParse<SharedArrFmtUnion>(createRestoreFromJsonFn(sampleArr), createValidateFn(sampleArr));
    const arrReflInputs: unknown[] = [[1, 2], [25, 30], [5, 25], [15]];
    for (const input of arrReflInputs) {
      assertParseMatchesOracle(parseArr, oracleArr, input);
    }

    const sampleTup = [5, 'abcd'] as SharedTupFmtUnion;
    const parseTup = createParseFn(sampleTup);
    const oracleTup = createReferenceParse<SharedTupFmtUnion>(createRestoreFromJsonFn(sampleTup), createValidateFn(sampleTup));
    const tupReflInputs: unknown[] = [[5], [5, 'abcd'], [5, 'a'], [25, 'ab'], [25, 'abcd']];
    for (const input of tupReflInputs) {
      assertParseMatchesOracle(parseTup, oracleTup, input);
    }

    const sampleContains = [15, 5] as SharedContainsUnion;
    const parseContains = createParseFn(sampleContains);
    const oracleContains = createReferenceParse<SharedContainsUnion>(
      createRestoreFromJsonFn(sampleContains),
      createValidateFn(sampleContains)
    );
    const containsReflInputs: unknown[] = [[15, 5], [15, 25], [15, 16], []];
    for (const input of containsReflInputs) {
      assertParseMatchesOracle(parseContains, oracleContains, input);
    }

    const sampleUnc = {age: 5} as SharedUnconstrainedObjUnion;
    const parseUnc = createParseFn(sampleUnc);
    const oracleUnc = createReferenceParse<SharedUnconstrainedObjUnion>(
      createRestoreFromJsonFn(sampleUnc),
      createValidateFn(sampleUnc)
    );
    const uncReflInputs: unknown[] = [{age: 5}, {age: 25}, {age: 'bad'}];
    for (const input of uncReflInputs) {
      assertParseMatchesOracle(parseUnc, oracleUnc, input);
    }
  });
});

type Trips = {trips: ({kind: 'flight'; seats: number; at: Date} | {kind: 'hotel'; nights: number; from: Date})[]};

function expectBadSlotNamed(encode: (value: Trips) => string | undefined, parse: (wire: unknown) => Trips) {
  const at = new Date('2026-01-01T00:00:00.000Z');
  const good: Trips = {
    trips: [
      {kind: 'hotel', nights: 2, from: at},
      {kind: 'flight', seats: 1, at},
    ],
  };
  const text = encode(good)!;
  expect(parse(JSON.parse(text))).toEqual(good);
  const wire = JSON.parse(text) as unknown[][][];
  const flight = wire[0][1];
  const slot = flight.indexOf(at.toISOString());
  expect(slot).toBeGreaterThan(0);
  flight[slot] = 'no date';
  expect(() => parse(wire)).toThrow(`expected date at $[0][1][${slot}], got string`);
}
