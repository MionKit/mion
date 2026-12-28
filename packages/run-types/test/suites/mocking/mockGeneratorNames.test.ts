// GEN comes from the Go generator table, so this pins that table to the TS built-ins.

import {describe, it, expect} from 'vitest';
import {GEN} from '@mionjs/run-types/formats';
import {MOCK_REPLACEMENT_CHARS} from '../../../src/go-generated/builtinMockGenerators.generated.ts';
import {BUILTIN_SHAPES, mockFromGenerator, registerMockGenerator} from '../../../src/mocking/generators/index.ts';
import {drawGenerated} from '../../../src/mocking/generators/mockGenerators-pure-fns.ts';
import type {ShapesDraw, ShapesOf} from '../../../src/mocking/generators/mockGenerators-pure-fns.ts';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import {getRTUtils} from '../../../src/runtypes/rtUtils.ts';
import {GENERATOR_NAMES, generatorLengths} from '../../util/generatorLengths.ts';

declare module '@mionjs/run-types/formats' {
  interface CustomMockGenerators {
    onlyHash: true;
  }
}

describe('mock generator names', () => {
  it('GEN, the Go table and the built-ins name the same generators', () => {
    expect(Object.keys(GEN).sort()).toEqual(GENERATOR_NAMES);
    for (const name of GENERATOR_NAMES) expect((GEN as Record<string, string>)[name]).toBe(name);
  });

  it('a refused char becomes one of the chars the Go table lists, and no other', () => {
    registerMockGenerator('onlyHash', () => '#');
    const only = (kept: string) => {
      const val = [...('#' + MOCK_REPLACEMENT_CHARS)].filter((char) => char !== kept).join('');
      return mockFromGenerator('onlyHash', {disallowedChars: {val, mockSamples: 'x'}}, new MockRandom(1));
    };
    for (const char of MOCK_REPLACEMENT_CHARS) expect(only(char)).toBe(char);
    expect(() => only('')).toThrow('64 values failed');
  });

  for (const name of GENERATOR_NAMES) {
    const lengths = generatorLengths(name);

    it(`${name}: draws at the shortest and longest natural length hit it`, () => {
      const random = new MockRandom(42);
      const draw = getRTUtils().getPureFn(drawGenerated) as ShapesDraw;
      const shapes = (getRTUtils().getPureFn(BUILTIN_SHAPES[name]) as ShapesOf)();
      for (const length of [lengths[0], lengths[lengths.length - 1]]) {
        for (let i = 0; i < 200; i++) expect([...draw(shapes, random, length, length)].length).toBe(length);
      }
      for (let i = 0; i < 200; i++) expect(lengths).toContain([...draw(shapes, random)].length);
    });
  }
});
