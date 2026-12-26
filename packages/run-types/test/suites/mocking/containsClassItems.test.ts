// A `contains` rule over class items: the mock walker matches each drawn item against the item type.

import {describe, it, expect} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

class ContainsClassItemsPoint {
  x = 0;
  y = 0;
}

const DRAWS = 20;

describe('mock: a contains rule over class items', () => {
  const cases: ReadonlyArray<[string, () => any]> = [
    [
      'a user-class array',
      () => RT.array(RT.classType(ContainsClassItemsPoint), {contains: RT.classType(ContainsClassItemsPoint), minContains: 1}),
    ],
    ['Date[]', () => RT.array(RT.classType(Date), {contains: RT.classType(Date), minContains: 1})],
    ['Set<Date>', () => RT.set(RT.classType(Date), {contains: RT.classType(Date), minContains: 1})],
    [
      'Map<string, Date>',
      () =>
        RT.map(TF.string(), RT.classType(Date), {contains: RT.tuple({required: [RT.unknown(), RT.unknown()]}), minContains: 1}),
    ],
  ];
  for (const [name, schema] of cases) {
    it(`mocks ${name} and the mock validates`, () => {
      const validate = createValidateFn(schema());
      const mock = createMockDataFn(schema());
      for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
    });
  }
});
