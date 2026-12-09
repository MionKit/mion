import {describe, expect, it} from 'vitest';
import {createValidateFn, getRunTypeId} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';

type UnionValue = Date | number | string;

describe('value-first narrowed type resolution', () => {
  it('resolves narrowed const to the narrowed member for createMockDataFn and getRunTypeId', () => {
    const narrowed: UnionValue = 'hello';
    const mockNarrowed = createMockDataFn(narrowed);
    const mockStatic = createMockDataFn<string>();

    expect(getRunTypeId(narrowed)).toBe(getRunTypeId<string>());
    expect(getRunTypeId(narrowed)).not.toBe(getRunTypeId<UnionValue>());

    for (let i = 0; i < 20; i++) {
      expect(typeof mockNarrowed()).toBe('string');
      expect(typeof mockStatic()).toBe('string');
    }
  });

  it('keeps the declared union for `as U`, reassigned `let`, and function parameters', () => {
    const asserted = 'hello' as UnionValue;
    const isUnionAsserted = createValidateFn(asserted);
    expect(getRunTypeId(asserted)).toBe(getRunTypeId<UnionValue>());
    expect(isUnionAsserted('hi')).toBe(true);
    expect(isUnionAsserted(42)).toBe(true);
    expect(isUnionAsserted(new Date())).toBe(true);

    let reassigned: UnionValue = 'hello';
    reassigned = Math.random() > 2 ? new Date() : (42 as UnionValue);
    expect(getRunTypeId(reassigned)).toBe(getRunTypeId<UnionValue>());

    function idFromParam(value: UnionValue): string {
      return getRunTypeId(value);
    }
    expect(idFromParam('hello')).toBe(getRunTypeId<UnionValue>());
  });
});
