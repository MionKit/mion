// Rounds the typed emit lane found, run again under every rule. Each is `{seed, round}`: the round picks the generator.
import {describe, expect, it} from 'vitest';
import {hasBinary} from './typeFuzzHarness.ts';
import {replayTypedEmitSeeds, type TypedEmitFinding} from './typedEmitFuzz.ts';

const PINNED: TypedEmitFinding[] = [
  // A static helper read the key in `{p0: v.p0}` as the union payload local `p0` (entry seeds 0x1, 0xdeadbeef, 0x5eed, 0x13579).
  {seed: 167444770, round: 35},
  {seed: 3093853567, round: 35},
  {seed: 3651192581, round: 83},
  {seed: 1924176965, round: 119},
  // A mixedKeys object also reported internal-kind-not-compilable (entry seed 0x1).
  {seed: 1237871733, round: 71},
];

describe('fuzz / typed emit — pinned findings', () => {
  (hasBinary() ? it : it.skip)(
    'every pinned round passes every rule',
    async () => {
      const violations = await replayTypedEmitSeeds(PINNED);
      expect(violations.map((violation) => `[${violation.oracle}] ${violation.target}: ${violation.message}`)).toEqual([]);
    },
    300_000
  );
});
