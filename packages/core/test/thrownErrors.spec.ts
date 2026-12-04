/* ########
 * 2026 mion
 * Author: Ma-jerez
 * License: MIT
 * The software is provided "as is", without warranty of any kind.
 * ######## */

import {describe, it, expect} from 'vitest';
import {RpcError, isMionThrownError, type ThrownError} from '../index.ts';

describe('isMionThrownError', () => {
  it('matches by the reserved type name only', () => {
    const notFound: ThrownError = new RpcError({type: 'route-not-found', publicMessage: 'Route not found'});
    const userThrown: ThrownError = new RpcError<string, unknown>({type: 'order-locked', publicMessage: 'Locked', errorData: 7});
    expect(isMionThrownError(notFound, 'route-not-found')).toBe(true);
    expect(isMionThrownError(notFound, 'validation-error')).toBe(false);
    expect(isMionThrownError(userThrown, 'unknown-error')).toBe(false);
  });
});
