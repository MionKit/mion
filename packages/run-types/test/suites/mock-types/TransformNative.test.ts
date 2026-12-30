import {describe} from 'vitest';
import {TRANSFORM} from './Transform.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {testMocksNative} from '../../util/mockCaseNativeAsserts.ts';

describe('mocks: own rewrites in a native build', () => {
  testMocksNative(TRANSFORM, MOCK_DIGESTS.TRANSFORM);
});
