// Class-name collision warning test using Vitest spy on console.warn.

import {afterEach, describe, expect, it, vi} from 'vitest';
import {
  clearClassSerializers,
  unregisterClassSerializer,
  getClassSerializer,
  registerClassSerializer as registerDirect,
} from '../../src/runtypes/classSerializerRegistry.ts';

afterEach(() => {
  clearClassSerializers();
  vi.restoreAllMocks();
});

describe('classSerializer / generic classes — duplicate name warning', () => {
  it('two DIFFERENT classes sharing a name disable the name lane (warn once), exact ids still route', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    const DupA = class Dup {
      a = 1;
    };
    const DupB = class Dup {
      b = 2;
    };
    expect(DupA.name).toBe('Dup');
    expect(DupB.name).toBe('Dup');
    registerDirect(DupA as any, {deserialize: (data: any) => Object.assign(new DupA(), data)}, 'IdDupA' as any);
    registerDirect(DupB as any, {deserialize: (data: any) => Object.assign(new DupB(), data)}, 'IdDupB' as any);
    expect(warn).toHaveBeenCalledTimes(1);
    expect(String(warn.mock.calls[0][0])).toContain('"Dup"');

    expect(getClassSerializer('IdDupA')?.cls).toBe(DupA);
    expect(getClassSerializer('IdDupB')?.cls).toBe(DupB);
    expect(getClassSerializer('someOtherId', 'Dup')).toBeUndefined();

    unregisterClassSerializer(DupA as any);
    expect(getClassSerializer('IdDupA')).toBeUndefined();
    expect(getClassSerializer('someOtherId', 'Dup')?.cls).toBe(DupB);
  });
});
