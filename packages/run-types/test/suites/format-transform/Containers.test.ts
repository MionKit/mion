// format-transform / Containers — every CONTAINERS case run through the format transform, delegating to its shared
// helper in util/transformAsserts.ts.
import {describe, it} from 'vitest';
import {CONTAINERS} from './Containers.ts';
import {assertFormatTransform} from '../../util/transformAsserts.ts';

describe('format-transform / Containers', () => {
  for (const c of Object.values(CONTAINERS)) {
    it(`transform — ${c.title}`, () => assertFormatTransform(c));
  }
});
