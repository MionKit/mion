import {describe, it} from 'vitest';
import {ARRAYS} from './Arrays.ts';

describe('serialization / Arrays', () => {
  for (const c of Object.values(ARRAYS)) {
    it(`mutate - mutate - ${c.title}`, () => c.mutateMutate());
    it(`mutate - clone - ${c.title}`, () => c.mutateClone());
    it(`clone - mutate - ${c.title}`, () => c.cloneMutate());
    it(`clone - clone - ${c.title}`, () => c.cloneClone());
    it(`compact - ${c.title}`, () => c.compact());
    it(`schema - json - ${c.title}`, () => c.schemaJson());
  }
});
