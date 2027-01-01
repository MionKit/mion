// Both createMockDataFn call shapes are covered (the marker coverage rule): the static `<T>()` and a value or schema.

import {describe, expect, it} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn, type MockFieldContext, type MockTypeFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';
import '@mionjs/run-types/formats';

interface User {
  name: string;
  age: number;
  tags: string[];
}

const ada: User = {name: 'Ada', age: 1, tags: ['x']};
class StoredBox {
  constructor(
    public id: number,
    public name: string
  ) {}
}
const SEEDS = Array.from({length: 20}, (_, index) => index + 1);

describe('mock values: a field by name', () => {
  it('a function answers for its field, the others stay random', () => {
    for (const mock of [
      createMockDataFn<User>(undefined, {values: {name: () => 'Ada'}}),
      createMockDataFn(ada, {values: {name: () => 'Ada'}}),
    ]) {
      const user = mock({mock: {seed: 1}});
      expect(user.name).toBe('Ada');
      expect(user.age).toBeTypeOf('number');
      expect(Array.isArray(user.tags)).toBe(true);
    }
  });

  it('one function answers for the whole value, on a schema too', () => {
    expect(createMockDataFn<User>(undefined, {values: () => ada})()).toEqual(ada);
    const schema = RT.object({name: TF.string(), age: TF.number(), tags: RT.array(TF.string())});
    expect(createMockDataFn(schema, {values: {name: () => 'Bob'}})().name).toBe('Bob');
    expect(createMockDataFn(schema, {values: () => ada})()).toEqual(ada);
  });

  it('names inherited from a class ask for nothing', () => {
    class Base {
      name(): string {
        return 'inherited';
      }
    }
    class Settings extends Base {
      age = () => 41;
    }
    for (const mock of [createMockDataFn<User>(), createMockDataFn(ada)]) {
      const user = mock({values: new Settings(), mock: {seed: 1}});
      expect(user.name).toBe(mock({mock: {seed: 1}}).name);
      expect(user.age).toBe(41);
    }
  });

  it('settings reach nested objects, lists, tuples, Maps and Sets', () => {
    interface Deep {
      home: {zip: string; at: [string, number]};
      rows: {id: number; on: boolean}[];
      byKey: Map<string, {n: number}>;
      members: Set<number>;
    }
    const mock = createMockDataFn<Deep>(undefined, {
      values: {
        home: {zip: () => 'z', at: [() => 'first', {min: 5, max: 6}]},
        rows: {length: 3, items: {id: () => 7}},
        byKey: {keys: () => 'k', values: {n: () => 1}},
        members: {items: () => 4},
      },
    });
    for (const seed of SEEDS) {
      const deep = mock({mock: {seed}});
      expect(deep.home.zip).toBe('z');
      expect(deep.home.at[0]).toBe('first');
      expect([5, 6]).toContain(deep.home.at[1]);
      expect(deep.rows.map((row) => row.id)).toEqual([7, 7, 7]);
      expect(deep.byKey.size === 0 || deep.byKey.get('k')?.n === 1).toBe(true);
      expect(deep.members.size === 0 || (deep.members.size === 1 && deep.members.has(4))).toBe(true);
    }
  });

  it('a stored mock function takes them, whatever its type', () => {
    type Pair = [string, number];
    type Shape = {kind: 'a'; n: number} | {kind: 'b'; s: string};
    const stored: {
      pair: MockTypeFn<Pair>;
      map: MockTypeFn<Map<string, number>>;
      box: MockTypeFn<StoredBox>;
      shape: MockTypeFn<Shape>;
    } = {
      pair: createMockDataFn<Pair>(),
      map: createMockDataFn<Map<string, number>>(),
      box: createMockDataFn<StoredBox>(),
      shape: createMockDataFn<Shape>(),
    };
    const pair = stored.pair({values: [() => 'first', undefined]});
    expect(pair[0]).toBe('first');
    expect(typeof pair[1]).toBe('number');
    for (const value of stored.map({values: {values: () => 7}}).values()) expect(value).toBe(7);
    expect(stored.box({values: {id: () => 3}}).id).toBe(3);
    expect(stored.shape({values: () => ({kind: 'b', s: 'x'})})).toEqual({kind: 'b', s: 'x'});
  });

  it('a field called like a setting is still a field', () => {
    interface Clash {
      items: string[];
      length: number;
      keys: string;
      values: {min: string};
      min: number;
      toString: string;
    }
    const clash = createMockDataFn<Clash>(undefined, {
      values: {
        items: {items: () => 'x', length: 1},
        length: () => 5,
        keys: () => 'k',
        values: {min: () => 'm'},
        min: {min: 1, max: 1},
      },
    })();
    expect(clash.items).toEqual(['x']);
    expect([clash.length, clash.keys, clash.values.min, clash.min]).toEqual([5, 'k', 'm', 1]);
    expect(clash.toString).toBeTypeOf('string');
  });

  it('`random` repeats under a seed, `generate` runs a named generator', () => {
    const mock = createMockDataFn<User>(undefined, {
      values: {
        age: ({random}) => random.int(1, 1000),
        name: ({generate}) => generate('firstName', {minLength: 3, maxLength: 4}),
      },
    });
    for (const seed of SEEDS) {
      const user = mock({mock: {seed}});
      expect(mock({mock: {seed}})).toEqual(user);
      expect(user.name.length === 3 || user.name.length === 4).toBe(true);
    }
  });

  it('`values` at the call replace those of the factory', () => {
    const mock = createMockDataFn<User>(undefined, {values: {name: () => 'factory', age: () => 1}});
    expect(mock().name).toBe('factory');
    const user = mock({values: {name: () => 'call'}, mock: {seed: 2, minNumber: 5}});
    expect(user.name).toBe('call');
    expect(user.age).toBeGreaterThanOrEqual(5);
    expect(mock({values: undefined}).age).toBe(1);
    expect(mock({values: {}}).name).not.toBe('factory');
  });

  it('a format rewrites an answer, and limits stay in force beside it', () => {
    type Row = {low: TF.String<{maxLength: 9; transform: {lowercase: true}}>; n: TF.Number<{min: 1; max: 2}>};
    const row = createMockDataFn<Row>(undefined, {values: {low: () => 'ABC'}})();
    expect(row.low).toBe('abc');
    expect(row.n >= 1 && row.n <= 2).toBe(true);
  });

  it('`values` that name nothing change nothing', () => {
    interface Open {
      a?: string;
      b: number | null;
      list: number[];
    }
    const open: Open = {b: null, list: []};
    for (const mock of [createMockDataFn<Open>(), createMockDataFn(open)]) {
      for (const seed of SEEDS) {
        expect(mock({mock: {seed}, values: {}})).toEqual(mock({mock: {seed}}));
        expect(mock({mock: {seed}, values: undefined})).toEqual(mock({mock: {seed}}));
      }
    }
  });
});

describe('mock values: what you name is there', () => {
  interface Loose {
    nick?: string;
    address?: {zip: string; city?: string};
    home: {zip: string} | null;
    pair: [string, number?];
    list?: TF.FormattedArray<string[], {minItems: 2}>;
  }
  const loose: Loose = {home: null, pair: ['x']};
  const mock = {optionalProbability: 0};

  it('an optional field, slot and a field that may be null', () => {
    const values = {
      nick: () => 'n',
      address: {zip: () => 'z'},
      home: {zip: () => 'h'},
      pair: [undefined, () => 3] as [undefined, () => number],
    };
    for (const create of [createMockDataFn<Loose>(undefined, {values}), createMockDataFn(loose, {values})]) {
      for (const seed of SEEDS) {
        const value = create({mock: {...mock, seed}});
        expect(value.nick).toBe('n');
        expect(value.address?.zip).toBe('z');
        expect(value.address?.city).toBeUndefined();
        expect(value.home?.zip).toBe('h');
        expect(value.pair[1]).toBe(3);
        expect(value.list).toBeUndefined();
      }
    }
  });

  it('settings that name nothing inside keep the field too', () => {
    for (const seed of SEEDS) {
      const value = createMockDataFn<Loose>()({values: {address: {}, home: {}}, mock: {...mock, seed}});
      expect([typeof value.address?.zip, typeof value.home?.zip]).toEqual(['string', 'string']);
    }
  });

  it('`() => undefined` and `() => null` leave it out', () => {
    const values = {nick: () => undefined, address: () => undefined, home: () => null, list: () => undefined};
    const value = createMockDataFn<Loose>(undefined, {values, mock: {optionalProbability: 1}})();
    expect([value.nick, value.address, value.home, value.list]).toEqual([undefined, undefined, null, undefined]);
  });

  it('an optional field survives a maximum, and throws when two are too many', () => {
    type Few = TF.FormattedObject<{a?: string; b?: string; c?: string}, {maxProperties: 1}>;
    for (const seed of SEEDS) {
      expect(createMockDataFn<Few>()({values: {c: () => 'c'}, mock: {seed, optionalProbability: 1}})).toEqual({c: 'c'});
    }
    const two = {b: () => 'b', c: () => 'c'};
    expect(() => createMockDataFn<Few>()({values: two})).toThrow('candidates all failed the formattedObject constraints');
  });

  it('a named optional slot is never dropped to meet a rule', () => {
    type AtMostOne = TF.FormattedArray<[string, number?], {maxItems: 1}>;
    type Different = TF.FormattedArray<[number, number?], {uniqueItems: true}>;
    type Refused = TF.FormattedObject<[string, number?, boolean?], {patternProperties: {'^1$': string}}>;
    type RefusedField = TF.FormattedObject<{a?: string}, {patternProperties: {'^a$': number}}>;
    const always = {optionalProbability: 1};
    for (const seed of SEEDS) {
      const run = {mock: {...always, seed}};
      expect(createMockDataFn<AtMostOne>()(run)).toHaveLength(1);
      expect(createMockDataFn<Refused>()(run)).toHaveLength(1);
      expect(createMockDataFn<RefusedField>()(run)).toEqual({});
    }
    expect(() => createMockDataFn<AtMostOne>()({values: [undefined, () => 1], mock: always})).toThrow('candidates all failed');
    expect(() => createMockDataFn<Different>()({values: [() => 1, () => 1]})).toThrow('candidates all failed');
    expect(() => createMockDataFn<Refused>()({values: [undefined, undefined, () => true], mock: always})).toThrow(
      'no value found for index 1'
    );
    expect(() => createMockDataFn<RefusedField>()({values: {a: () => 'x'}})).toThrow("no value found for property 'a'");
  });

  it('settings go as deep as they are written, past `maxMockRecursion`', () => {
    interface Tree {
      value: number;
      left?: Tree;
    }
    const tree = createMockDataFn<Tree>()({
      values: {left: {left: {left: {value: () => 5}}}},
      mock: {maxMockRecursion: 1, optionalProbability: 0},
    });
    expect(tree.left?.left?.left?.value).toBe(5);
  });
});

describe('mock values: limits and lengths', () => {
  it('`min` and `max` bound a plain number and Date', () => {
    interface Limits {
      n: number;
      when: Date;
    }
    const min = new Date('2001-01-01');
    const max = new Date('2001-01-02');
    const mock = createMockDataFn<Limits>(undefined, {values: {n: {min: 100, max: 101}, when: {min, max}}});
    for (const seed of SEEDS) {
      const value = mock({mock: {seed}});
      expect([100, 101]).toContain(value.n);
      expect(value.when >= min && value.when <= max).toBe(true);
    }
    const fraction = createMockDataFn<Limits>()({values: {n: {min: 0.2, max: 0.8}}});
    expect(fraction.n >= 0.2 && fraction.n <= 0.8).toBe(true);
    expect(() => createMockDataFn<Limits>()({values: {n: {min: 20000}}})).toThrow(
      'Cannot mock `values.n`: its `min` 20000 is above its `max` 10000.'
    );
    expect(() => createMockDataFn<Limits>()({values: {when: {min: max}}, mock: {maxDate: min}})).toThrow(
      'Cannot mock `values.when`: its `min` 2001-01-02T00:00:00.000Z is above its `max` 2001-01-01T00:00:00.000Z.'
    );
  });

  it('`length` is exact, over `arrayLength`', () => {
    expect(createMockDataFn<number[]>(undefined, {values: {length: 4}, mock: {arrayLength: 2}})()).toHaveLength(4);
    expect(createMockDataFn(RT.array(TF.number()), {values: {length: 4}})()).toHaveLength(4);
    expect(createMockDataFn<{a: number[]}>(undefined, {values: {a: {length: 0}}})()).toEqual({a: []});
  });

  it('`length` outside the limits of the type throws', () => {
    type Two = {tags: TF.FormattedArray<string[], {minItems: 1; maxItems: 2}>};
    const mock = createMockDataFn<Two>();
    expect(mock({values: {tags: {length: 2}}}).tags).toHaveLength(2);
    expect(() => mock({values: {tags: {length: 5}}})).toThrow(
      'Cannot mock `values.tags`: its `length` is 5, but its type takes at most 2 items.'
    );
    expect(() => mock({values: {tags: {length: 0}}})).toThrow(
      'Cannot mock `values.tags`: its `length` is 0, but its type takes at least 1 items.'
    );
  });

  it('the error names its own field when two fields share their settings', () => {
    const shared = {length: 2};
    const mock = createMockDataFn<{a: string[]; b: TF.FormattedArray<string[], {maxItems: 1}>}>();
    expect(() => mock({values: {a: shared, b: shared}})).toThrow('Cannot mock `values.b`');
  });

  it('a `length` the rules cannot reach throws, a drawn one just ends sooner', () => {
    type Unique = TF.FormattedArray<string[], {uniqueItems: true}>;
    const mock = createMockDataFn<Unique>();
    expect(() => mock({values: {items: () => 'k', length: 3}})).toThrow(
      'Cannot mock `values`: its `length` is 3, but the rules of its type gave 1 items.'
    );
    for (const seed of SEEDS) expect(mock({values: {items: () => 'k'}, mock: {seed}}).length < 2).toBe(true);
  });
});

describe('mock values beside the rules of a type', () => {
  it('a `contains` item comes from the rule, the others from `items`, which may match it too', () => {
    type HasK = TF.FormattedArray<string[], {contains: 'k'}>;
    const mock = createMockDataFn<HasK>();
    const mixed = mock({values: {items: () => 'x', length: 3}});
    expect([...mixed].sort()).toEqual(['k', 'x', 'x']);
    expect(mock({values: {items: () => 'k', length: 3}})).toEqual(['k', 'k', 'k']);
    expect(mock({values: {items: () => 'x', length: 100}})).toHaveLength(100);
  });

  it('a match stops at the maximum of the rule', () => {
    type OneK = TF.FormattedArray<string[], {contains: 'k'; maxContains: 2}>;
    const mock = createMockDataFn<OneK>();
    expect(mock({values: {items: () => 'k', length: 2}})).toEqual(['k', 'k']);
    expect(() => mock({values: {items: () => 'k', length: 3}})).toThrow(
      'Cannot mock `values`: its `length` is 3, but the rules of its type gave 2 items.'
    );
  });

  it('Sets and Maps: the rule draws its member, `values` the rest and the half the rule leaves open', () => {
    const set = createMockDataFn(RT.set(TF.string(), {contains: RT.literal('y'), minItems: 2}), {values: {items: () => 'x'}});
    expect([...(set() as Set<string>)].sort()).toEqual(['x', 'y']);
    const rule = RT.tuple({required: [RT.literal('k'), RT.unknown()]});
    const map = createMockDataFn(RT.map(TF.string(), TF.number(), {contains: rule}), {values: {values: () => 7}});
    for (const seed of SEEDS) {
      const drawn = map({mock: {seed}}) as Map<string, number>;
      expect([...drawn.values()].every((value) => value === 7)).toBe(true);
      expect(drawn.has('k')).toBe(true);
    }
  });

  it('a named member of a Set or Map stops at the maximum of the rule too', () => {
    const letters = ({random}: MockFieldContext): string => random.pick(['a', 'b', 'c', 'd']);
    const set = createMockDataFn(RT.set(TF.string(), {contains: TF.string(), maxContains: 2}), {values: {items: letters}});
    const pair = RT.tuple({required: [TF.string(), TF.number()]});
    const map = createMockDataFn(RT.map(TF.string(), TF.number(), {contains: pair, maxContains: 2}), {values: {keys: letters}});
    for (const seed of SEEDS) {
      expect((set({mock: {seed, arrayLength: 4}}) as Set<string>).size).toBe(2);
      expect((map({mock: {seed, arrayLength: 4}}) as Map<string, number>).size).toBe(2);
    }
  });

  it('`() => undefined` for the members of a list, a Map and a Set', () => {
    interface Holes {
      list: (number | undefined)[];
      map: Map<string, number | undefined>;
      set: Set<number | undefined>;
    }
    const none = (): undefined => undefined;
    const values = {list: {items: none, length: 2}, map: {keys: () => 'k', values: none}, set: {items: none}};
    const holes = createMockDataFn<Holes>()({values, mock: {arrayLength: 2}});
    expect(holes.list).toEqual([undefined, undefined]);
    expect([...holes.map]).toEqual([['k', undefined]]);
    expect([...holes.set]).toEqual([undefined]);
  });

  it('a rejected whole answer is asked again', () => {
    let calls = 0;
    const mock = createMockDataFn(RT.array(TF.number(), {minItems: 3}), {values: () => (++calls === 1 ? [1] : [1, 2, 3])});
    expect(mock()).toEqual([1, 2, 3]);
    expect(calls).toBe(2);
  });
});

describe('mock values that no type takes throw when they are read', () => {
  const create = (values: unknown) => () => createMockDataFn<User>(undefined, {values: values as never});

  it('at the factory and at the call', () => {
    expect(create({tags: {length: -1}})).toThrow('`values.tags.length` must be a whole number, 0 or more, got -1');
    expect(create({tags: {length: 1.5}})).toThrow('got 1.5');
    expect(create({age: {min: 5, max: 1}})).toThrow('Cannot mock `values.age`: its `min` 5 is above its `max` 1.');
    expect(create({age: {min: NaN}})).toThrow('`values.age.min` must be a finite number or a valid Date');
    const mock = createMockDataFn<User>();
    expect(() => mock({values: {tags: {length: -1}}})).toThrow('`values.tags.length`');
  });

  it('a part that is no function and no settings', () => {
    expect(create({name: 'Ada'})).toThrow('`values.name` must be a function or settings, got string');
    expect(create(null)).toThrow('`values` must be a function or settings, got null');
  });

  it('settings that hold themselves', () => {
    const loop: {left?: unknown} = {};
    loop.left = loop;
    expect(create(loop)).toThrow('holds itself');
    const shared = {length: 1};
    expect(create({tags: shared, other: shared})).not.toThrow();
  });
});

interface Stock {
  counts: Record<string, number>;
  named: {main: string; [key: string]: string};
  rows: {id: number; tags: Record<string, boolean>}[];
}

const stock: Stock = {counts: {a: 1}, named: {main: 'm'}, rows: []};

describe('mock values beside keys the type leaves open', () => {
  const values = {
    counts: () => ({a: 1, b: 2}),
    named: {main: () => 'first'},
    rows: {length: 2, items: {id: () => 7}},
  };

  it('a record is answered whole, a declared field beside open keys by name', () => {
    const isStock = createValidateFn<Stock>();
    for (const mock of [createMockDataFn<Stock>(undefined, {values}), createMockDataFn(stock, {values})]) {
      for (let seed = 1; seed <= 20; seed++) {
        const drawn = mock({mock: {seed}});
        expect(isStock(drawn)).toBe(true);
        expect(Object.keys(drawn.counts).join()).toBe('a,b');
        expect(drawn.named.main).toBe('first');
        expect(drawn.rows.map((row) => row.id).join()).toBe('7,7');
      }
    }
  });
});
