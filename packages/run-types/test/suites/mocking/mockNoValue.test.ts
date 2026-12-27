import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {expectSeedsValid, expectSeedsInvalid, seedsWhere} from '../../util/mockSeeds.ts';

describe('a union arm that can never exist is never picked', () => {
  type DeadArm = {a: never} | string;
  type DeadArmDeep = {a: {b: never}; c: number} | [never] | string;
  type DeadFirst = {a: never} | string | number;
  interface MockNoValueLoop {
    a: MockNoValueLoop;
  }

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<DeadArm>(), (value) => typeof value === 'string');
    expectSeedsValid(createMockDataFn<DeadArmDeep>(), (value) => typeof value === 'string');
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.union([RT.object({a: RT.never()}), TF.string()]);
    expectSeedsValid(createMockDataFn(schema), (value) => typeof value === 'string');
  });

  it('unionIndex counts the arms that are left', () => {
    const mock = createMockDataFn<DeadFirst>();
    expectSeedsValid(mock, (value) => typeof value === 'number', {unionIndex: 1});
    expect(() => mock({mock: {unionIndex: 2}})).toThrow('unionIndex must be between 0 and the number of types in the union.');
  });

  it('a union of only such arms still throws', () => {
    expect(() => createMockDataFn<{a: never} | {b: never}>()({mock: {seed: 1}})).toThrow('Cannot mock never type.');
  });

  it('invalid mocks ignore the arm too', () => {
    expectSeedsInvalid(createMockDataFn<DeadArm>(), createValidateFn<DeadArm>());
  });

  it('a type held only by its own loop still mocks down to the last level', () => {
    const mocked = createMockDataFn<MockNoValueLoop>()({mock: {seed: 1, maxMockRecursion: 2}});
    expect(mocked).toEqual({a: {a: undefined}});
  });
});

describe('a union arm with nothing but non-data is never picked', () => {
  type SymbolArm = {a: symbol} | string;
  type SymbolListArm = symbol[] | string;
  type PromiseArm = {p: Promise<number>} | string;

  it('static createMockDataFn<T>()', () => {
    expectSeedsValid(createMockDataFn<SymbolArm>(), createValidateFn<SymbolArm>());
    expectSeedsValid(createMockDataFn<SymbolListArm>(), createValidateFn<SymbolListArm>());
    expectSeedsValid(createMockDataFn<PromiseArm>(), createValidateFn<PromiseArm>());
  });

  it('value-first createMockDataFn(schema)', () => {
    const schema = RT.union([RT.object({a: RT.symbol()}), TF.string()]);
    expectSeedsValid(createMockDataFn(schema), (value) => typeof value === 'string');
  });

  it('nonDataTypes keeps the arm, as it carries non-data on purpose', () => {
    const picked = seedsWhere(createMockDataFn<SymbolArm>(), (value) => typeof value === 'object', {nonDataTypes: true});
    expect(picked.length).toBeGreaterThan(50);
  });

  it('invalid mocks ignore the arm too', () => {
    expectSeedsInvalid(createMockDataFn<SymbolArm>(), createValidateFn<SymbolArm>());
  });
});
