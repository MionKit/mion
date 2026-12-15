// cloning / Iterables — every case run through the universal clone assert (value
// equality, non-mutation, no shared mutable refs, prototype preservation;
// pass-through / factory-throw cases flip the relevant checks). One it() per
// case, delegating to util/cloningAsserts.ts.
import {describe, it} from 'vitest';
import {ITERABLES} from './Iterables.ts';

describe('cloning / Iterables', () => {
  for (const c of Object.values(ITERABLES)) {
    it(`clone - ${c.title}`, () => c.run());
  }
});
