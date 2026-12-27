// Which mock answers `createMockDataFn<T>()` in the type fuzz fixture, over fixed shapes so it does not depend on the draw.

import {describe, expect, it} from 'vitest';
import {runIfBinary} from '../../../../devtools/test/helpers/inline.ts';
import {compileType, openClient} from './typeFuzzHarness.ts';
import type {GeneratedType, TypeShape} from '../core/typeGen.ts';

const root = (shape: TypeShape): GeneratedType => ({decls: [], root: shape});

const GENERATED: Record<string, GeneratedType> = {
  string: root({kind: 'string'}),
  literal: root({kind: 'literal', value: 'on'}),
  enum: {
    decls: [
      {
        kind: 'enum',
        name: 'Level',
        members: [
          {name: 'Low', value: 1},
          {name: 'High', value: 'high'},
        ],
      },
    ],
    root: {kind: 'ref', name: 'Level'},
  },
};

const WALKED: Record<string, GeneratedType> = {
  'string[]': root({kind: 'array', elem: {kind: 'string'}}),
  'a formatted string': root({kind: 'format', name: 'maxLen8'}),
};

describe('the mock of the type fuzz fixture', () => {
  runIfBinary(it)(
    'runs the generated function for the kinds that have one, else the walker',
    async () => {
      const client = openClient();
      try {
        for (const [title, gen] of Object.entries(GENERATED)) {
          const {wired, generatedMock} = await compileType(client, gen);
          wired.mock!();
          wired.mockFull!();
          expect(generatedMock, title).toEqual({runs: 2});
        }
        for (const [title, gen] of Object.entries(WALKED)) {
          const {wired, generatedMock} = await compileType(client, gen);
          expect(wired.mock!(), title).toBeDefined();
          expect(generatedMock, title).toBeUndefined();
        }
      } finally {
        client.close();
      }
    },
    60_000
  );
});
