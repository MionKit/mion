import {getRTUtils} from '../../src/runtypes/rtUtils.ts';
import {BUILTIN_SHAPES} from '../../src/mocking/generators/index.ts';
import type {GeneratorPart, ShapesOf} from '../../src/mocking/generators/mockGenerators-pure-fns.ts';

export type GeneratorName = keyof typeof BUILTIN_SHAPES;
export const GENERATOR_NAMES = Object.keys(BUILTIN_SHAPES).sort() as GeneratorName[];

/** Every length a built-in generator can draw with no bound, ascending. Read off its lists, not off the drawing code. */
export function generatorLengths(name: GeneratorName): number[] {
  const all = new Set<number>();
  for (const {parts} of (getRTUtils().getPureFn(BUILTIN_SHAPES[name]) as ShapesOf)().shapes) {
    let sums = new Set([0]);
    for (const part of parts) {
      const lengths = new Set(partLengths(part));
      sums = new Set([...sums].flatMap((sum) => [...lengths].map((length) => sum + length)));
    }
    sums.forEach((sum) => all.add(sum));
  }
  return [...all].sort((left, right) => left - right);
}

function partLengths({text, list, digits = 0, maxDigits = digits}: GeneratorPart): number[] {
  if (list) return list.map((word) => word.length);
  if (text !== undefined) return [text.length];
  return Array.from({length: maxDigits - digits + 1}, (_, i) => digits + i);
}
