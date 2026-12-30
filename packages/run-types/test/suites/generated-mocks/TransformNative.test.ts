import {describe} from 'vitest';
import {TRANSFORM} from './Transform.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testGeneratedMocksNative} from '../../util/generatedMockNativeAsserts.ts';

describe('generated mocks: own rewrites without await', () => {
  testGeneratedMocksNative(TRANSFORM, MOCK_DIGESTS.TRANSFORM);
});
