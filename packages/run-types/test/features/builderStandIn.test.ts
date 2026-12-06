// A builder with no injected entry returns a stand-in typed RunType: it must not claim members it cannot honor, since a
// scriptc build checks that cast member by member.
import {describe, expect, it} from 'vitest';
import {builderResult} from '../../src/runtypes/builderCore.ts';

describe('builder stand-in', () => {
  it("keeps an object builder's property names off the RunType members", () => {
    const config = {id: {type: 'number'}, child: {type: 'string'}, children: {type: 'boolean'}};
    const standIn = builderResult(undefined, config) as unknown as Record<string, unknown>;
    expect(standIn.id).toBe('');
    expect(standIn.child).toBeUndefined();
    expect(standIn.children).toBeUndefined();
    expect(standIn.carrier).toBe(config);
  });

  it('keeps the keys a composer sniffs to tell a run-type from a params bag', () => {
    const standIn = builderResult(undefined, {type: 'circular', child: {type: 'self'}}) as unknown as Record<string, unknown>;
    expect(standIn.type).toBe('circular');
    expect(standIn.child).toBeUndefined();
  });
});
