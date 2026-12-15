import {describe, it} from 'vitest';
import {LARGE_OBJECTS} from './LargeObjects.ts';

describe('serialization / LargeObjects', () => {
  for (const c of Object.values(LARGE_OBJECTS)) {
    it(`clone - clone - ${c.title}`, () => c.cloneClone());
    it(`schema - json - ${c.title}`, () => c.schemaJson());
    it(`compact - ${c.title}`, () => c.compact());
  }
});
