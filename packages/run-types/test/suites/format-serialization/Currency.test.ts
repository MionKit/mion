// format-serialization / Currency — every CURRENCY case through every JSON encoder × decoder pairing, like
// NumberFormat: the brand must never change what goes on the wire.
import {describe, it} from 'vitest';
import {CURRENCY} from './Currency.ts';

describe('format-serialization / Currency', () => {
  for (const c of Object.values(CURRENCY)) {
    it(`mutate - mutate - ${c.title}`, () => c.mutateMutate());
    it(`mutate - clone - ${c.title}`, () => c.mutateClone());
    it(`clone - mutate - ${c.title}`, () => c.cloneMutate());
    it(`clone - clone - ${c.title}`, () => c.cloneClone());
    it(`compact - ${c.title}`, () => c.compact());
    it(`schema - json - ${c.title}`, () => c.schemaJson());
  }
});
