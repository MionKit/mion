import {describe} from 'vitest';
import {GENERATOR_STRING, REDRAWN_STRING, GENERATOR_NESTED, SAMPLING_UNION} from './Generator.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: generators and sampling failures in a native build', () => {
  testMocksNative(GENERATOR_STRING, MOCK_DIGESTS.GENERATOR_STRING);
  testMocksNative(REDRAWN_STRING, MOCK_DIGESTS.REDRAWN_STRING);
  testMocksNative(GENERATOR_NESTED, MOCK_DIGESTS.GENERATOR_NESTED);
  testMocksNative(SAMPLING_UNION, MOCK_DIGESTS.SAMPLING_UNION);
});
