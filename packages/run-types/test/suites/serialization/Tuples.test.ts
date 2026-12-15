import {describe, it} from 'vitest';
import {TUPLES} from './Tuples.ts';

describe('serialization / Tuples', () => {
  for (const c of Object.values(TUPLES)) {
    it(`mutate - mutate - ${c.title}`, () => c.mutateMutate());
    it(`mutate - clone - ${c.title}`, () => c.mutateClone());
    it(`clone - mutate - ${c.title}`, () => c.cloneMutate());
    it(`clone - clone - ${c.title}`, () => c.cloneClone());
    it(`compact - ${c.title}`, () => c.compact());
    it(`schema - json - ${c.title}`, () => c.schemaJson());
  }
});
