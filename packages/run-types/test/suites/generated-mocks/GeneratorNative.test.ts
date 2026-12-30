import {describe} from 'vitest';
import {GENERATOR_STRING, REDRAWN_STRING, GENERATOR_NESTED, SAMPLING_UNION} from './Generator.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: generators and sampling failures without await', () => {
  testGeneratedMocksNative(GENERATOR_STRING, MOCK_DIGESTS.GENERATOR_STRING);
  testGeneratedMocksNative(REDRAWN_STRING, MOCK_DIGESTS.REDRAWN_STRING);
  testGeneratedMocksNative(GENERATOR_NESTED, MOCK_DIGESTS.GENERATOR_NESTED);
  testGeneratedMocksNative(SAMPLING_UNION, MOCK_DIGESTS.SAMPLING_UNION);
});
