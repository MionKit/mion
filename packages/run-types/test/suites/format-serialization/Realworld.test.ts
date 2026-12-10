// format-serialization / Realworld — every REALWORLD case through every JSON encoder × decoder pairing and the
// value-first schema variants, one it() per pairing (util/serializationAsserts.ts).
import {describe, it} from 'vitest';
import {REALWORLD} from './Realworld.ts';
import type {SerializationCase} from './types.ts';
import {
  assertMutateMutateRoundTrip,
  assertMutateCloneRoundTrip,
  assertCloneMutateRoundTrip,
  assertCloneCloneRoundTrip,
  assertCompactRoundTrip,
  assertSchemaJsonRoundTrip,
} from '../../util/serializationAsserts.ts';

describe('format-serialization / Realworld', () => {
  for (const c of Object.values(REALWORLD) as SerializationCase[]) {
    it(`mutate - mutate - ${c.title}`, () => assertMutateMutateRoundTrip(c));
    it(`mutate - clone - ${c.title}`, () => assertMutateCloneRoundTrip(c));
    it(`clone - mutate - ${c.title}`, () => assertCloneMutateRoundTrip(c));
    it(`clone - clone - ${c.title}`, () => assertCloneCloneRoundTrip(c));
    it(`compact - ${c.title}`, () => assertCompactRoundTrip(c));
    it(`schema - json - ${c.title}`, () => assertSchemaJsonRoundTrip(c));
  }
});
