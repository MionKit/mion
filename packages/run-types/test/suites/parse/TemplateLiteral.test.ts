import {describe, expect, it} from 'vitest';
import {
  createGetValidationErrorsFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

type UserId = `user_${number}`;
type PathTag = `v1/${string}/end`;
type BrandedId = `id-${string}` & {readonly __brand: 'Id'};
type BrandedHolder = {
  id: BrandedId;
  list: (`n-${number}` & {readonly __brand: 'Num'})[];
  byId: Record<BrandedId, number>;
  state: BrandedId | 'none';
};
type ShortId = `id-${string}` & TF.String<{maxLength: 6}>;
type ShortHolder = {id: ShortId; state: ShortId | 0};
type BigIntKey = `bi:${bigint}:${number}`;

describe('parse phase 1: template literals (paired static and reflection)', () => {
  it('resolves static and reflection forms to the same run-type id and compiled fn', () => {
    const sample: UserId = 'user_1';
    expect(getRunTypeId<UserId>()).toBe(getRunTypeId(sample));
    expect(createParseFn<UserId>()).toBe(createParseFn(sample));
  });

  it('user_${number} (static & reflection)', () => {
    const parseStatic = createParseFn<UserId>();
    const oracle = createReferenceParse<UserId>(createRestoreFromJsonFn<UserId>(), createValidateFn<UserId>());
    const sample: UserId = 'user_42';
    const parseReflect = createParseFn(sample);
    for (const input of ['user_0', 'user_42', 'user_-3.5', 'user_abc', 'admin_1', '', 42, null, undefined, {}]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
    expectValidationError(parseStatic, 42, 'string');
    expectValidationError(parseStatic, 'user_abc', 'templateLiteral');
  });

  it('v1/${string}/end (static & reflection)', () => {
    const parseStatic = createParseFn<PathTag>();
    const oracle = createReferenceParse<PathTag>(createRestoreFromJsonFn<PathTag>(), createValidateFn<PathTag>());
    const sample: PathTag = 'v1/users/end';
    const parseReflect = createParseFn(sample);
    for (const input of ['v1//end', 'v1/users/end', 'v2/users/end', 'v1/users', 123, false, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
  });

  it('bi:${bigint}:${number} (static & reflection)', () => {
    const parseStatic = createParseFn<BigIntKey>();
    const oracle = createReferenceParse<BigIntKey>(createRestoreFromJsonFn<BigIntKey>(), createValidateFn<BigIntKey>());
    const sample: BigIntKey = 'bi:12345678901234567890:3';
    const parseReflect = createParseFn(sample);
    for (const input of ['bi:0:1', 'bi:-99:2.5', 'bi:12.3:1', 'bi:abc:1', true, null]) {
      assertParseMatchesOracle(parseStatic, oracle, input);
      assertParseMatchesOracle(parseReflect, oracle, input);
    }
  });

  it('branded id-${string} (static & reflection)', () => {
    const sample = 'id-1' as BrandedId;
    const parseStatic = createParseFn<BrandedId>();
    const parseReflect = createParseFn(sample);
    for (const parse of [parseStatic, parseReflect]) {
      expect(parse('id-1')).toBe('id-1');
      expectValidationError(parse, 5, 'string');
      expectValidationError(parse, 'zz', 'templateLiteral');
    }
  });

  it('branded in a property, an array, a record key and a union (static & reflection)', () => {
    const good = {id: 'id-1', list: ['n-2'], byId: {'id-3': 1}, state: 'none'};
    const sample = good as unknown as BrandedHolder;
    for (const parse of [createParseFn<BrandedHolder>(), createParseFn(sample)]) {
      expect(parse({...good})).toEqual(good);
      expect(parse({...good, state: 'id-4'})).toEqual({...good, state: 'id-4'});
      for (const bad of [{id: 'zz'}, {id: 5}, {list: ['n-x']}, {list: [5]}, {byId: {zz: 1}}, {state: 'zz'}, {state: 5}])
        expectValidationError(parse, {...good, ...bad});
    }
  });

  it('joined to a string format checks both rules (static & reflection)', () => {
    const alone = 'id-1' as ShortId;
    const holder = {id: alone, state: alone} as ShortHolder;
    const forms = [
      {
        isShort: createValidateFn<ShortId>(),
        errorsOf: createGetValidationErrorsFn<ShortId>(),
        parseShort: createParseFn<ShortId>(),
        isHolder: createValidateFn<ShortHolder>(),
        holderErrorsOf: createGetValidationErrorsFn<ShortHolder>(),
        parseHolder: createParseFn<ShortHolder>(),
      },
      {
        isShort: createValidateFn(alone),
        errorsOf: createGetValidationErrorsFn(alone),
        parseShort: createParseFn(alone),
        isHolder: createValidateFn(holder),
        holderErrorsOf: createGetValidationErrorsFn(holder),
        parseHolder: createParseFn(holder),
      },
    ];
    const tooLong = {expected: 'string', format: {name: 'stringFormat', formatPath: ['maxLength'], val: 6}};
    const refused = [
      {bad: 'id-1234', rule: 'stringFormat', error: tooLong},
      {bad: 'zz', rule: 'templateLiteral', error: {expected: 'templateLiteral'}},
      {bad: 5, rule: 'string', error: {expected: 'templateLiteral'}},
    ];
    for (const {isShort, errorsOf, parseShort, isHolder, holderErrorsOf, parseHolder} of forms) {
      expect(isShort('id-1')).toBe(true);
      expect(errorsOf('id-1')).toEqual([]);
      expect(parseShort('id-1')).toBe('id-1');
      for (const good of [
        {id: 'id-1', state: 'id-1'},
        {id: 'id-1', state: 0},
      ]) {
        expect(isHolder(good)).toBe(true);
        expect(holderErrorsOf(good)).toEqual([]);
        expect(parseHolder({...good})).toEqual(good);
      }
      for (const {bad, rule, error} of refused) {
        expect(isShort(bad)).toBe(false);
        expect(errorsOf(bad)).toEqual([{path: [], ...error}]);
        expectValidationError(parseShort, bad, rule);
        expect(isHolder({id: bad, state: 0})).toBe(false);
        expect(holderErrorsOf({id: bad, state: 0})).toEqual([{path: ['id'], ...error}]);
        expectValidationError(parseHolder, {id: bad, state: 0}, rule);
        expect(isHolder({id: 'id-1', state: bad})).toBe(false);
        expect(holderErrorsOf({id: 'id-1', state: bad})).toEqual([{path: ['state'], expected: 'union'}]);
        expectValidationError(parseHolder, {id: 'id-1', state: bad}, 'union');
      }
    }
  });
});
