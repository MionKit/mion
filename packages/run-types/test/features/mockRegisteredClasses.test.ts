// A class registered with `registerClassSerializer` mocks as an instance with the values a plain mock draws.

import {afterEach, describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import type {RunType} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import type {MockNodeHook, MockOptions, MockTypeFn} from '@mionjs/run-types/mocking';
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {clearClassSerializers, unregisterClassSerializer} from '../../src/runtypes/classSerializerRegistry.ts';
import {mockRunType} from '../../src/mocking/mockType.ts';
import {defaultMockOptions} from '../../src/mocking/constants.mock.ts';
import {runTypeOf} from '../util/generatedMockCase.ts';
import {checkSameValues, RecordingRandom} from '../util/sameValues.ts';

class MockedCounter {
  count = 0;
  note?: string = 'from the class';
  half(): number {
    return this.count / 2;
  }
}
class MockedPoint {
  static origin = 'static';
  constructor(
    public x: number,
    readonly y: number
  ) {}
  sum(): number {
    return this.x + this.y;
  }
}
class MockedAccount {
  readonly id: number = 0;
  private secret: string = '';
  protected level: number = 0;
  read(): [string, number] {
    return [this.secret, this.level];
  }
}
class MockedTemperature {
  #celsius = 0;
  get celsius(): number {
    return this.#celsius;
  }
  set celsius(value: number) {
    this.#celsius = value;
  }
  get doubled(): number {
    return this.#celsius * 2;
  }
}
class MockedFrozen {
  size = 7;
  constructor() {
    Object.freeze(this);
  }
}
class MockedBox<T> {
  value!: T;
  open(): T {
    return this.value;
  }
}
class MockedNode {
  id = 0;
  next?: MockedNode;
  label(): string {
    return `node ${this.id}`;
  }
}
class MockedTools {
  pattern: RegExp = /own/;
  later: Promise<number> = Promise.resolve(-1);
  n = 0;
}
class MockedBase {
  a = 1;
}
class MockedDerived extends MockedBase {
  b = 2;
}
class MockedPrice {
  constructor(readonly amount: number) {
    if (typeof amount !== 'number') throw new Error('no amount');
  }
}
class MockedClosed {
  n = 0;
  constructor() {
    throw new Error('closed');
  }
}
class MockedStored {
  constructor(readonly amount: number) {}
  twice(): number {
    return this.amount * 2;
  }
}
class MockedPicky {
  #age = 0;
  get age(): number {
    return this.#age;
  }
  set age(value: number) {
    if (value > 0) throw new Error(`no such age`);
    this.#age = value;
  }
}
class MockedKeyed {
  [key: symbol]: number;
}
class MockedProto {
  ['__proto__'] = 'own';
  n = 0;
}
class þMocked {
  n = 0;
}
class MockedText {
  n = 0;
  constructor() {
    throw 'closed';
  }
}

afterEach(() => clearClassSerializers());

type Draw = (options?: Partial<MockOptions>, seed?: number) => {value: unknown; draws: number[]};

/** The walker, with every draw it makes. */
const walks =
  (runType: RunType): Draw =>
  (options = {}, seed = 3) => {
    const random = new RecordingRandom(seed);
    const value = mockRunType(runType, {mock: {...defaultMockOptions, ...options, random}}, []);
    return {value, draws: random.log};
  };

/** The public function: the generated one where the type has it. It logs no draws. */
const calls =
  (mock: MockTypeFn): Draw =>
  (options = {}, seed = 3) => ({value: mock({mock: {...options, seed}}), draws: []});

interface InstanceCase {
  cls: new (...args: never[]) => object;
  mock: MockTypeFn;
  id: string;
  validate: (value: unknown) => boolean;
  register: () => void;
  /** Members the class computes itself. */
  computed?: string[];
}

const INSTANCES: InstanceCase[] = [
  {
    cls: MockedCounter,
    mock: createMockDataFn<MockedCounter>() as MockTypeFn,
    id: getRunTypeId<MockedCounter>(),
    validate: createValidateFn<MockedCounter>(),
    register: () => registerClassSerializer(MockedCounter),
  },
  {
    cls: MockedCounter,
    mock: createMockDataFn(new MockedCounter()) as MockTypeFn,
    id: getRunTypeId(new MockedCounter()),
    validate: createValidateFn(new MockedCounter()),
    register: () => registerClassSerializer(MockedCounter),
  },
  {
    cls: MockedPoint,
    mock: createMockDataFn<MockedPoint>() as MockTypeFn,
    id: getRunTypeId<MockedPoint>(),
    validate: createValidateFn<MockedPoint>(),
    register: () => registerClassSerializer<MockedPoint>(MockedPoint, {deserialize: ({x, y}) => new MockedPoint(x + 1, y)}),
  },
  {
    cls: MockedAccount,
    mock: createMockDataFn<MockedAccount>() as MockTypeFn,
    id: getRunTypeId<MockedAccount>(),
    validate: createValidateFn<MockedAccount>(),
    register: () => registerClassSerializer(MockedAccount),
  },
  {
    cls: MockedTemperature,
    mock: createMockDataFn<MockedTemperature>() as MockTypeFn,
    id: getRunTypeId<MockedTemperature>(),
    validate: createValidateFn<MockedTemperature>(),
    register: () => registerClassSerializer(MockedTemperature),
    computed: ['doubled'],
  },
  {
    cls: MockedTools,
    mock: createMockDataFn<MockedTools>() as MockTypeFn,
    id: getRunTypeId<MockedTools>(),
    validate: createValidateFn<MockedTools>(),
    register: () => registerClassSerializer(MockedTools),
  },
  {
    cls: MockedBox,
    mock: createMockDataFn<MockedBox<string>>() as MockTypeFn,
    id: getRunTypeId<MockedBox<string>>(),
    validate: createValidateFn<MockedBox<string>>(),
    register: () => registerClassSerializer(MockedBox),
  },
  {
    cls: MockedNode,
    mock: createMockDataFn<MockedNode>() as MockTypeFn,
    id: getRunTypeId<MockedNode>(),
    validate: createValidateFn<MockedNode>(),
    register: () => registerClassSerializer(MockedNode),
  },
  {
    cls: MockedStored,
    mock: createMockDataFn<MockedStored>() as MockTypeFn,
    id: getRunTypeId<MockedStored>(),
    validate: createValidateFn<MockedStored>(),
    register: () =>
      registerClassSerializer<MockedStored, string>(MockedStored, {
        serialize: (stored) => String(stored.amount),
        deserialize: (wire) => new MockedStored(Number(wire)),
      }),
  },
];

/** Registering changes no draw and no value a plain mock gives. */
function expectInstance({cls, validate, register, computed = []}: InstanceCase, draw: Draw, options?: Partial<MockOptions>) {
  for (let seed = 1; seed <= 30; seed++) {
    clearClassSerializers();
    const plain = draw(options, seed);
    expect(Object.getPrototypeOf(plain.value)).toBe(Object.prototype);
    register();
    const made = draw(options, seed);
    expect(made.value).toBeInstanceOf(cls);
    expect(made.draws).toEqual(plain.draws);
    expect(validate(made.value)).toBe(true);
    for (const [key, value] of Object.entries(plain.value as object)) {
      if (value !== undefined && !computed.includes(key)) expect(Reflect.get(made.value as object, key), key).toEqual(value);
    }
  }
}

describe('a mock of a registered class is an instance', () => {
  for (const [side, drawOf] of [
    ['walker', (_mock: MockTypeFn, id: string) => walks(runTypeOf(id))],
    ['public function', (mock: MockTypeFn) => calls(mock)],
  ] as const) {
    describe(side, () => {
      for (const row of INSTANCES) {
        const how = row.id === getRunTypeId<MockedCounter>() && row !== INSTANCES[0] ? ' by value' : '';
        it(`${row.cls.name}${how}: the drawn values in an instance validate accepts`, () => {
          expectInstance(row, drawOf(row.mock, row.id), {promiseTimeOut: 0});
        });
      }

      it('zero arguments: the drawn values, live methods, the class default for an absent optional', () => {
        const register = () => registerClassSerializer(MockedCounter);
        for (const [mock, id] of [
          [createMockDataFn<MockedCounter>(), getRunTypeId<MockedCounter>()],
          [createMockDataFn(new MockedCounter()), getRunTypeId(new MockedCounter())],
        ] as const) {
          const draw = drawOf(mock as MockTypeFn, id);
          const plain = (clearClassSerializers(), draw({optionalProbability: 0}).value as MockedCounter);
          register();
          const made = draw({optionalProbability: 0}).value as MockedCounter;
          expect(made.count).toBe(plain.count);
          expect(made.half()).toBe(plain.count / 2);
          expect(plain.note).toBeUndefined();
          expect(made.note).toBe('from the class');
        }
      });

      it('constructor arguments: its deserialize gets the drawn values, and they win over what it changes', () => {
        const seen: unknown[] = [];
        registerClassSerializer<MockedPoint>(MockedPoint, {
          deserialize: (data) => {
            seen.push(data);
            return new MockedPoint(data.x + 1000000, data.y);
          },
        });
        const draw = drawOf(createMockDataFn<MockedPoint>() as MockTypeFn, getRunTypeId<MockedPoint>());
        const made = draw({nonDataTypes: true}).value as MockedPoint;
        expect(seen.at(-1)).toEqual({x: made.x, y: made.y});
        expect(made.x).toBeLessThan(1000000);
        expect(made.sum()).toBe(made.x + made.y);
        expect(Object.keys(made)).not.toContain('origin');
      });

      it('readonly, private and protected members are set', () => {
        const draw = drawOf(createMockDataFn<MockedAccount>() as MockTypeFn, getRunTypeId<MockedAccount>());
        const plain = draw().value as Record<string, unknown>;
        registerClassSerializer(MockedAccount);
        const made = draw().value as MockedAccount;
        expect([made.id, ...made.read()]).toEqual([plain.id, plain.secret, plain.level]);
      });

      it('a setter runs, a getter alone keeps its own value, and a frozen instance stays as it is', () => {
        const temperature = drawOf(createMockDataFn<MockedTemperature>() as MockTypeFn, getRunTypeId<MockedTemperature>());
        const plain = temperature().value as {celsius: number; doubled: number};
        registerClassSerializer(MockedTemperature);
        const made = temperature().value as MockedTemperature;
        expect(made.celsius).toBe(plain.celsius);
        expect(made.doubled).toBe(plain.celsius * 2);
        registerClassSerializer(MockedFrozen);
        const frozen = drawOf(createMockDataFn<MockedFrozen>() as MockTypeFn, getRunTypeId<MockedFrozen>());
        expect((frozen().value as MockedFrozen).size).toBe(7);
      });

      it('a method stays its own with nonDataTypes', () => {
        registerClassSerializer(MockedCounter);
        const draw = drawOf(createMockDataFn<MockedCounter>() as MockTypeFn, getRunTypeId<MockedCounter>());
        const made = draw({nonDataTypes: true}).value as MockedCounter;
        expect(Object.keys(made)).not.toContain('half');
        expect(made.half()).toBe(made.count / 2);
      });

      it('a RegExp and a Promise member: the class keeps its own only when nothing is drawn', async () => {
        registerClassSerializer(MockedTools);
        const draw = drawOf(createMockDataFn<MockedTools>() as MockTypeFn, getRunTypeId<MockedTools>());
        const bare = draw({promiseTimeOut: 0}).value as MockedTools;
        expect(bare.pattern.source).toBe('own');
        expect(await bare.later).toBeGreaterThanOrEqual(0);
        const full = draw({promiseTimeOut: 0, nonDataTypes: true, regexpList: [/drawn/]}).value as MockedTools;
        expect(full.pattern.source).toBe('drawn');
      });

      it('generic, in a list, in a Map, in a union, and inside itself down to the last level', () => {
        registerClassSerializer(MockedBox);
        registerClassSerializer(MockedNode);
        const box = drawOf(createMockDataFn<MockedBox<string>>() as MockTypeFn, getRunTypeId<MockedBox<string>>());
        expect(typeof (box().value as MockedBox<string>).open()).toBe('string');
        const list = drawOf(createMockDataFn<MockedNode[]>() as MockTypeFn, getRunTypeId<MockedNode[]>());
        for (const node of list({arrayLength: 3}).value as MockedNode[]) expect(node.label()).toBe(`node ${node.id}`);
        const map = drawOf(createMockDataFn<Map<string, MockedNode>>() as MockTypeFn, getRunTypeId<Map<string, MockedNode>>());
        for (const node of (map({arrayLength: 3}).value as Map<string, MockedNode>).values()) {
          expect(node).toBeInstanceOf(MockedNode);
        }
        const union = drawOf(createMockDataFn<MockedNode | string>() as MockTypeFn, getRunTypeId<MockedNode | string>());
        const arms = [0, 1].map((unionIndex) => union({unionIndex}).value);
        expect(arms.filter((arm) => arm instanceof MockedNode)).toHaveLength(1);
        const nested = drawOf(createMockDataFn<MockedNode>() as MockTypeFn, getRunTypeId<MockedNode>());
        const top = nested({optionalProbability: 1, maxMockRecursion: 3}).value as MockedNode;
        let depth = 0;
        for (let node: MockedNode | undefined = top; node; node = node.next) {
          expect(node).toBeInstanceOf(MockedNode);
          depth++;
        }
        expect(depth).toBe(3);
      });

      it('follows the registry between calls, and leaves a subclass that is not registered plain', () => {
        const draw = drawOf(createMockDataFn<MockedCounter>() as MockTypeFn, getRunTypeId<MockedCounter>());
        expect(draw().value).not.toBeInstanceOf(MockedCounter);
        registerClassSerializer(MockedCounter);
        expect(draw().value).toBeInstanceOf(MockedCounter);
        unregisterClassSerializer(MockedCounter);
        expect(draw().value).not.toBeInstanceOf(MockedCounter);
        registerClassSerializer(MockedCounter);
        expect(draw().value).toBeInstanceOf(MockedCounter);
        registerClassSerializer(MockedBase);
        const derived = drawOf(createMockDataFn<MockedDerived>() as MockTypeFn, getRunTypeId<MockedDerived>());
        expect(derived().value).not.toBeInstanceOf(MockedBase);
      });

      it('what the constructor, the deserialize or a setter throws reaches the caller', () => {
        registerClassSerializer(MockedClosed);
        const closed = drawOf(createMockDataFn<MockedClosed>() as MockTypeFn, getRunTypeId<MockedClosed>());
        expect(() => closed()).toThrow(/^\[data-class-constructor-failed\].*Original error: closed$/s);
        const price = drawOf(createMockDataFn<MockedPrice>() as MockTypeFn, getRunTypeId<MockedPrice>());
        registerClassSerializer<MockedPrice>(MockedPrice, {
          deserialize: () => {
            throw new Error('refused');
          },
        });
        expect(() => price()).toThrow(/^refused$/);
        registerClassSerializer(MockedPicky);
        const picky = drawOf(createMockDataFn<MockedPicky>() as MockTypeFn, getRunTypeId<MockedPicky>());
        expect(() => picky()).toThrow(/^no such age$/);
      });

      it('a symbol key is set, and `__proto__` swaps no prototype', () => {
        registerClassSerializer(MockedKeyed);
        registerClassSerializer(MockedProto);
        const keyed = drawOf(createMockDataFn<MockedKeyed>() as MockTypeFn, getRunTypeId<MockedKeyed>());
        const made = keyed({maxRandomItemsLength: 5}, 4).value as MockedKeyed;
        expect(made).toBeInstanceOf(MockedKeyed);
        expect(typeof made[Symbol.for('key0')]).toBe('number');
        const proto = drawOf(createMockDataFn<MockedProto>() as MockTypeFn, getRunTypeId<MockedProto>());
        const kept = proto().value as object;
        expect(Object.getPrototypeOf(kept)).toBe(MockedProto.prototype);
        expect(Object.getOwnPropertyDescriptor(kept, '__proto__')?.value).toBe('own');
      });

      it('a class whose name starts with the letter TypeScript marks its own names with', () => {
        registerClassSerializer(þMocked);
        const draw = drawOf(createMockDataFn<þMocked>() as MockTypeFn, getRunTypeId<þMocked>());
        expect(draw().value).toBeInstanceOf(þMocked);
      });

      it('its own serialize, and a constructor that throws a text', () => {
        registerClassSerializer<MockedText, number>(MockedText, {serialize: (text) => text.n});
        const draw = drawOf(createMockDataFn<MockedText>() as MockTypeFn, getRunTypeId<MockedText>());
        expect(() => draw()).toThrow(
          /^\[mock-class-constructor-failed\].*failed\. Supply the value with a mock hook\. Original error: closed$/s
        );
      });

      it('its own serialize: the constructor and the drawn values, never its deserialize', () => {
        let reads = 0;
        registerClassSerializer<MockedStored, string>(MockedStored, {
          serialize: (stored) => String(stored.amount),
          deserialize: (wire) => (reads++, new MockedStored(Number(wire))),
        });
        const stored = drawOf(createMockDataFn<MockedStored>() as MockTypeFn, getRunTypeId<MockedStored>());
        const made = stored().value as MockedStored;
        expect(made.twice()).toBe(made.amount * 2);
        expect(reads).toBe(0);
        registerClassSerializer<MockedPrice, string>(MockedPrice, {
          serialize: (price) => String(price.amount),
          deserialize: (wire) => new MockedPrice(Number(wire)),
        });
        const price = drawOf(createMockDataFn<MockedPrice>() as MockTypeFn, getRunTypeId<MockedPrice>());
        expect(() => price()).toThrow(
          /^\[mock-class-constructor-failed\] Cannot mock class "MockedPrice".*Supply the value with a mock hook\. Original error: no amount$/s
        );
      });
    });
  }

  it('the generated mock and the walker give the same instance', async () => {
    registerClassSerializer(MockedCounter);
    registerClassSerializer(MockedAccount);
    registerClassSerializer(MockedTemperature);
    registerClassSerializer(MockedTools);
    registerClassSerializer(MockedNode);
    registerClassSerializer(MockedClosed);
    registerClassSerializer<MockedPoint>(MockedPoint, {deserialize: ({x, y}) => new MockedPoint(x, y)});
    registerClassSerializer<MockedStored, string>(MockedStored, {
      serialize: (stored) => String(stored.amount),
      deserialize: (wire) => new MockedStored(Number(wire)),
    });
    createMockDataFn<
      [MockedCounter, MockedAccount, MockedTemperature, MockedTools, MockedNode, MockedClosed, MockedPoint, MockedStored]
    >();
    const ids = {
      MockedCounter: getRunTypeId<MockedCounter>(),
      MockedAccount: getRunTypeId<MockedAccount>(),
      MockedTemperature: getRunTypeId<MockedTemperature>(),
      MockedTools: getRunTypeId<MockedTools>(),
      MockedNode: getRunTypeId<MockedNode>(),
      MockedClosed: getRunTypeId<MockedClosed>(),
      MockedPoint: getRunTypeId<MockedPoint>(),
      MockedStored: getRunTypeId<MockedStored>(),
    };
    const seeds = Array.from({length: 20}, (_, i) => i + 1);
    for (const [title, id] of Object.entries(ids)) {
      for (const options of [{}, {nonDataTypes: true, promiseTimeOut: 0}, {optionalProbability: 1, maxMockRecursion: 3}]) {
        const report = await checkSameValues(runTypeOf(id), {title, seeds, calls: 3, options});
        expect(report.generated, title).toBe(true);
        expect(report.difference, title).toBeUndefined();
      }
    }
  });

  it('a hook value for the class is used as it is, one for a member lands in the instance', () => {
    let built = 0;
    registerClassSerializer<MockedCounter>(MockedCounter, {deserialize: () => (built++, new MockedCounter())});
    const mock = createMockDataFn<MockedCounter>();
    const whole = {count: 1};
    const valueFor = (id: string, value: unknown): MockNodeHook => ({
      root: 0,
      value: (_cursor, {runType}) => (runType.id === id ? {value} : undefined),
    });
    expect(mock({hook: valueFor(getRunTypeId<MockedCounter>(), whole)})).toBe(whole);
    expect(built).toBe(0);
    const made = mock({hook: valueFor(getRunTypeId<number>(), 42)});
    expect(made).toBeInstanceOf(MockedCounter);
    expect(made.count).toBe(42);
  });

  it('an invalid mock still fails validate', () => {
    registerClassSerializer(MockedCounter);
    const mock = createMockDataFn<{list: MockedCounter[]; one: MockedCounter}>();
    const validate = createValidateFn<{list: MockedCounter[]; one: MockedCounter}>();
    for (let seed = 1; seed <= 50; seed++) {
      expect(validate(mock({mock: {seed, arrayLength: 2, invalid: true}}))).toBe(false);
      expect(validate(mock({mock: {seed, arrayLength: 2}}))).toBe(true);
    }
  });

  it('gives the class its decoder gives', () => {
    registerClassSerializer(MockedCounter);
    const decoded = createJsonDecoderFn<MockedCounter>()('{"count":4}');
    expect(Object.getPrototypeOf(createMockDataFn<MockedCounter>()())).toBe(Object.getPrototypeOf(decoded));
  });
});
