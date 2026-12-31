import {describe, expect, it} from 'vitest';
import * as TF from '@mionjs/run-types/formats';
import {createMockDataFn, type MockOptions} from '@mionjs/run-types/mocking';
import {defaultMockOptions} from '../../../src/mocking/constants.mock.ts';
import {seedsWhere} from '../../util/mockSeeds.ts';

interface Pair {
  pair: [Pair | undefined, number?];
}

interface Chain {
  a?: number;
  next?: Chain;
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
    const absent = seedsWhere(mock, (value) => (value as {a?: number}).a === undefined, {optionalProbability: undefined});
    expect(absent).toEqual(seedsWhere(mock, (value) => (value as {a?: number}).a === undefined));
    expect(absent.length).toBeGreaterThan(0);
    for (const loop of [createMockDataFn<Chain>(), createMockDataFn({} as Chain)]) {
      for (let seed = 1; seed <= 50; seed++) {
        expect(call(loop, {seed, optionalPropertyProbability: {a: undefined}})).toEqual(call(loop, {seed}));
      }
    }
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
  const counts = ['stringLength', 'maxRandomStringLength', 'arrayLength', 'maxRandomItemsLength'];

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

describe('undefined is the same as leaving the option out', () => {
  interface Everything {
    text: string;
    list: string[];
    count: number;
    big: bigint;
    when: Date;
    either: string | number;
    free: object;
    child?: Everything;
  }
  const nothing: Everything = {text: '', list: [], count: 0, big: 0n, when: new Date(0), either: 1, free: {}};
  const makers = {static: createMockDataFn<Everything>(), value: createMockDataFn(nothing)};
  const unset: Partial<MockOptions>[] = [
    {maxRandomItemsLength: undefined, maxRandomStringLength: undefined, optionalProbability: undefined},
    {objectList: undefined, anyValuesList: undefined, stringCharSet: undefined},
    {minNumber: undefined, maxNumber: undefined, minDate: undefined, maxDate: undefined},
    {stringLength: undefined, arrayLength: undefined, enumIndex: undefined, unionIndex: undefined},
    {maxMockRecursion: undefined, invalid: undefined, invalidLeafProbability: undefined, testCreditCards: undefined},
    {optionalPropertyProbability: undefined, tupleOptions: undefined, paramsOptions: undefined},
  ];

  for (const [title, mock] of Object.entries(makers)) {
    it(`at the call (${title})`, () => {
      for (let seed = 1; seed <= 20; seed++) {
        const plain = mock({mock: {seed}});
        for (const options of unset) expect(mock({mock: {...options, seed}})).toEqual(plain);
      }
    });
  }

  it('at the factory', () => {
    const plain = createMockDataFn<Everything>();
    const options = {mock: {maxRandomItemsLength: undefined, optionalProbability: undefined, objectList: undefined}};
    const mocks = [createMockDataFn<Everything>(undefined, options), createMockDataFn(nothing, options)];
    for (let seed = 1; seed <= 20; seed++) {
      for (const mock of mocks) expect(mock({mock: {seed}})).toEqual(plain({mock: {seed}}));
    }
  });

  it('at the call it keeps what the factory was given', () => {
    const mock = createMockDataFn<number>(undefined, {mock: {minNumber: 5, maxNumber: 5}});
    expect(mock({mock: {minNumber: undefined, maxNumber: undefined}})).toBe(5);
    const seeded = createMockDataFn<number>(undefined, {mock: {seed: 7}});
    expect(seeded({mock: {seed: undefined}})).toBe(seeded());
  });

  it('for a plain object', () => {
    for (const mock of [createMockDataFn<object>(), createMockDataFn({} as object)]) {
      expect(mock({mock: {objectList: undefined, seed: 1}})).toEqual(mock({mock: {seed: 1}}));
    }
  });

  it('in a slot bag, which takes no defaults', () => {
    const mock = createMockDataFn<[string[]]>();
    const {maxRandomItemsLength: _cap, ...bag} = {...defaultMockOptions, maxRandomStringLength: 1};
    const left = (slot: unknown): unknown => mock({mock: {seed: 3, tupleOptions: [slot as MockOptions]}});
    expect(left({...bag, maxRandomItemsLength: undefined})).toEqual(left(bag));
  });
});

describe('a limit that is not finite, or no date, always throws', () => {
  const mocks = [createMockDataFn<boolean>(), createMockDataFn(true as boolean), createMockDataFn(TF.string())];

  it('numbers', () => {
    for (const wrong of [NaN, Infinity, -Infinity]) {
      const bags: [string, Partial<MockOptions>][] = [
        ['minNumber', {minNumber: wrong}],
        ['maxNumber', {maxNumber: wrong}],
        ['maxMockRecursion', {maxMockRecursion: wrong}],
        ['seed', {seed: wrong}],
      ];
      for (const [name, bag] of bags) {
        const text = `${name} must be a finite number, got ${wrong}.`;
        for (const mock of mocks) expect(() => mock({mock: bag})).toThrow(text);
        expect(() => mocks[0]({mock: {tupleOptions: [{...defaultMockOptions, ...bag}]}})).toThrow(text);
      }
      const arms = 'unionIndex must be between 0 and the number of types in the union.';
      for (const mock of mocks) expect(() => mock({mock: {unionIndex: wrong}})).toThrow(arms);
    }
    expect(() => createMockDataFn<boolean>(undefined, {mock: {minNumber: NaN}})).toThrow('minNumber must be a finite number');
    expect(() => createMockDataFn<boolean>(undefined, {mock: {maxNumber: Infinity}})).toThrow('maxNumber must be a finite');
  });

  it('dates and timestamps', () => {
    // The last timestamp a Date can hold.
    const last = 8640000000000000;
    for (const mock of mocks) {
      expect(() => mock({mock: {minDate: new Date(NaN)}})).toThrow('minDate must be a valid date or timestamp, got NaN.');
      expect(() => mock({mock: {maxDate: new Date(NaN)}})).toThrow('maxDate must be a valid date or timestamp, got NaN.');
      expect(() => mock({mock: {minDate: -Infinity}})).toThrow('minDate must be a valid date or timestamp, got -Infinity.');
      expect(() => mock({mock: {maxDate: last + 1}})).toThrow(`maxDate must be a valid date or timestamp, got ${last + 1}.`);
      expect(() => mock({mock: {minDate: -last, maxDate: new Date(last)}})).not.toThrow();
    }
    const slot = {...defaultMockOptions, minDate: new Date(NaN)};
    expect(() => mocks[0]({mock: {paramsOptions: [slot]}})).toThrow('minDate must be a valid date');
  });
});

describe('a limit that is no whole number', () => {
  type Tagged = `big-${bigint}`;
  const bigints = [createMockDataFn<bigint>(), createMockDataFn(1n as bigint)];
  const texts = [createMockDataFn<Tagged>(), createMockDataFn('big-1' as Tagged)];

  it('throws where a bigint is drawn', () => {
    for (const mock of [...bigints, ...texts]) {
      expect(() => mock({mock: {minNumber: 0.5}})).toThrow('minNumber must be a whole number to mock a bigint, got 0.5.');
      expect(() => mock({mock: {maxNumber: 1.5}})).toThrow('maxNumber must be a whole number to mock a bigint, got 1.5.');
    }
    const pair = createMockDataFn<[bigint]>();
    const slot = {...defaultMockOptions, minNumber: 0.5};
    expect(() => pair({mock: {tupleOptions: [slot]}})).toThrow('minNumber must be a whole number');
  });

  it('is fine for a number, and a whole one for a bigint', () => {
    expect(createMockDataFn<number>()({mock: {minNumber: 0.5, maxNumber: 0.5}})).toBe(0.5);
    for (const mock of bigints) expect(mock({mock: {minNumber: 4, maxNumber: 4}})).toBe(4n);
    for (const mock of texts) expect(mock({mock: {minNumber: 4, maxNumber: 4}})).toBe('big-4');
  });
});
