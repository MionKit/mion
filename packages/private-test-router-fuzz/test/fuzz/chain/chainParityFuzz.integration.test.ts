// Random router shapes: the build's chain.json against the running router, rules C1 to C5.
// Replay a reported failure with MION_FUZZ_SEED; widen with MION_FUZZ_ITER.
import {afterAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import {entrySeed, parseSeed} from '../../../../run-types/test/fuzz/core/fuzzPolicy.ts';
import {mixSeed, withSeededRandom} from '../../../../run-types/test/fuzz/core/seededRng.ts';
import {
  buildShape,
  compareChains,
  GEN_ROOT,
  hasBinary,
  loadShape,
  readChainFile,
  removeShape,
  type Built,
  type RouterRow,
} from '../../chain/chainParityHarness.ts';
import {drawChainShape, plantedSlots, renderChainShape} from './chainShapeGen.ts';

const register = hasBinary() ? it : it.skip;
afterAll(() => fs.rmSync(GEN_ROOT, {recursive: true, force: true}));

/** C4: every planted loose slot is listed, and nothing else. */
function looseMismatches(row: RouterRow, planted: Map<string, string[]>): string[] {
  const out: string[] = [];
  for (const [id, member] of Object.entries(row.members)) {
    if (member.internal) continue;
    const listed = member.loose.map((slot) => slot.slot).sort();
    const expected = [...(planted.get(id) ?? [])].sort();
    if (JSON.stringify(listed) !== JSON.stringify(expected)) out.push(`C4 ${id} loose: listed ${listed}, planted ${expected}`);
  }
  return out;
}

async function checkShape(index: number, base: number): Promise<{failures: string[]; plantedAny: boolean}> {
  const shape = withSeededRandom(mixSeed(base, 'chainparity', index), drawChainShape);
  const planted = plantedSlots(shape);
  const plantedAny = [...planted.values()].some((slots) => slots.length > 0);
  const failures: string[] = [];
  const builds: Built[] = [];
  try {
    const build = (suffix: string, stripped = false) => {
      const built = buildShape(renderChainShape(shape, `fuzz${index}${suffix}`, stripped));
      builds.push(built);
      return built;
    };
    const first = build('a');
    // C5: the strict reader parses the file (buildShape reads through it, so reaching here holds it)
    readChainFile(first.chainText);
    const row = first.chain.routers[0];
    // C1
    const {router, thrown} = await loadShape(first);
    if (thrown) failures.push(`the runtime refused a drawn shape: ${thrown.message}`);
    else failures.push(...compareChains(router, row, first.manifest).map((diff) => `C1 ${diff}`));
    if (!row.complete) failures.push(`C1 incomplete: ${JSON.stringify(row.unproven)}`);
    // C2
    if (build('b').chainText !== first.chainText) failures.push('C2 two builds of one shape wrote different chain.json bytes');
    // C3
    if (build('c', true).manifestText !== first.manifestText)
      failures.push('C3 manifest.json changed when private and raw members were removed');
    failures.push(...looseMismatches(row, planted));
    if (failures.length) {
      failures.unshift(`shape ${index}: replay with MION_FUZZ_SEED=0x${base.toString(16)} MION_FUZZ_ITER=${index + 1}`);
      failures.push(...Object.entries(renderChainShape(shape, 'show').files).map(([file, text]) => `--- ${file}\n${text}`));
    }
  } catch (error) {
    failures.push(
      `shape ${index} (MION_FUZZ_SEED=0x${base.toString(16)} MION_FUZZ_ITER=${index + 1}) threw: ${(error as Error).message}`
    );
  } finally {
    for (const built of builds) removeShape(built);
  }
  return {failures, plantedAny};
}

describe('chain parity fuzz (real build against the running router)', () => {
  register('random shapes keep C1 to C5', {timeout: 1_800_000}, async () => {
    const base = entrySeed('chainparity');
    const iterations = parseSeed(process.env.MION_FUZZ_ITER, 8);
    const failures: string[] = [];
    let planted = 0;
    for (let index = 0; index < iterations; index++) {
      const result = await checkShape(index, base);
      failures.push(...result.failures);
      if (result.plantedAny) planted++;
      if (failures.length) break;
    }
    expect(failures, failures.join('\n')).toEqual([]);
    // C4 must have been exercised, or it proves nothing
    expect(planted, 'no round planted a loose slot').toBeGreaterThan(0);
  });

  register('negative controls: a swapped chain fires C1, a dropped loose entry fires C4', {timeout: 300_000}, async () => {
    let seed = mixSeed(entrySeed('chainparity'), 'negative', 0);
    // draw until a shape holds a route with a middleware before it and a planted loose slot
    for (let tries = 0; ; tries++, seed++) {
      const shape = withSeededRandom(mixSeed(base, 'chainparity', index), drawChainShape);
      if (![...plantedSlots(shape).values()].some((slots) => slots.length)) continue;
      const built = buildShape(renderChainShape(shape, 'negative'));
      try {
        const row = readChainFile(built.chainText).routers[0];
        const route = Object.values(row.routes).find(
          (entry) => entry.methods[entry.routeIndex - 1] !== entry.methods[entry.routeIndex]
        );
        if (!route) continue;
        const {router} = await loadShape(built);
        expect(compareChains(router, row, built.manifest)).toEqual([]);
        [route.methods[route.routeIndex - 1], route.methods[route.routeIndex]] = [
          route.methods[route.routeIndex],
          route.methods[route.routeIndex - 1],
        ];
        expect(compareChains(router, row, built.manifest).join('\n')).toMatch(/methods/);

        const planted = plantedSlots(shape);
        expect(looseMismatches(row, planted)).toEqual([]);
        const member = Object.values(row.members).find((entry) => entry.loose.length);
        member!.loose.pop();
        expect(looseMismatches(row, planted).join('\n')).toMatch(/^C4/);
        return;
      } finally {
        removeShape(built);
      }
    }
  });
});
