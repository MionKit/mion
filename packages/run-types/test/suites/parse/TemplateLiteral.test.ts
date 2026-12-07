import {describe, expect, it} from 'vitest';
import {createParseFn, createRestoreFromJsonFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

type UserId = `user_${number}`;
type PathTag = `v1/${string}/end`;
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
    expectValidationError(parseStatic, 42, 'templateLiteral');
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
});
