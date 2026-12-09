// Enforced by `typecheck:test` (vitest erases types); the runtime `it` keeps the file in the suite.
// A plain mock returns `DataOnly<T>`, stripping non-data members and keeping data fields.

import {describe, it, expectTypeOf} from 'vitest';
import type {MockTypeFn} from '@mionjs/run-types/mocking';

class User {
  id = 1;
  name = '';
  greet(): string {
    return this.name;
  }
}

describe('MockTypeFn return type', () => {
  it('strips function and RegExp members from objects and nested objects', () => {
    interface WithNonData {
      name: string;
      cb: () => void;
      pattern: RegExp;
      nested: {
        ok: number;
        onDone?: () => void;
        re: RegExp;
      };
    }
    expectTypeOf<ReturnType<MockTypeFn<WithNonData>>>().toEqualTypeOf<{
      name: string;
      nested: {ok: number};
    }>();
  });

  it('projects non-data roots, array items, tuples, and unions through DataOnly', () => {
    expectTypeOf<ReturnType<MockTypeFn<RegExp>>>().toEqualTypeOf<never>();
    expectTypeOf<ReturnType<MockTypeFn<() => void>>>().toEqualTypeOf<never>();
    expectTypeOf<ReturnType<MockTypeFn<RegExp[]>>>().toEqualTypeOf<never[]>();
    expectTypeOf<ReturnType<MockTypeFn<[string, () => void]>>>().toEqualTypeOf<[string, never]>();
    expectTypeOf<ReturnType<MockTypeFn<string | RegExp>>>().toEqualTypeOf<string>();
  });

  it('keeps Date, Map, Set, and class data fields', () => {
    expectTypeOf<ReturnType<MockTypeFn<Date>>>().toEqualTypeOf<Date>();
    expectTypeOf<ReturnType<MockTypeFn<Map<string, {v: number; fn: () => void}>>>>().toEqualTypeOf<Map<string, {v: number}>>();
    expectTypeOf<ReturnType<MockTypeFn<Set<{id: string; re: RegExp}>>>>().toEqualTypeOf<Set<{id: string}>>();
    expectTypeOf<ReturnType<MockTypeFn<User>>>().toEqualTypeOf<{id: number; name: string}>();
  });
});
