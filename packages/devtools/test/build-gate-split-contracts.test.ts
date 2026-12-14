// build-gate.test.ts can replace mion-bin/mion, so the root `pnpm test` leaves it out and `test:build-gate` runs it
// alone: a resolver started before the swap writes cache ids the bundled client lanes then disagree with.
import {readFileSync} from 'node:fs';
import path from 'node:path';
import {describe, expect, it} from 'vitest';
import buildGateConfig from '../vitest.build-gate.config.ts';
import coreConfig from '../vitest.core.config.ts';

const REPO_ROOT = path.resolve(__dirname, '../../..');
const read = (file: string): string => readFileSync(path.join(REPO_ROOT, file), 'utf8');
const BUILD_GATE = 'test/build-gate.test.ts';

describe('build-gate.test.ts runs on its own', () => {
  it('is left out of the devtools-core project', () => {
    expect(coreConfig.test?.exclude).toContain(BUILD_GATE);
  });

  it('is the only file its own config runs', () => {
    expect(buildGateConfig.test?.include).toEqual([BUILD_GATE]);
  });

  it('keeps its config out of the root projects', () => {
    expect(read('vitest.config.ts')).not.toContain('vitest.build-gate.config.ts');
  });

  it('has a root script that builds first, then runs the config', () => {
    const {scripts} = JSON.parse(read('package.json'));
    expect(scripts['pretest:build-gate']).toBe('pnpm run check:builds');
    expect(scripts['test:build-gate']).toBe('vitest run --config packages/devtools/vitest.build-gate.config.ts');
  });

  it.each(['.github/workflows/ci.yml', '.github/workflows/release-gate.yml'])('still runs in %s', (workflow) => {
    expect(read(workflow)).toMatch(/^\s+run: .*pnpm run test:build-gate$/m);
  });
});
