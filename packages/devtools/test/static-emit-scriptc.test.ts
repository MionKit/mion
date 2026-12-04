// Opt in: runs only when MION_SCRIPTC_BIN names a scriptc binary. A static build of each case compiles fully static
// under scriptc, its native run answers like the same tree under Node, a valid document takes scriptc's fast JSON parse
// (checked with gdb when it is installed; a downgraded untyped case the slow one), and each wrong layout document stops
// it with a TypeError. The guards pin
// the scriptc behaviors the static rules were measured against.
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
  /** JSON documents of T's wire layout. **/
  docs: readonly string[];
  /** JSON documents that are not T's wire layout. **/
  wrongDocs: readonly string[];
  /** T has untyped members: its files downgrade static-data-untyped, and scriptc parses its documents untyped. **/
  untyped?: boolean;
  /** A value of T: each document is decoded a second time by `createJsonDecoderFn(sample)`, the value call shape. **/
  sample?: string;
}

const CASES: ScriptcCase[] = [
  {
    name: 'object',
    source: 'export interface T {name: string; age?: number; born: Date; big: bigint; tags: string[]; at: {zip: number}}',
    docs: [
      '{"name":"a","born":"2020-01-01T00:00:00.000Z","big":"12","tags":["x"],"at":{"zip":1}}',
      '{"name":"b","age":3,"born":"1970-01-01T00:00:00.005Z","big":"-4","tags":[],"at":{"zip":0}}',
    ],
    wrongDocs: ['{"name":"a","born":5,"big":"1","tags":[],"at":{"zip":1}}', '"text"'],
  },
  {
    name: 'tagged',
    source: "export type T = {kind: 'circle'; r: number} | {kind: 'square'; side: number; at: Date};",
    docs: ['{"i":"-1","v":{"kind":"circle","r":1}}', '{"i":"-1","v":{"kind":"square","side":2,"at":"2020-01-01T00:00:00.000Z"}}'],
    wrongDocs: ['7'],
  },
  {
    name: 'primitives',
    source: 'export type T = string | number | Date | bigint | null;',
    docs: [
      '{"i":"1","v":"s"}',
      '{"i":"2","v":1}',
      '{"i":"3","v":"1970-01-01T00:00:00.009Z"}',
      '{"i":"4","v":"5"}',
      '{"i":"0","v":null}',
    ],
    wrongDocs: ['{"x":1}'],
  },
  {
    name: 'mapOrSet',
    source: 'export type T = Map<string, number> | Set<string>;',
    docs: ['{"i":"0","v":[{"k":"a","v":1}]}', '{"i":"1","v":["x"]}'],
    wrongDocs: ['"m"', '[0,[["a",1]]]'],
  },
  {
    name: 'map',
    source: 'export type T = Map<bigint, Date>;',
    docs: ['[{"k":"1","v":"2024-01-01T00:00:00.000Z"},{"k":"-2","v":"2024-01-02T00:00:00.000Z"}]', '[]'],
    wrongDocs: ['[["1","2024-01-01T00:00:00.000Z"]]'],
  },
  {
    name: 'untyped',
    source: 'export interface T {name: string; born: Date; extra: any; meta?: unknown}',
    docs: [
      '{"name":"a","born":"2020-01-01T00:00:00.000Z","extra":1,"meta":{"tags":["x"],"at":{"zone":"eu"}}}',
      '{"name":"b","born":"1970-01-01T00:00:00.005Z","extra":"e"}',
    ],
    // a wrong typed member reaches the restore's `as never`, which throws on either parse
    wrongDocs: ['{"name":"a","born":5,"extra":1}'],
    untyped: true,
    sample: "{name: 'a', born: new Date(0), extra: 1}",
  },
  {
    name: 'tree',
    source: 'export interface T {value: string; children: T[]; at?: Date}',
    docs: ['{"value":"a","children":[{"value":"b","children":[],"at":"2020-01-01T00:00:00.000Z"}]}'],
    wrongDocs: ['{"value":"a","children":[{"value":2,"children":[]}]}'],
  },
];

/** The opt in for a case with untyped members, at the top of each of its files. **/
const DOWNGRADE = '/* @mion-downgrade-error static-data-untyped */\n';

const IMPORTS = `import {createJsonDecoderFn, createValidateFn, createJsonEncoderFn} from '@mionjs/run-types';`;

/** Decodes each document, validates, encodes and prints one line per document. **/
function validEntry(c: ScriptcCase): string {
  return `${c.untyped ? DOWNGRADE : ''}${IMPORTS}
${c.source}
const decode = createJsonDecoderFn<T>();
const isT = createValidateFn<T>();
const encode = createJsonEncoderFn<T>();
${c.sample ? `const sample: T = ${c.sample};\nconst decodeValue = createJsonDecoderFn(sample);\n` : ''}for (const doc of ${JSON.stringify(c.docs)}) {
  const value: T = decode(doc);
  console.log(String(isT(value)) + ' ' + String(encode(value))${c.sample ? " + ' ' + String(encode(decodeValue(doc)))" : ''});
}
`;
}

/** Decodes one wrong document: a static build stops it with a TypeError before validate runs. **/
function wrongEntry(c: ScriptcCase, doc: string): string {
  return `${c.untyped ? DOWNGRADE : ''}${IMPORTS}
${c.source}
const decode = createJsonDecoderFn<T>();
const isT = createValidateFn<T>();
console.log(String(isT(decode(${JSON.stringify(doc)}))));
`;
}

// A stand-in for mion's route helper package: a static build lists the params slot in static-sites.json.
const ROUTER_DTS = `import type {InjectTypeFnArgs} from '@mionjs/run-types';
export interface Ctx {id: string}
export declare function route<P extends unknown[], R>(handler: (ctx: Ctx, ...params: P) => R, opts?: object,
  paramsFns?: InjectTypeFnArgs<P, 'validate', 'jsonEncoder', 'jsonDecoder'>): R;
`;
const ROUTES = `import {route, type Ctx} from '@mionjs/router';
export const save = route((_ctx: Ctx, name: string, when?: Date | bigint, ...tags: string[]): number => name.length + tags.length);
`;

/** A request body's params read the way the static router reads them: decode, validate, then the handler's call. **/
function paramsEntry(fns: Record<string, string>): string {
  const imports = ['validate', 'jsonEncoder', 'jsonDecoder']
    .map((family) => `import {__rt_${fns[family]}} from './.mion/types/${fns[family]}.ts';`)
    .join('\n');
  return `${imports}
function save(name: string, when?: Date | bigint, ...tags: string[]): string {
  return name + ' ' + String(when instanceof Date ? when.toISOString() : when) + ' ' + tags.join(',');
}
const bodies: string[] = [
  __rt_${fns.jsonEncoder}({'0': 'a', '2': []}),
  __rt_${fns.jsonEncoder}({'0': 'b', '1': new Date(5), '2': ['x', 'y']}),
  __rt_${fns.jsonEncoder}({'0': 'c', '1': 7n, '2': ['z']}),
  '{"0":"d"}',
  '{"0":"e","3":1}',
];
for (const body of bodies) {
  const params = __rt_${fns.jsonDecoder}(body);
  const ok = __rt_${fns.validate}(params);
  console.log(body + ' ' + String(ok) + (ok ? ' ' + save(params[0], params[1], ...params[2]) : ''));
}
`;
}

// Typed stand-in for mion's error class: scriptc compiles only typed code, Node strips types only outside node_modules.
// `errorData?: ErrData`: scriptc 0.4.17 refuses core's conditional type.
const CORE_TS = `export interface RpcErrorWithPublic<ErrType extends string, ErrData = undefined> {type: ErrType; publicMessage: string; id?: string; statusCode?: number; errorData?: ErrData}
export class RpcError<ErrType extends string, ErrData = undefined> {
  readonly 'mion@isΣrrθr': true = true;
  readonly type: ErrType;
  readonly publicMessage: string;
  readonly id?: string;
  readonly statusCode?: number;
  readonly errorData?: ErrData;
  constructor(params: RpcErrorWithPublic<ErrType, ErrData>) {
    this.type = params.type;
    this.publicMessage = params.publicMessage;
    this.id = params.id;
    this.statusCode = params.statusCode;
    this.errorData = params.errorData;
  }
}
export type AnyRpcError = RpcError<string, unknown>;
`;

const SLOT_ENTRY = `import {createJsonEncoderFn} from '@mionjs/run-types';
import {RpcError, type AnyRpcError} from '@mionjs/core';
const encode = createJsonEncoderFn<Record<string, AnyRpcError>>();
const slot: Record<string, AnyRpcError> = {
  'orders/save': new RpcError<string, unknown>({
    type: 'order-locked', publicMessage: 'Locked', statusCode: 409, errorData: {orderId: 7, tags: ['a', 'b'], at: {zone: 'eu'}},
  }),
  'users/find': new RpcError<string, unknown>({type: 'lookup-failed', publicMessage: 'Failed', id: 'e1', errorData: 'db timeout'}),
  'mion@platformError': new RpcError<string, unknown>({type: 'route-not-found', publicMessage: 'Route not found', statusCode: 404}),
};
const encodeFromValue = createJsonEncoderFn(slot);
console.log(encode(slot));
console.log(encodeFromValue(slot));
`;

/** Which JSON parse each `JSON.parse` of a native run took: FAST is scriptc's typed parse, SLOW its untyped fallback. **/
function parseRoutes(project: string, file: string, args: readonly string[] = []): string[] {
  const bin = path.join(project, 'bin', path.basename(file, '.ts'));
  const script = path.join(project, 'bin', 'trace.gdb');
  fs.writeFileSync(
    script,
    [
      'set pagination off',
      'break scr_json_parse',
      'commands',
      'silent',
      'printf "SLOW\\n"',
      'continue',
      'end',
      'break scr_json_parse_schema',
      'commands',
      'silent',
      'printf "FAST\\n"',
      'continue',
      'end',
      'run',
    ].join('\n')
  );
  const traced = spawnSync('gdb', ['-batch', '-x', script, '--args', bin, ...args], {cwd: project, encoding: 'utf8'});
  return traced.stdout.split('\n').filter((line) => line === 'FAST' || line === 'SLOW');
}

const HAS_GDB = spawnSync('gdb', ['--version']).status === 0;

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
    const core = path.join(project, 'core');
    fs.mkdirSync(core);
    fs.symlinkSync(core, path.join(scope, 'core'), 'dir');
    fs.writeFileSync(
      path.join(core, 'package.json'),
      JSON.stringify({name: '@mionjs/core', type: 'module', exports: './index.ts', types: 'index.ts'})
    );
    fs.writeFileSync(path.join(core, 'index.ts'), CORE_TS);
    fs.writeFileSync(path.join(project, 'src', 'slot.ts'), SLOT_ENTRY);
    for (const c of CASES) {
      fs.writeFileSync(path.join(project, 'src', `${c.name}.ts`), validEntry(c));
      c.wrongDocs.forEach((doc, index) => {
        fs.writeFileSync(path.join(project, 'src', `${c.name}_wrong${index}.ts`), wrongEntry(c, doc));
      });
    }
    const genDir = path.join(project, '.mion');
    const built = runCli(
      ['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir, '--emit-mode', 'static'],
      {
        label: 'static-emit-scriptc',
      }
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
      const params = rows.find((row) => row.slot === 'paramsFns');
      if (!params) throw new Error('static-sites.json lists no paramsFns site');
      fs.writeFileSync(path.join(project, entry), paramsEntry(params.fns));
    });

    it('compiles fully static: coverage passes and no statement is in the dynamic tier', () => {
      const coverage = scriptc(['coverage', entry, '--tier', 'static-only', '--fail-on', 'blockers'], project);
      expect(coverage.status, coverage.stdout + coverage.stderr).toBe(0);
      expect(coverage.stdout).not.toContain('in dynamic tier');
      expect(coverage.stdout).toContain('checked conversion');
    });

    it('the native run answers like the Node run, every body valid, a key past the last param ignored', () => {
      const node = spawnSync(process.execPath, [path.join(project, entry)], {cwd: project, encoding: 'utf8'});
      expect(node.status, node.stderr).toBe(0);
      const native = nativeRun(project, entry);
      expect(native.status, native.stderr).toBe(0);
      expect(native.stdout).toBe(node.stdout);
      expect(native.stdout).toContain('{"0":"b","1":{"i":"');
      expect(native.stdout).not.toMatch(/ false/);
      expect(native.stdout).toContain('{"0":"e","3":1} true e undefined ');
    });

    it.runIf(HAS_GDB)('a valid body takes the fast parse, never the untyped fallback', () => {
      expect(parseRoutes(project, entry)).toEqual(['FAST', 'FAST', 'FAST', 'FAST', 'FAST']);
    });
  });

  describe('thrown errors slot', () => {
    it('compiles fully static: coverage passes and no statement is in the dynamic tier', () => {
      const coverage = scriptc(['coverage', 'dist/slot.ts', '--tier', 'static-only', '--fail-on', 'blockers'], project);
      expect(coverage.status, coverage.stdout + coverage.stderr).toBe(0);
      expect(coverage.stdout).not.toContain('in dynamic tier');
    });

    it("the native run sends each thrown error's errorData like the Node run", () => {
      const node = spawnSync(process.execPath, [path.join(project, 'dist', 'slot.ts')], {cwd: project, encoding: 'utf8'});
      expect(node.status, node.stderr).toBe(0);
      const native = nativeRun(project, 'dist/slot.ts');
      expect(native.status, native.stderr).toBe(0);
      // values, not bytes, vs Node: scriptc 0.4.17 can write errorData (typed `unknown`) before id and statusCode
      const [fromType, fromValue] = native.stdout.trim().split('\n');
      expect(fromValue).toBe(fromType);
      expect(JSON.parse(fromType)).toEqual(JSON.parse(node.stdout.split('\n')[0]));
      expect(JSON.parse(fromType)).toEqual({
        'orders/save': {
          'mion@isΣrrθr': true,
          type: 'order-locked',
          publicMessage: 'Locked',
          statusCode: 409,
          errorData: {orderId: 7, tags: ['a', 'b'], at: {zone: 'eu'}},
        },
        'users/find': {'mion@isΣrrθr': true, type: 'lookup-failed', publicMessage: 'Failed', id: 'e1', errorData: 'db timeout'},
        'mion@platformError': {'mion@isΣrrθr': true, type: 'route-not-found', publicMessage: 'Route not found', statusCode: 404},
      });
    });
  });

  it('every entry passes the keyword ban of generated code', () => {
    // slot.ts builds thrown errors, whose data is untyped by design; the untyped case opted in to untyped code
    const entries = fs
      .readdirSync(path.join(project, 'dist'))
      .filter((file) => file !== 'slot.ts' && !file.startsWith('untyped'))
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

      it('the native run answers like the Node run', () => {
        const node = spawnSync(process.execPath, [path.join(project, 'dist', `${c.name}.ts`)], {cwd: project, encoding: 'utf8'});
        expect(node.status, node.stderr).toBe(0);
        const native = nativeRun(project, `dist/${c.name}.ts`);
        expect(native.status, native.stderr).toBe(0);
        expect(native.stdout).toBe(node.stdout);
        expect(native.stdout.trim().split('\n')).toHaveLength(c.docs.length);
        expect(native.stdout).not.toMatch(/^false /m);
      });

      // after the native run, which builds the binary gdb runs
      // an untyped member sends the whole document down the untyped parse
      it.runIf(HAS_GDB)(`each valid document takes the ${c.untyped ? 'slow' : 'fast'} parse`, () => {
        const route = c.untyped ? 'SLOW' : 'FAST';
        expect(parseRoutes(project, `dist/${c.name}.ts`)).toEqual(c.docs.flatMap(() => (c.sample ? [route, route] : [route])));
      });

      it('each wrong layout document stops with a TypeError', () => {
        c.wrongDocs.forEach((_doc, index) => {
          const native = nativeRun(project, `dist/${c.name}_wrong${index}.ts`);
          expect(native.status, native.stdout).not.toBe(0);
          expect(native.stderr).toMatch(/TypeError/);
        });
      });
    });
  }

  describe('guards measured against scriptc', () => {
    const probe = (name: string, source: string) => {
      fs.writeFileSync(path.join(project, `${name}.ts`), source);
      return scriptc(['coverage', `${name}.ts`, '--tier', 'static-only', '--fail-on', 'blockers'], project);
    };

    const fastParses = (name: string, type: string) => {
      fs.writeFileSync(
        path.join(project, `${name}.ts`),
        `type P = ${type};\nconsole.log(JSON.stringify(JSON.parse(process.argv[2] ?? '{}') as P));\n`
      );
      const built = scriptc(['build', `${name}.ts`, '--emit', 'llvm', '-o', `bin/${name}.ll`], project);
      expect(built.status, built.stdout + built.stderr).toBe(0);
      return fs.readFileSync(path.join(project, 'bin', `${name}.ll`), 'utf8').includes('call ptr @scr_json_parse_schema(');
    };

    it('the fast parse takes records and string discriminants, never a tuple or a number discriminant', () => {
      expect(fastParses('fp1', "{'0': string; '1'?: number; '2'?: string[]}")).toBe(true);
      expect(fastParses('fp2', "{i: '0'; v: string} | {i: '-1'; v: {a: number}}")).toBe(true);
      expect(fastParses('fp3', '{i: string; v: string | {a: number}}')).toBe(true);
      expect(fastParses('fp4', '{[key: string]: never}')).toBe(true);
      expect(fastParses('fp5', '{i: 0; v: string} | {i: -1; v: {a: number}}')).toBe(false);
      expect(fastParses('fp6', '[string, number]')).toBe(false);
    });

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
