import {describe, it} from 'vitest';
import {CONTAINERS} from './Containers.ts';
import {assertFormatTransform} from '../../util/transformAsserts.ts';

describe('format-transform / Containers', () => {
  for (const c of Object.values(CONTAINERS)) {
    it(`transform — ${c.title}`, () => assertFormatTransform(c));
  }
});
