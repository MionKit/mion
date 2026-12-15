// cloning / DateTime — every case run through the universal clone assert (value
// equality, non-mutation, no shared mutable refs, prototype preservation;
// pass-through / factory-throw cases flip the relevant checks). One it() per
// case, delegating to util/cloningAsserts.ts.
import {describe, it} from 'vitest';
import {DATETIME} from './DateTime.ts';

describe('cloning / DateTime', () => {
  for (const c of Object.values(DATETIME)) {
    it(`clone - ${c.title}`, () => c.run());
  }
});
