import {describe, expect, it} from 'vitest';
// The runtime entry goes first: imported after the package entry it closes a circular import scriptc rejects (SC1016).
import {registerClassSerializer} from '@mionjs/run-types/runtime';
import {createMockDataFn} from '@mionjs/run-types/mocking';

export class StrictMockBare {
  x = 0;
  note?: string = 'from the class';
}

registerClassSerializer(StrictMockBare);

let builds = 0;
export class StrictMockBuilt {
  x: number;
  made = 'by the constructor';
  constructor(x: number) {
    this.x = x;
    this.count();
  }
  count(): void {
    builds++;
  }
}

registerClassSerializer<StrictMockBuilt>(StrictMockBuilt, {
  deserialize: (data) => new StrictMockBuilt(data.x + 1000000),
});

// Own strict suite, like scriptcStrictClassRebuild. The binary copies the instance into the data-only return value.
describe('scriptc strict mock of a registered class', () => {
  it('without a handler: the drawn values, and the class default for an absent optional', () => {
    const made = createMockDataFn<StrictMockBare>()({mock: {seed: 3, optionalProbability: 0}});
    expect(typeof made.x).toBe('number');
    expect(made.note).toBe('from the class');
  });

  it('with a deserialize: it, the constructor and its method run, and the drawn values win over what it changes', () => {
    const before = builds;
    const made = createMockDataFn<StrictMockBuilt>()({mock: {seed: 3}});
    expect(builds).toBe(before + 1);
    expect(made.x).toBeLessThan(1000000);
  });
});
