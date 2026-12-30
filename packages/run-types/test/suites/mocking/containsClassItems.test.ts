import {describe, it, expect} from 'vitest';
import {createValidateFn} from '@mionjs/run-types';
import {createMockDataFn} from '@mionjs/run-types/mocking';
import * as RT from '@mionjs/run-types/builders';
import * as TF from '@mionjs/run-types/formats';

class ContainsClassItemsPoint {
  x = 0;
  y = 0;
  norm() {
    return Math.hypot(this.x, this.y);
  }
}

const DRAWS = 20;

describe('mock: a contains rule over class items', () => {
  it('mocks a user-class array and the mock validates', () => {
    const schema = RT.array(RT.classType(ContainsClassItemsPoint), {
      contains: RT.classType(ContainsClassItemsPoint),
      minContains: 1,
    });
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
  it('mocks Date[] and the mock validates', () => {
    const schema = RT.array(RT.classType(Date), {contains: RT.classType(Date), minContains: 1});
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
  it('mocks Set<Date> and the mock validates', () => {
    const schema = RT.set(RT.classType(Date), {contains: RT.classType(Date), minContains: 1});
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
  it('mocks Map<string, Date> and the mock validates', () => {
    const pair = RT.tuple({required: [RT.unknown(), RT.unknown()]});
    const schema = RT.map(TF.string(), RT.classType(Date), {contains: pair, minContains: 1});
    const validate = createValidateFn(schema);
    const mock = createMockDataFn(schema);
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });

  // URL and Temporal values do not compile under scriptc: own titles, so its run leaves them out
  it('mocks URL[] and the mock validates', () => {
    const schema = () => RT.array(RT.classType(URL), {contains: RT.classType(URL), minContains: 1});
    const validate = createValidateFn(schema());
    const mock = createMockDataFn(schema());
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
  it('mocks Temporal.PlainDate[] and the mock validates', () => {
    const schema = () => RT.array(RT.classType(Temporal.PlainDate), {contains: RT.classType(Temporal.PlainDate), minContains: 1});
    const validate = createValidateFn(schema());
    const mock = createMockDataFn(schema());
    for (let i = 0; i < DRAWS; i++) expect(validate(mock())).toBe(true);
  });
});
