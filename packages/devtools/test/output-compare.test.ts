// The pure half of `miondevx core output-compare` (scripts/lib/output-compare.mjs).
import {afterEach, describe, expect, it} from 'vitest';
import {mkdirSync, mkdtempSync, readFileSync, readdirSync, rmSync, writeFileSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {dirname, join} from 'node:path';
import {
  MATRIX,
  QUICK,
  WEIGHTS,
  WINDOW,
  acquireLock,
  baseBinaryKey,
  binariesToPrune,
  canStart,
  compareTrees,
  compileArgs,
  floorProblem,
  generatedTsconfig,
  memoryBudget,
  mionPatchesProblem,
  programPaths,
  runPool,
  selectRows,
  tsgolintProblem,
  verdict,
  wrongUnderscores,
  // @ts-expect-error untyped .mjs
} from '../../../scripts/lib/output-compare.mjs';
// @ts-expect-error untyped .mjs
import {takeHeadPureFnIds} from '../../../scripts/lib/mion-binaries.mjs';

type Entry = {id: string; program: string; variant: string; weight: 'heavy' | 'light'; minFiles: number; warm: boolean};

const roots: string[] = [];
afterEach(() => {
  for (const root of roots.splice(0)) rmSync(root, {recursive: true, force: true});
});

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

  it('refuses a missing side, which would compare as an empty tree', () => {
    const [base, head] = trees({}, {});
    expect(() => compareTrees(base, join(head, 'gone'))).toThrow('missing result folder');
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

describe('output-compare: compile arguments', () => {
  it('turns pattern sample generation off and names the JS runtime: the two random inputs', () => {
    const args = compileArgs(
      {program: 'run-types', variant: 'ts-fixed-tuples'},
      {cwd: 'c', tsconfig: 't', genDir: 'g', jsRuntime: '/node'}
    );
    expect(args.slice(0, 11)).toEqual([
      'compile',
      '--cwd',
      'c',
      '--tsconfig',
      't',
      '--gen-dir',
      'g',
      '--pattern-sample-count',
      '0',
      '--js-runtime',
      '/node',
    ]);
    expect(args.slice(11)).toEqual(['--only-data-types=false', '--emit-mode', 'ts', '--fixed-tuples']);
  });

  it('renders a package beside its own node_modules, a Go fixture at the repo root with its own rootDir', () => {
    expect(programPaths('rpc-client')).toEqual({
      dir: 'packages/rpc-client',
      tsconfig: 'packages/rpc-client/tsconfig.json',
      configRoot: 'packages/rpc-client',
      setRootDir: false,
    });
    expect(programPaths('go-atomic')).toMatchObject({configRoot: '.', setRootDir: true});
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

describe('output-compare: base binaries', () => {
  it('refuses a base that pins another tsgolint commit', () => {
    expect(tsgolintProblem('abc1234aaa', 'abc1234aaa')).toBeNull();
    expect(tsgolintProblem('1111111aaa', '2222222bbb')).toBe(
      'base pins tsgolint 1111111, this checkout 2222222: pick a base after the bump'
    );
  });

  it('refuses a base with other mion typescript-go patches, or none', () => {
    expect(mionPatchesProblem('abc1234aaa', 'abc1234aaa')).toBeNull();
    expect(mionPatchesProblem('missing', '2222222bbb')).toBe(
      'base has other ts-go-runtypes/patches (missing, this checkout 2222222): pick a base that has these patches'
    );
  });

  it('builds the base with the pure fn ids of the head, the only ones the head run-types ships', () => {
    const ids = 'ts-go-runtypes/pkg/cachegen/purefnids/ids.generated.go';
    const [withIds, without] = trees({[ids]: 'old ids'}, {});
    takeHeadPureFnIds(withIds);
    expect(readFileSync(join(withIds, ids), 'utf8')).toBe(readFileSync(join(__dirname, '../../..', ids), 'utf8'));
    takeHeadPureFnIds(without);
    expect(readdirSync(without)).toEqual([]);
  });

  it('keeps the binary in use and the newest others, three in all', () => {
    const binaries = [
      {name: 'old', time: 1},
      {name: 'current', time: 2},
      {name: 'newest', time: 5},
      {name: 'newer', time: 4},
      {name: 'older', time: 3},
    ];
    expect(binariesToPrune(binaries, 'current', 3).sort()).toEqual(['old', 'older']);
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

describe('output-compare: pool', () => {
  const GB = 1024 ** 3;
  const rows = [
    {id: 'light-1', weight: 'light'},
    {id: 'heavy-1', weight: 'heavy'},
    {id: 'light-2', weight: 'light'},
    {id: 'heavy-2', weight: 'heavy'},
    {id: 'light-3', weight: 'light'},
  ];

  function recorder() {
    const started: string[] = [];
    let running: number[] = [];
    let peakWeight = 0;
    let peakCount = 0;
    const runOne = async (entry: {id: string; weight: 'heavy' | 'light'}) => {
      started.push(entry.id);
      running = [...running, WEIGHTS[entry.weight]];
      peakWeight = Math.max(
        peakWeight,
        running.reduce((sum, next) => sum + next, 0)
      );
      peakCount = Math.max(peakCount, running.length);
      await new Promise((resolve) => setTimeout(resolve, 5));
      running.splice(running.indexOf(WEIGHTS[entry.weight]), 1);
      return entry.id;
    };
    return {runOne, started, peaks: () => ({peakWeight, peakCount})};
  }

  it('runs every row, heavy ones first, within the budget and the cap', async () => {
    const {runOne, started, peaks} = recorder();
    const budget = memoryBudget(15 * GB);
    const results = await runPool(rows, {budget, cap: 2}, runOne);
    expect([...results.keys()].sort()).toEqual(rows.map((entry) => entry.id).sort());
    expect(started.slice(0, 1)).toEqual(['heavy-1']);
    expect(peaks().peakWeight).toBeLessThanOrEqual(budget);
    expect(peaks().peakCount).toBeLessThanOrEqual(2);
  });

  it('starts nothing new after a failure, lets running rows finish, then throws it', async () => {
    const started: string[] = [];
    const runOne = async (entry: {id: string}) => {
      started.push(entry.id);
      if (entry.id === 'heavy-1') throw new Error('killed');
      await new Promise((resolve) => setTimeout(resolve, 5));
    };
    await expect(runPool(rows, {budget: memoryBudget(15 * GB), cap: 1}, runOne)).rejects.toThrow('killed');
    expect(started).toEqual(['heavy-1']);
  });

  it('throws the failure the caller calls worse, whichever came first', async () => {
    const both = ['base', 'head'].map((id) => ({id, weight: 'light'}));
    const runOne = async ({id}: {id: string}) => {
      throw new Error(id);
    };
    const worse = (first: Error, next: Error) => (first.message === 'base' ? next : first);
    await expect(runPool(both, {budget: 100 * GB, cap: 2, worse}, runOne)).rejects.toThrow('head');
    await expect(runPool(both, {budget: 100 * GB, cap: 2}, runOne)).rejects.toThrow('base');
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

describe('output-compare: underscores', () => {
  it.each([
    ['function(_v: W_x, el0: W_date){return el0}', 2, []],
    ['function(v: W_x){return {v}}', 1, []],
    ['function(v: W_x = 1, w: any = v){return w}', 2, []],
    ['function f(_v: any): _v is T_x{return false}', 1, []],
    ['function(_v: any){return a.v + {v: 1}.v}', 1, []],
    ['function(_v: any){return function(v: any){return v}}', 2, []],
    // An item after a rest: only the error path reads the tuple, for its length.
    [
      "function(_v: W_x, el0: W_date){if (el0) return el0;throw utl.invalid('string','$['+(v.length - 1)+']')}",
      2,
      ['_v is read'],
    ],
    ['(_v: any) => _v', 1, ['_v is read']],
    ['function(v: any){return a.v}', 1, ['v is never read']],
  ])('%s', (code, count, wrong) => {
    expect(wrongUnderscores(`const f = ${code};`)).toEqual({count, wrong});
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
    expect(verdict({ran: 32, total: 32, differences: [], wrong: 3})).toMatchObject({exitCode: 1});
  });
});
