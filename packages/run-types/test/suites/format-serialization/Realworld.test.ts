// format-serialization / Realworld — every REALWORLD case through every JSON encoder × decoder pairing and the
// value-first schema variants, one it() per pairing (util/serializationAsserts.ts).
import {describe, it} from 'vitest';
import {REALWORLD} from './Realworld.ts';

describe('format-serialization / Realworld', () => {
  for (const c of Object.values(REALWORLD)) {
    it(`mutate - mutate - ${c.title}`, () => c.mutateMutate());
    it(`mutate - clone - ${c.title}`, () => c.mutateClone());
    it(`clone - mutate - ${c.title}`, () => c.cloneMutate());
    it(`clone - clone - ${c.title}`, () => c.cloneClone());
    it(`compact - ${c.title}`, () => c.compact());
    it(`schema - json - ${c.title}`, () => c.schemaJson());
  }
});
