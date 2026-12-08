// Cross-workflow safety gates for label-gated PR lanes and prebuilt image pulls.
import {describe, it, expect} from 'vitest';
import {globSync, readFileSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const read = (rel: string): string => readFileSync(path.join(REPO_ROOT, rel), 'utf8');

describe('pr-heavy label lanes', () => {
  const workflow = read('.github/workflows/pr-heavy.yml');
  const gated = [...workflow.matchAll(/contains\(fromJSON\(needs\.lanes\.outputs\.labels\), '([a-z0-9-]+)'\)/g)].map(
    (match) => match[1]
  );
  const header = workflow.slice(0, workflow.indexOf('\non:'));
  const documented = [...header.matchAll(/^#\s{3}([a-z0-9-]+)\s{2,}\S/gm)].map((match) => match[1]);

  it('documents every label it gates on, and gates on every label it documents', () => {
    expect(gated.length).toBeGreaterThan(0);
    expect(documented.sort()).toEqual([...new Set(gated)].sort());
  });
});

// The image pull signs in with the job token, which reads a package only when the job grants packages:read.
describe('every job that pulls a prebuilt image', () => {
  it('grants its token packages:read and never uses GHCR_PAT', () => {
    let checked = 0;
    for (const file of globSync('.github/workflows/*.yml', {cwd: REPO_ROOT})) {
      for (const job of read(file).split(/\n  (?=[\w-]+:\n)/)) {
        if (!job.includes('uses: ./.github/actions/pull-shared-image')) continue;
        checked += 1;
        const name = `${file}: ${job.slice(0, job.indexOf(':'))}`;
        expect(job, name).toMatch(/\n {4}permissions:\n(?: {6}.*\n)*? {6}packages: read\n/);
        expect(job, name).not.toContain('GHCR_PAT');
      }
    }
    expect(checked).toBeGreaterThan(0);
  });
});
