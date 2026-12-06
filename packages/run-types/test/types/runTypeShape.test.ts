// A string index signature on RunType makes a scriptc build deep-copy a node passed as `unknown`: a circular type aborts.
import {describe, expectTypeOf, it} from 'vitest';
import type {RunType} from '../../src/runtypes/types.ts';

describe('RunType shape', () => {
  it('has no string index signature', () => {
    expectTypeOf<string extends keyof RunType ? true : false>().toEqualTypeOf<false>();
  });
});
