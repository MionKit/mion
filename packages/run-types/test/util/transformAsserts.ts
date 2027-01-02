// Shared assertion helper for the format-transform suite — extracted from the
// former per-function runner so the per-subgroup files can import it.

import {expect} from 'vitest';
import type {FormatTransformCase} from '../suites/format-transform/types.ts';

/** Runs each pair through the live rewrite and through parse: both must give the same value. **/
export function assertFormatTransform(c: FormatTransformCase): void {
  const transform = c.formatTransform();
  const parse = c.parse?.();
  c.getCases().forEach(({input, expected, wire}, i) => {
    if (parse) expect(parse(wire ?? input), `${c.title}: case[${i}] parse output`).toEqual(expected);
    expect(transform(input), `${c.title}: case[${i}] transform output`).toEqual(expected);
  });
}
