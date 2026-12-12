import {describe, expect, it} from 'vitest';
import {createParseFn, createRestoreFromJsonFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {fixedTuples} from '../../support/fixedTuples.ts';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

type FixedPair = [string, Date];
type OptTuple = [string, number?, string?];
type OptRestTuple = [number, string?, ...Date[]];

// Not a parse error on Node, so the router asks the client to resend. A native binary's checked JSON read cannot tell
// a short wire from a wrong tuple, so it throws the parse error.
const WRONG_WIRE =
  /^(\[mion\] Can not json decode tuple: not its fixed-length wire form|rt-parse-validation-error: expected (tuple|array) at \$(\[\d+\])?, got \w+)$/;

describe('parse phase 2: tuples (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: FixedPair = ['a', new Date('2026-01-01T00:00:00.000Z')];
    expect(getRunTypeId<FixedPair>()).toBe(getRunTypeId(sample));
    expect(createParseFn<FixedPair>()).toBe(createParseFn(sample));
  });

  it('empty tuple [] (static & reflection)', () => {
    const parseStatic = createParseFn<[]>();
    const oracleStatic = createReferenceParse<[]>(createRestoreFromJsonFn<[]>(), createValidateFn<[]>());
    for (const input of [[], [1], 'nope', null, {length: 0}]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectValidationError(parseStatic, [1], 'tuple');
    expectValidationError(parseStatic, {length: 0}, 'array');

    const sample: [] = [];
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<[]>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [[], [1], null]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('fixed tuple [string, Date] (static & reflection)', () => {
    const iso = '2026-03-04T05:06:07.000Z';
    const parseStatic = createParseFn<FixedPair>();
    const oracleStatic = createReferenceParse<FixedPair>(createRestoreFromJsonFn<FixedPair>(), createValidateFn<FixedPair>());
    for (const input of [[], ['ok'], ['ok', iso], ['ok', iso, 'extra'], [123, iso], ['ok', 'bad-date'], {length: 2}, null]) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }
    expectValidationError(parseStatic, ['ok', iso, 'extra'], 'tuple');
    expectValidationError(parseStatic, [123, iso], 'string');
    expectValidationError(parseStatic, ['ok', 'bad-date'], 'date');

    const sample: FixedPair = ['seed', new Date(iso)];
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<FixedPair>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of [
      ['ok', iso],
      ['ok', 'bad-date'],
      ['ok', iso, 'extra'],
    ]) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('optional tuple [string, number?, string?] honors wire mode (static & reflection)', () => {
    const parseStatic = createParseFn<OptTuple>();
    const oracleStatic = createReferenceParse<OptTuple>(createRestoreFromJsonFn<OptTuple>(), createValidateFn<OptTuple>());

    const inputs: unknown[] = fixedTuples
      ? [
          ['a', null, 0],
          ['a', 42, 'z'],
          ['a', null, 'z'],
          ['a', 42, 0],
          ['a'],
          ['a', 1],
          ['a', 1, 'z', 'extra'],
          ['a', 'bad', 0],
          {length: 3},
        ]
      : [
          ['a'],
          ['a', 42],
          ['a', null],
          ['a', undefined],
          ['a', null, 'z'],
          ['a', 42, 'z'],
          ['a', 42, null],
          ['a', 1, 'z', 'extra'],
          ['a', 'bad'],
          {length: 1},
        ];

    for (const input of inputs) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }

    if (fixedTuples) {
      expect(parseStatic(['a', null, 0])).toEqual(['a', undefined, undefined]);
      expect(() => parseStatic(['a'])).toThrow(WRONG_WIRE);
    } else {
      expect(parseStatic(['a'])).toEqual(['a']);
      expect(parseStatic(['a', null])).toEqual(['a', undefined]);
    }

    const sample: OptTuple = ['seed', 1, 'x'];
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<OptTuple>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of inputs) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('optional + rest tuple [number, string?, ...Date[]] honors wire mode (static & reflection)', () => {
    const iso = '2026-01-02T00:00:00.000Z';
    const parseStatic = createParseFn<OptRestTuple>();
    const oracleStatic = createReferenceParse<OptRestTuple>(
      createRestoreFromJsonFn<OptRestTuple>(),
      createValidateFn<OptRestTuple>()
    );

    const inputs: unknown[] = fixedTuples
      ? [
          [1, 0, []],
          [1, 'a', []],
          [1, 0, [iso]],
          [1, 'a', [iso, iso]],
          [1, 0, ['bad-date']],
          [1, 0, 'not-rest-array'],
          [1, 'a'],
          [1],
          {length: 3},
        ]
      : [[1], [1, 'a'], [1, null, iso], [1, 'a', iso, iso], [1, 'a', 'bad-date'], [1, 'a', 99], ['bad'], {length: 2}];

    for (const input of inputs) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }

    if (fixedTuples) {
      expect(parseStatic([1, 0, [iso]])).toEqual([1, undefined, new Date(iso)]);
      expect(() => parseStatic([1, 0, 'not-rest-array'])).toThrow(WRONG_WIRE);
      expect(() => parseStatic([1])).toThrow(WRONG_WIRE);
    } else {
      expect(parseStatic([1, null, iso])).toEqual([1, undefined, new Date(iso)]);
    }

    const sample: OptRestTuple = [1, 'a', new Date(iso)];
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<OptRestTuple>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of inputs) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('unknown optional + rest tuple [string, unknown?, ...unknown[]] (static & reflection)', () => {
    type UnknownOptRest = [string, unknown?, ...unknown[]];
    const parseStatic = createParseFn<UnknownOptRest>();
    const oracleStatic = createReferenceParse<UnknownOptRest>(
      createRestoreFromJsonFn<UnknownOptRest>(),
      createValidateFn<UnknownOptRest>()
    );
    const inputs: unknown[] = fixedTuples
      ? [['a', null, []], ['a', 42, [true, 'x']], ['a', null, 'bad-rest'], ['a']]
      : [['a'], ['a', null], ['a', 42, true, 'x'], [123]];
    for (const input of inputs) {
      assertParseMatchesOracle(parseStatic, oracleStatic, input);
    }

    const sample: UnknownOptRest = ['seed', 1, 'x'];
    const parseRefl = createParseFn(sample);
    const oracleRefl = createReferenceParse<UnknownOptRest>(createRestoreFromJsonFn(sample), createValidateFn(sample));
    for (const input of inputs) {
      assertParseMatchesOracle(parseRefl, oracleRefl, input);
    }
  });

  it('never mutates input tuples in clone mode', () => {
    const iso = '2026-05-06T00:00:00.000Z';
    const parsePair = createParseFn<FixedPair>();
    const raw: unknown[] = ['hello', iso];
    const parsed = parsePair(raw);
    expect(parsed).not.toBe(raw);
    expect(parsed[1]).toBeInstanceOf(Date);
    expect(raw[1]).toBe(iso);
  });

  it('mutates tuples in place in mutate mode and matches oracle (static & reflection)', () => {
    const iso = '2026-05-06T00:00:00.000Z';
    const parsePairStatic = createParseFn<FixedPair>(undefined, {strategy: 'mutate'});
    const pairSample: FixedPair = ['hello', new Date(iso)];
    const parsePairRefl = createParseFn(pairSample, {strategy: 'mutate'});
    expect(parsePairStatic).toBe(parsePairRefl);

    const raw: unknown[] = ['hello', iso];
    const parsed = parsePairStatic(raw);
    expect(parsed).toBe(raw);
    expect(parsed[1]).toBeInstanceOf(Date);

    const parseOptRestStatic = createParseFn<OptRestTuple>(undefined, {strategy: 'mutate'});
    const optRestSample: OptRestTuple = [1, 'a', new Date(iso)];
    const parseOptRestRefl = createParseFn(optRestSample, {strategy: 'mutate'});
    const oracleOptRest = createReferenceParse<OptRestTuple>(
      createRestoreFromJsonFn<OptRestTuple>(undefined, {strategy: 'mutate'}),
      createValidateFn<OptRestTuple>()
    );
    const inputs: unknown[] = fixedTuples
      ? [
          [1, 0, []],
          [1, null, []],
          [1, 'a', [iso]],
          [1, 'a', ['bad-date']],
          [1, 'a', 'not-array'],
        ]
      : [[1], [1, null], [1, 'a', iso], [1, 'a', 'bad-date']];
    for (const input of inputs) {
      assertParseMatchesOracle(parseOptRestStatic, oracleOptRest, structuredClone(input), {allowInputMutation: true});
      assertParseMatchesOracle(parseOptRestRefl, oracleOptRest, structuredClone(input), {allowInputMutation: true});
    }
  });
});
