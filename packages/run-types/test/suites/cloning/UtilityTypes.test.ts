// cloning / UtilityTypes — every case run through the universal clone assert (value
// equality, non-mutation, no shared mutable refs, prototype preservation;
// pass-through / factory-throw cases flip the relevant checks). One it() per
// case, delegating to util/cloningAsserts.ts.
import {describe, it} from 'vitest';
import {UTILITY_TYPES} from './UtilityTypes.ts';
import type {CloningCase} from './types.ts';
import {assertCloneCase} from '../../util/cloningAsserts.ts';

describe('cloning / UtilityTypes', () => {
  // One case type for the loop: scriptc cannot compile a value of the union of every case's literal type.
  const table: Readonly<Record<string, CloningCase>> = UTILITY_TYPES;
  for (const c of Object.values(table)) {
    it(`clone - ${c.title}`, () => assertCloneCase(c));
  }
});
