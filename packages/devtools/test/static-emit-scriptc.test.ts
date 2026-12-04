// Opt in: runs only when MION_SCRIPTC_BIN names a scriptc binary.
// The guards pin the scriptc behaviors the static rules were measured against.
import {afterAll, beforeAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {hasBinary} from './helpers/inline.ts';
import {runCli} from './helpers/cliCrash.ts';
import {staticModuleViolations} from './helpers/staticEmit.ts';

const SCRIPTC = process.env.MION_SCRIPTC_BIN ?? '';

const TSCONFIG = `{
  // strict alone: the formats entry point does not pass the strictest flags yet.
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler",
    "rootDir": "src", "outDir": "dist", "strict": true, "skipLibCheck": true,
    "allowImportingTsExtensions": true, "rewriteRelativeImportExtensions": true
  },
  "include": ["src"]
}
`;

interface ScriptcCase {
  name: string;
  /** Declares `type T`. **/
  source: string;
  /** A `T[]` array literal. **/
  valid: string;
  /** An array literal of values that are not T. **/
  invalid: string;
  /** T has untyped members: its files downgrade static-data-untyped. **/
  untyped?: boolean;
}

const CASES: ScriptcCase[] = [
  {
    name: 'object',
    source: 'export interface T {name: string; age?: number; born: Date; big: bigint; tags: string[]; at: {zip: number}}',
    valid:
      "[{name: 'a', born: new Date(0), big: 12n, tags: ['x'], at: {zip: 1}}, {name: 'b', age: 3, born: new Date(5), big: -4n, tags: [], at: {zip: 0}}]",
    invalid: "[{name: 'a', born: 5, big: 1n, tags: [], at: {zip: 1}}, 'text']",
  },
  {
    name: 'tagged',
    source: "export type T = {kind: 'circle'; r: number} | {kind: 'square'; side: number; at: Date};",
    valid: "[{kind: 'circle', r: 1}, {kind: 'square', side: 2, at: new Date(0)}]",
    invalid: "[{kind: 'tri'}, 7]",
  },
  {
    name: 'primitives',
    source: 'export type T = string | number | Date | bigint | null;',
    valid: "['s', 1, new Date(9), 5n, null]",
    invalid: '[true, {x: 1}]',
  },
  {
    name: 'mapOrSet',
    source: 'export type T = Map<string, number> | Set<string>;',
    valid: "[new Map([['a', 1]]), new Set(['x'])]",
    invalid: "['m', new Map([['a', 'b']])]",
  },
  {
    name: 'untyped',
    source: 'export interface T {name: string; born: Date; extra: any; meta?: unknown}',
    valid: "[{name: 'a', born: new Date(0), extra: 1, meta: {tags: ['x']}}, {name: 'b', born: new Date(5), extra: 'e'}]",
    invalid: "[{name: 'a', born: 5, extra: 1}]",
    untyped: true,
  },
  {
    name: 'tree',
    source: 'export interface T {value: string; children: T[]; at?: Date}',
    valid: "[{value: 'a', children: [{value: 'b', children: [], at: new Date(0)}]}]",
    invalid: "[{value: 'a', children: [{value: 2, children: []}]}]",
  },
];

/** The opt in for a case with untyped members, at the top of each of its files. **/
const DOWNGRADE = '/* @mion-downgrade-error static-data-untyped */\n';

/** Validates each value in both call shapes: one `<type shape> <value shape>` line per value, valid ones first. **/
function caseEntry(c: ScriptcCase): string {
  return `${c.untyped ? DOWNGRADE : ''}import {createValidateFn} from '@mionjs/run-types';
${c.source}
const valid: T[] = ${c.valid};
const invalid: T[] = ${c.invalid} as never;
function pick(list: readonly T[]): T {
  for (const item of list) return item;
  throw new Error('no valid sample');
}
const sample: T = pick(valid);
const isT = createValidateFn<T>();
const isTFromValue = createValidateFn(sample);
for (const value of [...valid, ...invalid]) console.log(String(isT(value)) + ' ' + String(isTFromValue(value)));
`;
}

// A stand-in for mion's route helper package: a static build lists the params slot in static-sites.json.
const ROUTER_DTS = `import type {InjectTypeFnArgs} from '@mionjs/run-types';
export interface Ctx {id: string}
export declare function route<P extends unknown[], R>(handler: (ctx: Ctx, ...params: P) => R, opts?: object,
  paramsFns?: InjectTypeFnArgs<P, 'validate'>): R;
`;
const ROUTES = `import {route, type Ctx} from '@mionjs/router';
export const save = route((_ctx: Ctx, name: string, when?: Date | bigint, ...tags: string[]): number => name.length + tags.length);
`;

/** Request params the way the static router holds them, an object keyed by position: validate, then the handler's call. **/
function paramsEntry(validate: string): string {
  return `import {__rt_${validate}} from './.mion/types/${validate}.ts';
function save(name: string, when?: Date | bigint, ...tags: string[]): string {
  return name + ' ' + String(when instanceof Date ? when.toISOString() : when) + ' ' + tags.join(',');
}
type Params = Parameters<typeof __rt_${validate}>[0];
const bodies: Params[] = [
  {'0': 'a', '2': []},
  {'0': 'b', '1': new Date(5), '2': ['x', 'y']},
  {'0': 'c', '1': 7n, '2': ['z']},
  {'0': 1, '2': []} as never,
];
for (const params of bodies) {
  const ok = __rt_${validate}(params);
  console.log(String(ok) + (ok ? ' ' + save(params[0], params[1], ...params[2]) : ''));
}
`;
}

function scriptc(args: readonly string[], cwd: string) {
  return spawnSync(SCRIPTC, args, {cwd, encoding: 'utf8'});
}

function nativeRun(project: string, file: string) {
  const bin = path.join(project, 'bin', path.basename(file, '.ts'));
  const build = scriptc(['build', file, '-o', bin], project);
  if (build.status !== 0) throw new Error(`scriptc build ${file}:\n${build.stdout}${build.stderr}`);
  return spawnSync(bin, [], {cwd: project, encoding: 'utf8'});
}

const run = SCRIPTC && hasBinary() ? describe : describe.skip;

run('emitMode static under scriptc', () => {
  let project = '';

  beforeAll(() => {
    project = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-static-scriptc-'));
    fs.mkdirSync(path.join(project, 'src'), {recursive: true});
    fs.mkdirSync(path.join(project, 'bin'));
    fs.writeFileSync(
      path.join(project, 'package.json'),
      JSON.stringify({name: '@acme/scriptc-app', private: true, type: 'module'})
    );
    fs.writeFileSync(path.join(project, 'tsconfig.json'), TSCONFIG);
    const scope = path.join(project, 'node_modules', '@mionjs');
    fs.mkdirSync(scope, {recursive: true});
    fs.symlinkSync(path.resolve(__dirname, '../../run-types'), path.join(scope, 'run-types'), 'dir');
    const router = path.join(scope, 'router');
    fs.mkdirSync(router);
    fs.writeFileSync(path.join(router, 'package.json'), JSON.stringify({name: '@mionjs/router', types: 'index.d.ts'}));
    fs.writeFileSync(path.join(router, 'index.d.ts'), ROUTER_DTS);
    fs.writeFileSync(path.join(project, 'src', 'routes.ts'), ROUTES);
    for (const c of CASES) fs.writeFileSync(path.join(project, 'src', `${c.name}.ts`), caseEntry(c));
    const genDir = path.join(project, '.mion');
    const built = runCli(
      ['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir, '--emit-mode', 'static'],
      {label: 'static-emit-scriptc'}
    );
    expect(built.status, built.report).toBe(0);
  }, 240_000);

  afterAll(() => {
    if (project) fs.rmSync(project, {recursive: true, force: true});
  });

  describe('route params', () => {
    const entry = 'params.ts';
    beforeAll(() => {
      const rows = JSON.parse(fs.readFileSync(path.join(project, '.mion', 'static-sites.json'), 'utf8')) as {
        slot: string;
        fns: Record<string, string>;
      }[];
      const validate = rows.find((row) => row.slot === 'paramsFns')?.fns.validate;
      if (!validate) throw new Error('static-sites.json lists no paramsFns validate');
      fs.writeFileSync(path.join(project, entry), paramsEntry(validate));
    });

    it('compiles fully static: coverage passes and no statement is in the dynamic tier', () => {
      const coverage = scriptc(['coverage', entry, '--tier', 'static-only', '--fail-on', 'blockers'], project);
      expect(coverage.status, coverage.stdout + coverage.stderr).toBe(0);
      expect(coverage.stdout).not.toContain('in dynamic tier');
    });

    it('the native run answers like the Node run', () => {
      const node = spawnSync(process.execPath, [path.join(project, entry)], {cwd: project, encoding: 'utf8'});
      expect(node.status, node.stderr).toBe(0);
      const native = nativeRun(project, entry);
      expect(native.status, native.stderr).toBe(0);
      expect(native.stdout).toBe(node.stdout);
      expect(native.stdout.trim().split('\n')).toEqual([
        'true a undefined ',
        'true b 1970-01-01T00:00:00.005Z x,y',
        'true c 7 z',
        'false',
      ]);
    });
  });

  it('every entry passes the keyword ban of generated code', () => {
    // the untyped case opted in to untyped code
    const entries = fs
      .readdirSync(path.join(project, 'dist'))
      .filter((file) => !file.startsWith('untyped'))
      .map((file) => path.join(project, 'dist', file));
    expect(staticModuleViolations(entries)).toEqual([]);
  });

  for (const c of CASES) {
    describe(c.name, () => {
      it('compiles fully static: coverage passes and no statement is in the dynamic tier', () => {
        const coverage = scriptc(['coverage', `dist/${c.name}.ts`, '--tier', 'static-only', '--fail-on', 'blockers'], project);
        expect(coverage.status, coverage.stdout + coverage.stderr).toBe(0);
        expect(coverage.stdout).not.toContain('in dynamic tier');
      });

      it('the native run answers like the Node run, in both call shapes', () => {
        const node = spawnSync(process.execPath, [path.join(project, 'dist', `${c.name}.ts`)], {cwd: project, encoding: 'utf8'});
        expect(node.status, node.stderr).toBe(0);
        const native = nativeRun(project, `dist/${c.name}.ts`);
        expect(native.status, native.stderr).toBe(0);
        expect(native.stdout).toBe(node.stdout);
        const lines = native.stdout.trim().split('\n');
        const passed = lines.filter((line) => line === 'true true').length;
        expect(passed).toBeGreaterThan(0);
        expect(lines.slice(passed).every((line) => line === 'false false')).toBe(true);
      });
    });
  }

  describe('guards measured against scriptc', () => {
    const probe = (name: string, source: string) => {
      fs.writeFileSync(path.join(project, `${name}.ts`), source);
      return scriptc(['coverage', `${name}.ts`, '--tier', 'static-only', '--fail-on', 'blockers'], project);
    };

    it('S6: a value typed with an optional tuple slot is a blocker (the reason params use the object form)', () => {
      const coverage = probe('s6', "const pair: [string, number?] = ['a'];\nconsole.log(pair[0]);\n");
      expect(coverage.status).not.toBe(0);
      expect(coverage.stdout).toContain('blockers');
    });

    it('S1: a reached `as never` throws a TypeError and does not abort', () => {
      fs.writeFileSync(
        path.join(project, 's1.ts'),
        "function pick(v: string | number): number {\n  return typeof v === 'number' ? v : (v as never);\n}\nconsole.log(String(pick('a')));\n"
      );
      const native = nativeRun(project, 's1.ts');
      expect(native.status).toBe(1);
      expect(native.stderr).toMatch(/^Uncaught TypeError/);
    });

    it('S5: `for in` over declared keys compiles static at this scriptc (R12 still keeps it out of static modules)', () => {
      const coverage = probe(
        's5',
        "interface A {a: string; b: string}\nconst value: A = {a: 'x', b: 'y'};\nfor (const key in value) console.log(key);\n"
      );
      expect(coverage.status).toBe(0);
      expect(coverage.stdout).not.toContain('in dynamic tier');
    });
  });
});
