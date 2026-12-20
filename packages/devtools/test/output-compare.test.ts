// The pure half of `miondevx core output-compare` (scripts/lib/output-compare.mjs): the byte compare, the corpus, the
// generated tsconfig, the base binary key, the memory semaphore, the lock and the verdict.
import {afterEach, describe, expect, it} from 'vitest';
import {mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join} from 'node:path';
import {
  MATRIX,
  QUICK,
  WEIGHTS,
  WINDOW,
  acquireLock,
  baseBinaryKey,
  canStart,
  compareTrees,
  floorProblem,
  generatedTsconfig,
  memoryBudget,
  selectRows,
  verdict,
  // @ts-expect-error untyped .mjs
} from '../../../scripts/lib/output-compare.mjs';

type Entry = {id: string; program: string; variant: string; weight: 'heavy' | 'light'; minFiles: number; warm: boolean};

const roots: string[] = [];
afterEach(() => {
  for (const root of roots.splice(0)) rmSync(root, {recursive: true, force: true});
});

// Two trees from `{path: content}` maps.
function trees(base: Record<string, string | Buffer>, head: Record<string, string | Buffer>) {
  const root = mkdtempSync(join(tmpdir(), 'output-compare-'));
  roots.push(root);
  const write = (side: string, files: Record<string, string | Buffer>) => {
    mkdirSync(join(root, side), {recursive: true});
    for (const [path, content] of Object.entries(files)) {
      mkdirSync(dirname(join(root, side, path)), {recursive: true});
      writeFileSync(join(root, side, path), content);
    }
    return join(root, side);
  };
  return [write('base', base), write('head', head)] as const;
}

describe('output-compare: tree compare', () => {
  it('finds nothing in identical trees, nested folders included', () => {
    const files = {'gen/types/t/a.ts': 'export type T_a = string;\n', 'out/x.js': 'x();\n', 'exit-code': '1\n'};
    expect(compareTrees(...trees(files, files))).toEqual([]);
  });

  it('finds nothing in two empty trees', () => {
    expect(compareTrees(...trees({}, {}))).toEqual([]);
  });

  it('reports one changed byte at its line and column, with the window around it', () => {
    const base = 'line one\nif (k0.length === 9 && k0 === x) {}\n';
    const head = 'line one\nif (k0.length === 9&& k0 === x) {}\n';
    expect(compareTrees(...trees({'gen/a.js': base}, {'gen/a.js': head}))).toEqual([
      {
        path: 'gen/a.js',
        kind: 'changed',
        line: 2,
        column: 20,
        base: 'line one⏎if (k0.length === 9 && k0 === x) {}⏎',
        head: 'line one⏎if (k0.length === 9&& k0 === x) {}⏎',
      },
    ]);
  });

  it('reports a file only in base and one only in head', () => {
    expect(compareTrees(...trees({'a.js': 'a', 'b.js': 'b'}, {'b.js': 'b', 'c.js': 'c'}))).toEqual([
      {path: 'a.js', kind: 'only-base'},
      {path: 'c.js', kind: 'only-head'},
    ]);
  });

  it('shows a short window for a change deep in a long one-line file, never the whole line', () => {
    const base = 'x'.repeat(10_000);
    const head = `${'x'.repeat(5_000)}y${'x'.repeat(4_999)}`;
    const [difference] = compareTrees(...trees({'m.js': base}, {'m.js': head}));
    expect(difference).toMatchObject({line: 1, column: 5_001});
    expect(difference.head).toHaveLength(2 * WINDOW);
    expect(difference.head.indexOf('y')).toBe(WINDOW);
  });

  it('compares the exit code and the log like any other file', () => {
    const [difference, log] = compareTrees(
      ...trees({'exit-code': '1\n', 'compile.log': 'ok\n'}, {'exit-code': '0\n', 'compile.log': 'error\n'})
    );
    expect([difference.path, log.path]).toEqual(['compile.log', 'exit-code']);
  });
});

describe('output-compare: corpus', () => {
  const ids = (MATRIX as Entry[]).map((entry) => entry.id);

  it('covers every emit mode and the scriptc target on run-types', () => {
    for (const variant of ['code', 'functions', 'both', 'ts', 'scriptc']) expect(ids).toContain(`run-types/${variant}`);
  });

  it('warms exactly run-types code and ts, and rpc-client ts', () => {
    expect((MATRIX as Entry[]).filter((entry) => entry.warm).map((entry) => entry.id)).toEqual([
      'run-types/ts',
      'run-types/code',
      'rpc-client/ts',
    ]);
  });

  it('narrows to --quick or --variant, and refuses an unknown variant', () => {
    expect(selectRows(MATRIX, {}).length).toBe(MATRIX.length);
    expect(
      selectRows(MATRIX, {quick: true})
        .map((entry: Entry) => entry.id)
        .sort()
    ).toEqual([...QUICK].sort());
    expect(selectRows(MATRIX, {variants: ['go-atomic/code']}).map((entry: Entry) => entry.id)).toEqual(['go-atomic/code']);
    expect(() => selectRows(MATRIX, {variants: ['run-types/nope']})).toThrow('unknown variant run-types/nope');
  });

  it('treats an empty gen dir, an empty out dir or a count under the floor as broken', () => {
    const entry = {id: 'run-types/code', minFiles: 100};
    expect(floorProblem(entry, {genFiles: 0, outFiles: 500})).toContain('gen dir is empty');
    expect(floorProblem(entry, {genFiles: 500, outFiles: 0})).toContain('out dir is empty');
    expect(floorProblem(entry, {genFiles: 50, outFiles: 49})).toBe('run-types/code: 99 files, under its floor of 100');
    expect(floorProblem(entry, {genFiles: 50, outFiles: 50})).toBeNull();
  });
});

describe('output-compare: generated tsconfig', () => {
  it('extends the original and only adds emit settings, with no plugins block', () => {
    expect(generatedTsconfig({extendsPath: '../../tsconfig.json', outDir: './out'})).toEqual({
      extends: '../../tsconfig.json',
      compilerOptions: {noEmit: false, outDir: './out'},
    });
  });

  it('adds rootDir only when asked', () => {
    expect(generatedTsconfig({extendsPath: 'a/tsconfig.json', outDir: './out', rootDir: 'a'}).compilerOptions).toEqual({
      noEmit: false,
      outDir: './out',
      rootDir: 'a',
    });
  });
});

describe('output-compare: base binary key', () => {
  const treeIds = [
    ['ts-go-runtypes/pkg', 'tree-1'],
    ['ts-go-runtypes/go.mod', 'blob-1'],
  ];
  const identity = ['-X version=1', 'go1.26.12', 'linux/x64', 'tsgolint-1'];
  const key = baseBinaryKey({treeIds, identity});

  it('stays the same for the same inputs', () => {
    expect(baseBinaryKey({treeIds: treeIds.map((pair) => [...pair]), identity: [...identity]})).toBe(key);
  });

  it('moves when a resolver input, the tsgolint commit or the ldflags move', () => {
    expect(baseBinaryKey({treeIds: [['ts-go-runtypes/pkg', 'tree-2'], treeIds[1]], identity})).not.toBe(key);
    expect(baseBinaryKey({treeIds, identity: identity.with(3, 'tsgolint-2')})).not.toBe(key);
    expect(baseBinaryKey({treeIds, identity: identity.with(0, '-X version=2')})).not.toBe(key);
  });
});

describe('output-compare: memory semaphore', () => {
  const GB = 1024 ** 3;

  it('never goes past the memory budget or the job cap', () => {
    const budget = memoryBudget(15 * GB);
    expect(canStart({running: [WEIGHTS.heavy], weight: WEIGHTS.light, budget, cap: 4})).toBe(true);
    expect(canStart({running: [WEIGHTS.heavy], weight: WEIGHTS.heavy, budget, cap: 4})).toBe(false);
    expect(canStart({running: [WEIGHTS.light, WEIGHTS.light], weight: WEIGHTS.light, budget, cap: 4})).toBe(true);
    expect(canStart({running: [WEIGHTS.light, WEIGHTS.light], weight: WEIGHTS.light, budget, cap: 2})).toBe(false);
  });

  it('still runs a heavy run alone on a host smaller than its weight', () => {
    expect(canStart({running: [], weight: WEIGHTS.heavy, budget: memoryBudget(4 * GB), cap: 1})).toBe(true);
    expect(canStart({running: [WEIGHTS.heavy], weight: WEIGHTS.light, budget: memoryBudget(4 * GB), cap: 4})).toBe(false);
  });
});

describe('output-compare: lock', () => {
  const lockFile = () => {
    const root = mkdtempSync(join(tmpdir(), 'output-compare-lock-'));
    roots.push(root);
    return join(root, 'lock');
  };

  it('is taken when free and refused while its holder lives', () => {
    const path = lockFile();
    expect(acquireLock(path, {pid: 111, alive: () => true})).toEqual({acquired: true});
    expect(acquireLock(path, {pid: 222, alive: () => true})).toEqual({acquired: false, holder: 111});
  });

  it('is cleared and taken when its holder is gone', () => {
    const path = lockFile();
    acquireLock(path, {pid: 111, alive: () => true});
    expect(acquireLock(path, {pid: 222, alive: () => false})).toEqual({acquired: true});
    expect(JSON.parse(readFileSync(path, 'utf8')).pid).toBe(222);
  });
});

describe('output-compare: verdict', () => {
  const difference = {run: 'run-types/ts', path: 'gen/a.js', kind: 'changed'};

  it('maps SAME, partial SAME and self-check to 0, DIFFERENT to 1', () => {
    expect(verdict({ran: 32, total: 32, differences: []})).toEqual({exitCode: 0, line: 'SAME: 32 runs'});
    expect(verdict({ran: 2, total: 32, differences: []})).toEqual({exitCode: 0, line: 'SAME (partial: 2 of 32 runs)'});
    expect(verdict({ran: 32, total: 32, differences: [], selfCheck: true})).toEqual({
      exitCode: 0,
      line: 'SAME (self-check: head against head, 32 of 32 runs)',
    });
    expect(verdict({ran: 32, total: 32, differences: [difference, {...difference, path: 'gen/b.js'}]})).toEqual({
      exitCode: 1,
      line: 'DIFFERENT: 2 files in 1 of 32 runs',
    });
  });
});
