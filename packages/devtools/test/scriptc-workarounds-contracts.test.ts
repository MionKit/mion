// The scriptc workaround registry (ts-go-runtypes/pkg/target/scriptc_workarounds.json) against the files it names:
// a guide row, a test pin or a site that drifts from its entry fails here, so fixing a bug upstream finds them all.
import {existsSync, readFileSync} from 'node:fs';
import path from 'node:path';
import {describe, expect, it} from 'vitest';

interface Workaround {
  id: string;
  guide?: string;
  sites?: string[];
  pins?: string[];
}

const REPO_ROOT = path.resolve(__dirname, '../../..');
const read = (rel: string): string => readFileSync(path.join(REPO_ROOT, rel), 'utf8');
const REGISTRY = JSON.parse(read('ts-go-runtypes/pkg/target/scriptc_workarounds.json')) as Workaround[];
const GUIDE_PAGE = 'container/website/content/02.runtypes/02.guide/06.native-scriptc.md';
const WAITING_HEADING = '## Waiting on scriptc Fixes';

// The "Fails today" cells of the guide's waiting table.
function waitingRows(): string[] {
  const page = read(GUIDE_PAGE);
  const start = page.indexOf(WAITING_HEADING);
  const next = page.indexOf('\n## ', start + WAITING_HEADING.length);
  const section = page.slice(start, next < 0 ? undefined : next);
  return section
    .split('\n')
    .filter((line) => line.startsWith('| ') && !line.startsWith('| ---') && !line.startsWith('| Fails today'))
    .map((line) => line.slice(2, line.indexOf(' | ')));
}

describe('scriptc workaround registry', () => {
  it('every guide text is a row of the waiting table, and every row belongs to an entry', () => {
    const rows = waitingRows();
    const guides = new Set(REGISTRY.flatMap((entry) => (entry.guide ? [entry.guide] : [])));
    expect(rows.length).toBeGreaterThan(0);
    expect([...guides].filter((guide) => !rows.includes(guide))).toEqual([]);
    expect(rows.filter((row) => !guides.has(row))).toEqual([]);
  });

  it('every site exists and names its entry, or holds its key when JSON', () => {
    const broken = REGISTRY.flatMap((entry) =>
      (entry.sites ?? []).flatMap((site) => {
        const [file, key] = site.split(':');
        if (!existsSync(path.join(REPO_ROOT, file))) return [`${entry.id}: ${file} is missing`];
        if (file.endsWith('.json'))
          return key && read(file).includes(`"${key}":`) ? [] : [`${entry.id}: ${site} has no such key`];
        return read(file).includes(entry.id) ? [] : [`${entry.id}: ${site} does not name it`];
      })
    );
    expect(broken).toEqual([]);
  });

  it('every pin is a suite row that still skips something and names its entry', () => {
    const broken = REGISTRY.flatMap((entry) =>
      (entry.pins ?? []).flatMap((pin) => {
        const [file, suite] = pin.split(':');
        const rows = read(file)
          .split('\n')
          .filter((line) => line.includes(`name: '${suite}'`) && line.includes(entry.id));
        const skips = rows.some((line) => /noCompile: [1-9]|noRun: [1-9]|strictDiagnostics/.test(line));
        return skips ? [] : [`${entry.id}: ${pin} has no skipping row naming it`];
      })
    );
    expect(broken).toEqual([]);
  });
});
