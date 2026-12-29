import {describe} from 'vitest';
import {GENERATOR_STRING, REDRAWN_STRING, GENERATOR_NESTED, SAMPLING_UNION} from './Generator.ts';
import {FROZEN_MOCKS} from '../../util/frozenMockValues.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: generators and sampling failures without await', () => {
  testGeneratedMocksNative(GENERATOR_STRING, FROZEN_MOCKS.GENERATOR_STRING);
  testGeneratedMocksNative(REDRAWN_STRING, FROZEN_MOCKS.REDRAWN_STRING);
  testGeneratedMocksNative(GENERATOR_NESTED, FROZEN_MOCKS.GENERATOR_NESTED);
  testGeneratedMocksNative(SAMPLING_UNION, FROZEN_MOCKS.SAMPLING_UNION);
});
