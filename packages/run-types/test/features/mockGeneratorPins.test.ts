import {describe, expect, it} from 'vitest';
import {GENERATOR_PIN_CASES, GENERATOR_PINS, generatorPin} from '../util/mockGeneratorPins.ts';

describe('the seeded values of each mock generator', () => {
  for (const testCase of GENERATOR_PIN_CASES) {
    it(testCase.key, () => expect(generatorPin(testCase)).toBe(GENERATOR_PINS[testCase.key]));
  }
});
