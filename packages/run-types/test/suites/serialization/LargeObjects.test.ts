import {describe, it} from 'vitest';
import {LARGE_OBJECTS} from './LargeObjects.ts';
import type {SerializationCase} from './types.ts';
import {assertCloneCloneRoundTrip, assertSchemaJsonRoundTrip, assertCompactRoundTrip} from '../../util/serializationAsserts.ts';

describe('serialization / LargeObjects', () => {
  // One case type for the loop: scriptc cannot compile a value of the union of every case's literal type.
  const table: Readonly<Record<string, SerializationCase>> = LARGE_OBJECTS;
  for (const c of Object.values(table)) {
    it(`clone - clone - ${c.title}`, () => assertCloneCloneRoundTrip(c));
    it(`schema - json - ${c.title}`, () => assertSchemaJsonRoundTrip(c));
    it(`compact - ${c.title}`, () => assertCompactRoundTrip(c));
  }
});
