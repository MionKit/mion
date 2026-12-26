import {describe, it, expect} from 'vitest';
import {expectKindRows, KIND_NAMES} from './kindRows.ts';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';

const others = (...left: RunTypeKindName[]) => KIND_NAMES.filter((name) => !left.includes(name));

describe('expectKindRows', () => {
  it('passes when every kind sits in one group with the right answer', () => {
    expect(() => expectKindRows([{kinds: KIND_NAMES, is: 1}], () => 1)).not.toThrow();
  });
  it('names a kind in no group', () => {
    expect(() => expectKindRows([{kinds: others('string'), is: 1}], () => 1)).toThrow(/string: in 0 groups/);
  });
  it('names a kind in two groups', () => {
    const groups = [
      {kinds: KIND_NAMES, is: 1},
      {kinds: ['number'] as const, is: 1},
    ];
    expect(() => expectKindRows(groups, () => 1)).toThrow(/number: in 2 groups/);
  });
  it('names a kind with a wrong answer, a missing throw and a failed check', () => {
    const groups = [
      {kinds: others('string', 'number', 'boolean'), is: 1},
      {kinds: ['string'] as const, is: 2},
      {kinds: ['number'] as const, throws: /boom/},
      {kinds: ['boolean'] as const, check: (answer: number) => answer > 5},
    ];
    expect(() => expectKindRows(groups, () => 1)).toThrow(/string: .*\n.*number: .*\n.*boolean: answer 1 fails/);
  });
});
