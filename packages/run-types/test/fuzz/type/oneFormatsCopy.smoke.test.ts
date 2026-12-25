// The fixtures' formats and `DataOnly` must be one copy: with two, `DataOnly` does not know the rule keys and maps a
// formatted array into an object of its methods.
import {describe, it, expect} from 'vitest';
import {openClient, compileType, hasBinary} from './typeFuzzHarness.ts';
import type {GeneratedType} from '../core/typeGen.ts';

const ruledArray: GeneratedType = {decls: [], root: {kind: 'array', elem: {kind: 'number'}, structural: {maxItems: 3}}};

describe('DataOnly in a fuzz fixture', () => {
  it.skipIf(!hasBinary())('keeps a formatted array whole', async () => {
    const client = openClient();
    try {
      const {errorDiagnostics, reflectionIds} = await compileType(client, ruledArray);
      expect(errorDiagnostics).toEqual([]);
      expect(reflectionIds.type).toBeDefined();
      expect(reflectionIds.dataOnly).toBe(reflectionIds.type);
    } finally {
      await client.close();
    }
  });
});
