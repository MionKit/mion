// Critical safety gates for .github/workflows/website-deploy.yml.
import {describe, it, expect} from 'vitest';
import {readFileSync} from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const REPO_ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');
const workflow = readFileSync(path.join(REPO_ROOT, '.github/workflows/website-deploy.yml'), 'utf8');
const stepBlocks = workflow.split(/\n(?=\s+- (?:name|uses):)/);

describe('website-deploy safety gates', () => {
  it('gates every Cloudflare Pages deploy step on !inputs.dry_run', () => {
    const deploys = stepBlocks.filter((body) => /pages deploy\b/.test(body));
    expect(deploys.length).toBeGreaterThan(0);
    for (const deploy of deploys) {
      expect(deploy).toContain('!inputs.dry_run');
    }
  });

  it('keeps the main/prod ref guard active on all runs', () => {
    expect(workflow).toContain("if: github.ref_name != 'main' && github.ref_name != 'prod'");
  });

  it('limits contents: write to attach-bench-data, only on real prod deploys, without --clobber', () => {
    const attachJob = workflow.slice(workflow.indexOf('\n  attach-bench-data:'));
    expect(workflow.match(/contents: write/g)?.length).toBe(1);
    expect(attachJob).toContain('contents: write');
    expect(attachJob).toContain('persist-credentials: false');
    expect(attachJob).toContain('!inputs.dry_run');
    expect(attachJob).toContain("github.ref_name == 'prod'");
    expect(attachJob).not.toContain('--clobber');
  });
});
