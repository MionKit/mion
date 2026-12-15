import {describe, expect, it} from 'vitest';
import {getRunType, RunTypeKind} from '@mionjs/run-types';

type Pair = Map<string, number>;
type Fn = (a: string, b: boolean) => number;

// A bundle wires each relation by its slot; a slot past the tenth once landed in another field under scriptc.
describe('bundle relations land in their own field', () => {
  it('a Map type: two type arguments, no index (static <T>() form)', () => {
    const runType = getRunType<Pair>();
    expect(runType.index).toBeUndefined();
    expect(runType.arguments?.length).toBe(2);
  });

  it('a Map type: two type arguments, no index (reflection (val) form)', () => {
    const runType = getRunType(new Map<string, number>() as Pair);
    expect(runType.index).toBeUndefined();
    expect(runType.arguments?.length).toBe(2);
  });

  it('a function type: its parameters and its return (static <T>() form)', () => {
    const runType = getRunType<Fn>();
    expect(runType.parameters?.length).toBe(2);
    expect(runType.return?.kind).toBe(RunTypeKind.number);
    expect(runType.extendsArguments).toBeUndefined();
  });

  it('a function type: its parameters and its return (reflection (val) form)', () => {
    const fn: Fn = (a, b) => (b ? a.length : 0);
    const runType = getRunType(fn);
    expect(runType.parameters?.length).toBe(2);
    expect(runType.return?.kind).toBe(RunTypeKind.number);
    expect(runType.extendsArguments).toBeUndefined();
  });
});
