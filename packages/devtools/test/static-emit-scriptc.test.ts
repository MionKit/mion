// Opt in: runs only when MION_SCRIPTC_BIN names a scriptc binary. A static build of each case compiles fully static
// under scriptc, its native run answers like the same tree under Node, and each wrong layout document stops it with a
// TypeError. The guards pin the scriptc behaviors the static rules were measured against.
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
    docs: ['[-1,{"kind":"circle","r":1}]', '[-1,{"kind":"square","side":2,"at":"2020-01-01T00:00:00.000Z"}]'],
    wrongDocs: ['7'],
  },
  {
    name: 'primitives',
    source: 'export type T = string | number | Date | bigint | null;',
    docs: ['[1,"s"]', '[2,1]', '[3,"1970-01-01T00:00:00.009Z"]', '[4,"5"]', '[0,null]'],
    wrongDocs: ['{"x":1}'],
  },
  {
    name: 'mapOrSet',
    source: 'export type T = Map<string, number> | Set<string>;',
    docs: ['[0,[["a",1]]]', '[1,["x"]]'],
    wrongDocs: ['"m"'],
  },
  {
    name: 'tree',
    source: 'export interface T {value: string; children: T[]; at?: Date}',
    docs: ['{"value":"a","children":[{"value":"b","children":[],"at":"2020-01-01T00:00:00.000Z"}]}'],
    wrongDocs: ['{"value":"a","children":[{"value":2,"children":[]}]}'],
  },
];

const IMPORTS = `import {createJsonDecoderFn, createValidateFn, createJsonEncoderFn} from '@mionjs/run-types';`;

/** Decodes each document, validates, encodes and prints one line per document. **/
function validEntry(c: ScriptcCase): string {
  return `${IMPORTS}
${c.source}
const decode = createJsonDecoderFn<T>();
const isT = createValidateFn<T>();
const encode = createJsonEncoderFn<T>();
for (const doc of ${JSON.stringify(c.docs)}) {
  const value: T = decode(doc);
  console.log(String(isT(value)) + ' ' + String(encode(value)));
}
`;
}

/** Decodes one wrong document: a static build stops it with a TypeError before validate runs. **/
function wrongEntry(c: ScriptcCase, doc: string): string {
  return `${IMPORTS}
${c.source}
const decode = createJsonDecoderFn<T>();
const isT = createValidateFn<T>();
console.log(String(isT(decode(${JSON.stringify(doc)}))));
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

  it('every entry passes the keyword ban of generated code', () => {
    const entries = fs.readdirSync(path.join(project, 'dist')).map((file) => path.join(project, 'dist', file));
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

    it('S6: a value typed with an optional tuple slot is a blocker (the reason params use the fixed form)', () => {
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
