import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {seedsWhere} from '../../util/mockSeeds.ts';

interface Pair {
  pair: [Pair | undefined, number?];
}

describe('a probability outside 0 to 1 always throws', () => {
  const optional = 'optionalProbability must be between 0 and 1';
  const leaf = 'invalidLeafProbability must be between 0 and 1';
  type MockBag = Record<string, unknown>;
  const call = (mock: unknown, bag: MockBag): unknown =>
    (mock as (options: {mock: MockBag}) => unknown)({mock: {seed: 1, ...bag}});
  const factory = (bag: MockBag): unknown => createMockDataFn<string>(undefined, {mock: bag} as never);

  it('for every type, used or not', () => {
    const mocks = [
      createMockDataFn<string>(),
      createMockDataFn<number[]>(),
      createMockDataFn<{a: number}>(),
      createMockDataFn<{a?: number} | string>(),
      createMockDataFn<[number, string?]>(),
      createMockDataFn(TF.string()),
    ];
    for (const mock of mocks) {
      for (const wrong of [2, -1, NaN]) {
        expect(() => call(mock, {optionalProbability: wrong})).toThrow(optional);
        expect(() => call(mock, {optionalPropertyProbability: {unknownName: wrong}})).toThrow(optional);
        expect(() => call(mock, {invalidLeafProbability: wrong})).toThrow(leaf);
      }
    }
  });

  it('in every slot bag, at any depth, whether the slot exists or not', () => {
    const mock = createMockDataFn<[number, string?]>();
    for (const list of ['tupleOptions', 'paramsOptions']) {
      expect(() => call(mock, {[list]: [undefined, {optionalProbability: 2}]})).toThrow(optional);
      expect(() => call(mock, {[list]: [undefined, undefined, undefined, {invalidLeafProbability: 2}]})).toThrow(leaf);
      expect(() => call(mock, {[list]: [{[list]: [{optionalPropertyProbability: {a: -1}}]}]})).toThrow(optional);
    }
  });

  it('in a slot bag of a type that holds itself', () => {
    const pair = {pair: [undefined]} as Pair;
    for (const mock of [createMockDataFn<Pair>(), createMockDataFn(pair)]) {
      expect(() => call(mock, {tupleOptions: [{tupleOptions: [{optionalProbability: 2}]}]})).toThrow(optional);
    }
  });

  it('at the factory, also when the call passes a good value', () => {
    expect(() => factory({optionalProbability: 2})).toThrow(optional);
    expect(() => factory({optionalPropertyProbability: {a: -1}})).toThrow(optional);
    expect(() => factory({tupleOptions: [{invalidLeafProbability: 2}]})).toThrow(leaf);
  });

  it('undefined is not passed: it never throws', () => {
    const mock = createMockDataFn<{a?: number}>();
    for (const name of ['optionalProbability', 'invalidLeafProbability']) {
      expect(() => call(mock, {[name]: undefined})).not.toThrow();
      expect(() => factory({[name]: undefined, tupleOptions: [{[name]: undefined}]})).not.toThrow();
    }
    expect(() => call(mock, {optionalPropertyProbability: {a: undefined}, tupleOptions: [{}, undefined]})).not.toThrow();
    expect(seedsWhere(mock, (value) => (value as {a?: number}).a === undefined, {optionalProbability: undefined})).toEqual([]);
  });

  it('a bag that holds itself, and a list with empty places', () => {
    const bag: MockBag = {optionalProbability: 0.5};
    const list = [bag];
    bag.tupleOptions = list;
    list.length = 4;
    expect(call(createMockDataFn<string>(), {tupleOptions: list})).toBe(call(createMockDataFn<string>(), {}));
  });
});
