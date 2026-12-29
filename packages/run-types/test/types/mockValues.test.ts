// Enforced by `typecheck:test` (vitest erases types); the runtime `it` keeps the file in the suite.

import {describe, it} from 'vitest';
import {createMockDataFn, type MockTypeFn, type MockValues, type RunTypeMockOptions} from '@mionjs/run-types/mocking';
import type {InjectTypeFnArgs} from '@mionjs/run-types';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

// The calls only need to typecheck, so each sits in a function that never runs.
function typeOnly(_check: () => void): void {}

declare const flip: boolean;

interface User {
  name: string;
  age: number;
  nick?: string;
  address?: {zip: string; city?: string};
  home: {zip: string} | null;
  tags: string[];
  pair: [string, number?];
  open: [string, ...number[]];
  byKey: Map<string, {n: number}>;
  members: Set<number>;
  id: number | string;
  shape: {a: 1} | {b: 2};
  role: 'admin' | 'user';
  on: boolean;
  when: Date;
  link: URL;
  run: () => void;
  buffer: Uint8Array;
  later: Promise<string>;
  free: unknown;
  uuid: TF.UUIDv4;
  few: TF.Number<{max: 5}>;
  after: TF.Date<{min: '2020-01-01T00:00:00'}>;
  two: TF.FormattedArray<string[], {maxItems: 2}>;
  slots: TF.FormattedObject<[string, number?], {maxProperties: 2}>;
  record: Record<string, number>;
  mixed: {a: string; [key: string]: string};
  overlap: {id: string} | {id: string; name: string};
  size: Size.small;
  loose: [string?, ...number[]];
  template: Record<`id-${number}`, number>;
}

enum Size {
  small = 1,
  big = 2,
}

interface Tree {
  value: number;
  left?: Tree;
  kids: Tree[];
}

class ValuesPoint {
  x = 1;
  sum(): number {
    return this.x;
  }
}

describe('`values` are typed from the mocked type', () => {
  it('takes a function for every field, settings where the type has an inside', () => {
    typeOnly(() => {
      createMockDataFn<User>(undefined, {
        values: {
          name: ({generate}) => generate('firstName'),
          age: ({random}) => random.int(1, 5),
          nick: () => undefined,
          address: {zip: () => 'z', city: () => 'c'},
          home: {zip: () => 'z'},
          tags: {items: () => 'x', length: 2},
          pair: [() => 'a', {min: 1, max: 2}],
          open: () => ['a', 1, 2],
          byKey: {keys: () => 'k', values: {n: () => 1}},
          members: {items: () => 1},
          id: () => (flip ? 1 : 'a'),
          shape: () => ({b: 2}),
          role: () => 'admin',
          on: () => true,
          when: {min: new Date(0)},
          link: () => new URL('https://example.com'),
          free: () => 5,
          uuid: () => 'abc',
          few: () => 3,
          after: () => new Date(),
          two: {length: 1},
          slots: [() => 'x', {min: 1}],
          record: () => ({a: 1}),
          mixed: {a: () => 'x'},
          overlap: () => ({id: 'x'}),
          size: () => Size.small,
        },
      });
      createMockDataFn<User>()({values: {age: {min: 18, max: 99}, home: () => null, address: () => ({zip: 'z'})}});
      createMockDataFn<Tree>()({values: {left: {left: {value: () => 5}}, kids: {length: 1, items: {value: () => 1}}}});
      createMockDataFn<ValuesPoint>()({values: {x: () => 5}});
      createMockDataFn<string>()({values: () => 'x'});
      const labelled = RT.tuple({required: [RT.slot('first', TF.string()), RT.slot('second', TF.number())]});
      createMockDataFn(labelled, {values: [() => 'a', {min: 1}]});
      createMockDataFn(labelled, {values: [() => 'a', undefined]});
      createMockDataFn({a: 'x', n: 1}, {values: {a: () => 'y'}});
      createMockDataFn(RT.object({a: TF.string(), l: RT.array(TF.number())}), {values: {a: () => 'y', l: {length: 2}}});
    });
  });

  it('refuses a value of another type', () => {
    typeOnly(() => {
      const mock = createMockDataFn<User>();
      // @ts-expect-error a string for a number
      mock({values: {age: () => 'old'}});
      // @ts-expect-error only one branch is a number
      mock({values: {age: () => (flip ? 1 : 'old')}});
      // @ts-expect-error a required field cannot be left out
      mock({values: {name: () => undefined}});
      // @ts-expect-error not in the literal union
      mock({values: {role: () => 'boss'}});
      // @ts-expect-error a plain value is no function
      mock({values: {name: 'Ada'}});
      // @ts-expect-error the wrong type for the first slot
      mock({values: {pair: [() => 1]}});
      // @ts-expect-error at the factory too
      createMockDataFn<User>(undefined, {values: {age: () => 'old'}});
      // @ts-expect-error the value decides the type, not `values`
      createMockDataFn({a: 'x', n: 1}, {values: {a: () => 1}});
      // @ts-expect-error a schema decides it too
      createMockDataFn(RT.object({a: TF.string()}), {values: {a: () => 1}});
      // @ts-expect-error a whole answer without `b`
      createMockDataFn<{a: string; b: string}>(undefined, {values: () => ({a: 'x'})});
    });
  });

  it('refuses a name the type does not have, and a field that is no data', () => {
    typeOnly(() => {
      const mock = createMockDataFn<User>();
      // @ts-expect-error a misspelled field
      mock({values: {agee: () => 5}});
      // @ts-expect-error a misspelled nested field
      mock({values: {address: {zap: () => 'x'}}});
      // @ts-expect-error a function is no data
      mock({values: {run: () => () => {}}});
      // @ts-expect-error a buffer is no data
      mock({values: {buffer: () => new Uint8Array()}});
      // @ts-expect-error a promise is no data
      mock({values: {later: () => 'x'}});
      // @ts-expect-error a misspelled field of a value
      createMockDataFn({a: 'x', n: 1}, {values: {b: () => 'y'}});
      // @ts-expect-error a misspelled field of a schema
      createMockDataFn(RT.object({a: TF.string()}), {values: {b: () => 'y'}});
      // @ts-expect-error a method is no data
      createMockDataFn<ValuesPoint>()({values: {sum: () => () => 1}});
    });
  });

  it('takes only a whole answer for a union, a record, an open tuple, a format and a native', () => {
    typeOnly(() => {
      const mock = createMockDataFn<User>();
      // @ts-expect-error a union of objects
      mock({values: {shape: {a: () => 1}}});
      // @ts-expect-error a union of objects that share a field
      mock({values: {overlap: {id: () => 'x'}}});
      // @ts-expect-error an enum member is one value
      mock({values: {size: {min: 1}}});
      // @ts-expect-error a list takes `items`, not one function per slot
      mock({values: {tags: [() => 'a', () => 'b']}});
      // @ts-expect-error a record has no declared names
      mock({values: {record: {foo: () => 1}}});
      // @ts-expect-error an open tuple
      mock({values: {open: [() => 'a']}});
      // @ts-expect-error an open tuple that starts with an optional slot
      mock({values: {loose: {length: 1}}});
      // @ts-expect-error a key pattern is no declared name
      mock({values: {template: {'id-1': () => 1}}});
      // @ts-expect-error a number format has its own limits
      mock({values: {few: {min: 1}}});
      // @ts-expect-error so has a Date format
      mock({values: {after: {min: new Date()}}});
      // @ts-expect-error a URL is one value
      mock({values: {link: {href: () => 'x'}}});
    });
  });

  it('goes 8 levels deep, then takes only a function', () => {
    typeOnly(() => {
      const mock = createMockDataFn<Tree>();
      const eighth = {left: {left: {left: {left: {left: {left: {left: {value: () => 1}}}}}}}};
      mock({values: eighth});
      // @ts-expect-error settings on the ninth level
      mock({values: {left: {left: {left: {left: {left: {left: {left: {left: {value: () => 1}}}}}}}}}});
    });
  });

  it('goes 8 levels deep in the value and the schema form too', () => {
    typeOnly(() => {
      const value = {a: {a: {a: {a: {a: {a: {a: {a: {a: 1}}}}}}}}};
      createMockDataFn(value, {values: {a: {a: {a: {a: {a: {a: {a: {a: () => ({a: 1})}}}}}}}}});
      // @ts-expect-error settings on the ninth level
      createMockDataFn(value, {values: {a: {a: {a: {a: {a: {a: {a: {a: {a: () => 1}}}}}}}}}});
      const four = RT.object({a: RT.object({a: RT.object({a: RT.object({a: TF.number()})})})});
      const schema = RT.object({a: RT.object({a: RT.object({a: RT.object({a: four})})})});
      createMockDataFn(schema, {values: {a: {a: {a: {a: {a: {a: {a: {a: () => 1}}}}}}}}});
      // @ts-expect-error a string for a number, eight levels down
      createMockDataFn(schema, {values: {a: {a: {a: {a: {a: {a: {a: {a: () => 'x'}}}}}}}}});
    });
  });

  it('a mock of any type fits a plain function type', () => {
    typeOnly(() => {
      const user = createMockDataFn<User>();
      const plain: (options?: RunTypeMockOptions) => unknown = user;
      plain({mock: {seed: 1}});
      const list: ((options?: RunTypeMockOptions) => unknown)[] = [user, createMockDataFn<string>()];
      list[0]();
      const values: MockValues<User> = {name: () => 'Ada'};
      user({values});
    });
  });

  it('passes through a wrapper of the user', () => {
    typeOnly(() => {
      function wrap<T>(options?: RunTypeMockOptions<T>, id?: InjectTypeFnArgs<T, 'mock'>): MockTypeFn<T> {
        return createMockDataFn<T>(undefined, options, id);
      }
      wrap<User>({values: {age: () => 5}});
      // @ts-expect-error a string for a number
      wrap<User>({values: {age: () => 'old'}});
    });
  });
});
