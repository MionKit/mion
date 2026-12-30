import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {seedsWhere} from '../../util/mockSeeds.ts';

interface Pair {
  pair: [Pair | undefined, number?];
}

type MockBag = Record<string, unknown>;
const call = (mock: unknown, bag: MockBag): unknown => (mock as (options: {mock: MockBag}) => unknown)({mock: {seed: 1, ...bag}});

describe('a probability outside 0 to 1 always throws', () => {
  const optional = 'optionalProbability must be between 0 and 1';
  const leaf = 'invalidLeafProbability must be between 0 and 1';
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
      expect(() => call(mock, {[list]: [{minNumber: 2, maxNumber: 1}]})).toThrow('minNumber cannot');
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

describe('limits the wrong way round and counts no list has always throw', () => {
  const counts = ['stringLength', 'maxRandomStringLength', 'symbolLength', 'arrayLength', 'maxRandomItemsLength'];

  it('at the factory and at the call, whether the type uses them or not', () => {
    for (const mock of [createMockDataFn<boolean>(), createMockDataFn(TF.string())]) {
      expect(() => mock({mock: {minNumber: 2, maxNumber: 1}})).toThrow('minNumber cannot be greater than maxNumber');
      expect(() => mock({mock: {minDate: new Date(2), maxDate: 1}})).toThrow('minDate cannot be greater than maxDate');
      for (const name of counts) {
        for (const wrong of [-1, 1.5, NaN, Infinity]) {
          expect(() => mock({mock: {[name]: wrong}})).toThrow(`${name} must be a whole number, 0 or more`);
        }
        expect(() => mock({mock: {[name]: undefined}})).not.toThrow();
        expect(() => mock({mock: {[name]: 0}})).not.toThrow();
      }
    }
    expect(() => createMockDataFn<boolean>(undefined, {mock: {arrayLength: -1}})).toThrow('arrayLength must be');
  });

  it('a minimum of the factory and a maximum of the call are one pair', () => {
    const mock = createMockDataFn<boolean>(undefined, {mock: {minNumber: 5}});
    expect(() => mock({mock: {maxNumber: 1}})).toThrow('minNumber cannot be greater than maxNumber');
  });

  it('a minimum alone above the default maximum throws only where a number is drawn', () => {
    const options = {mock: {minNumber: 20000}};
    expect(createMockDataFn<boolean>()(options)).toBeTypeOf('boolean');
    expect(() => createMockDataFn<number>()(options)).toThrow('min cannot be greater than max');
    expect(() => createMockDataFn<bigint>()(options)).toThrow('min cannot be greater than max');
    expect(() => createMockDataFn(TF.bigInt())(options)).toThrow('min cannot be greater than max');
  });
});

describe('an enumIndex that is no whole number, 0 or more, always throws', () => {
  enum Answer {
    No,
    Yes,
  }
  const mocks = [createMockDataFn<Answer>(), createMockDataFn(Answer.Yes as Answer), createMockDataFn<string>()];

  it('in a call, in a slot bag and at the factory', () => {
    for (const enumIndex of [-1, 0.5, NaN, Infinity]) {
      const text = `enumIndex must be a whole number, 0 or more, got ${enumIndex}.`;
      for (const mock of mocks) {
        expect(() => mock({mock: {enumIndex}})).toThrow(text);
        expect(() => mock({mock: {paramsOptions: [{...defaultMockOptions, enumIndex}]}})).toThrow(text);
      }
      expect(() => createMockDataFn<Answer>(undefined, {mock: {enumIndex}})).toThrow(text);
    }
  });

  it('past the last member, where an enum is drawn', () => {
    const text = 'enumIndex must be below 2, the number of enum members, got 2.';
    for (const mock of mocks.slice(0, 2)) expect(() => mock({mock: {enumIndex: 2}})).toThrow(text);
    expect(mocks[2]({mock: {enumIndex: 2}})).toBeTypeOf('string');
  });

  it('a whole number or undefined does not', () => {
    for (const mock of mocks.slice(0, 2)) {
      expect(mock({mock: {enumIndex: 1}})).toBe(Answer.Yes);
      expect([Answer.No, Answer.Yes]).toContain(mock({mock: {enumIndex: undefined}}));
    }
  });
});
