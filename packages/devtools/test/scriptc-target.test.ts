// Target 'scriptc' preset: option guards, resolver arg forwarding, and `mion compile --target scriptc` end-to-end checks.
import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {assertValidTargetOptions} from '../src/core/option-guards.ts';
import {buildResolverArgs} from '../src/core/resolver-client.ts';
import {toRunTypesOptions} from '../src/options.ts';
import {hasBinary} from './helpers/inline.ts';
import {runCli} from './helpers/cliCrash.ts';
import {strictestTypeCheck} from './helpers/typedEmit.ts';

const register = hasBinary() ? it : it.skip;

const BASE_TSCONFIG = `{
  "compilerOptions": {
    "target": "ES2022", "module": "ESNext", "moduleResolution": "Bundler", "lib": ["ES2023"], "types": [],
    "rootDir": "src", "outDir": "dist", "strict": true, "skipLibCheck": true,
    "allowImportingTsExtensions": true, "rewriteRelativeImportExtensions": true
  },
  "include": ["src"]
}
`;

function writeScriptcProject(base: string, mainSource: string, tsconfig = BASE_TSCONFIG): string {
  const project = path.join(base, 'app');
  fs.mkdirSync(path.join(project, 'src'), {recursive: true});
  fs.writeFileSync(
    path.join(project, 'package.json'),
    JSON.stringify({name: '@acme/scriptc-app', private: true, type: 'module'})
  );
  fs.writeFileSync(path.join(project, 'tsconfig.json'), tsconfig);
  const scope = path.join(project, 'node_modules', '@mionjs');
  fs.mkdirSync(scope, {recursive: true});
  fs.symlinkSync(path.resolve(__dirname, '../../run-types'), path.join(scope, 'run-types'), 'dir');
  fs.writeFileSync(path.join(project, 'src', 'main.ts'), mainSource);
  return project;
}

describe('@mionjs/devtools / target scriptc options', () => {
  it('forwards --target when set and omits it when unset', () => {
    const withTarget = buildResolverArgs('/proj', '', {target: 'scriptc'});
    expect(withTarget).toContain('--target');
    expect(withTarget[withTarget.indexOf('--target') + 1]).toBe('scriptc');

    const withoutTarget = buildResolverArgs('/proj', '', {});
    expect(withoutTarget).not.toContain('--target');
  });

  it('rejects unknown targets and conflicting emitMode / fixedTuples', () => {
    expect(() => assertValidTargetOptions('scriptc', undefined, undefined)).not.toThrow();
    expect(() => assertValidTargetOptions('scriptc', 'ts', true)).not.toThrow();
    expect(() => assertValidTargetOptions('js', 'code', false)).not.toThrow();
    expect(() => assertValidTargetOptions('wasm', undefined, undefined)).toThrow(/unknown target "wasm"/);
    expect(() => assertValidTargetOptions('scriptc', 'code', undefined)).toThrow(/requires emitMode 'ts'/);
    expect(() => assertValidTargetOptions('scriptc', undefined, false)).toThrow(/requires fixedTuples/);
  });

  it('validates and forwards target through toRunTypesOptions', () => {
    expect(toRunTypesOptions({runTypes: {target: 'scriptc'}}).target).toBe('scriptc');
    expect(() => toRunTypesOptions({runTypes: {target: 'scriptc', emitMode: 'both'}})).toThrow(/requires emitMode 'ts'/);
    expect(() => toRunTypesOptions({runTypes: {target: 'scriptc', fixedTuples: false}})).toThrow(/requires fixedTuples/);
  });
});

describe('mion compile --target scriptc', () => {
  register(
    'emits strict TypeScript modules with fixedTuples enabled in one flag',
    () => {
      const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-scriptc-ok-'));
      try {
        const project = writeScriptcProject(
          base,
          `import {createJsonParseFn, createJsonEncoderFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
interface User { id: number; name: string; createdAt: Date; pair: [string, number?] }
const sample: User = {id: 1, name: 'ann', createdAt: new Date(0), pair: ['a']};
const parseUser = createJsonParseFn<User>();
const encodeUser = createJsonEncoderFn(sample);
const isUser = createValidateFn<User>();
const staticId = getRunTypeId<User>();
const reflectId = getRunTypeId(sample);
export const summary: boolean = isUser(sample) && staticId === reflectId && typeof parseUser === 'function' && typeof encodeUser === 'function';
`
        );
        const genDir = path.join(project, 'dist', '.mion');
        const result = runCli(
          ['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--gen-dir', genDir, '--target', 'scriptc'],
          {label: 'compile-scriptc-ok'}
        );
        expect(result.status).toBe(0);
        const emittedMainPath = path.join(project, 'dist', 'main.ts');
        expect(fs.existsSync(emittedMainPath)).toBe(true);
        const emittedMain = fs.readFileSync(emittedMainPath, 'utf8');
        const staticMatch = /staticId = getRunTypeId<User>\(undefined,\s*(__rt_\w+)\)/.exec(emittedMain);
        const reflectMatch = /reflectId = getRunTypeId\(sample,\s*(__rt_\w+)\)/.exec(emittedMain);
        expect(staticMatch, emittedMain).toBeTruthy();
        expect(reflectMatch, emittedMain).toBeTruthy();
        expect(staticMatch![1]).toBe(reflectMatch![1]);
        // Generated .mion/ modules and emitted sources pass strict tsc.
        expect(strictestTypeCheck(project, ['dist'])).toBe('');
      } finally {
        fs.rmSync(base, {recursive: true, force: true});
      }
    },
    30_000
  );

  register(
    'enables fixedTuples automatically (rejects non-trailing tuple rest)',
    () => {
      const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-scriptc-tuples-'));
      try {
        const project = writeScriptcProject(
          base,
          `import {createValidateFn} from '@mionjs/run-types';
export const isScores = createValidateFn<[...string[], number]>();
`
        );
        const result = runCli(['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--no-emit', '--target', 'scriptc'], {
          label: 'compile-scriptc-tuples',
        });
        expect(result.status).toBe(1);
        expect(`${result.stdout}\n${result.stderr}`).toContain('marker-tuple-rest-not-last');
      } finally {
        fs.rmSync(base, {recursive: true, force: true});
      }
    },
    30_000
  );

  register(
    'rejects strategy mutate and any/unknown at compile time (static form)',
    () => {
      const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-scriptc-diag-static-'));
      try {
        const project = writeScriptcProject(
          base,
          `import {createJsonParseFn, createValidateFn} from '@mionjs/run-types';
export const parseMutate = createJsonParseFn<{id: number}>(undefined, {strategy: 'mutate'});
export const isDyn = createValidateFn<{meta: Record<string, unknown>}>();
`
        );
        const result = runCli(['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--no-emit', '--target', 'scriptc'], {
          label: 'compile-scriptc-diag-static',
        });
        expect(result.status).toBe(1);
        const output = `${result.stdout}\n${result.stderr}`;
        expect(output).toContain('marker-scriptc-mutate-strategy');
        expect(output).toContain('marker-scriptc-any-or-unknown');
      } finally {
        fs.rmSync(base, {recursive: true, force: true});
      }
    },
    30_000
  );

  register(
    'rejects strategy mutate and any/unknown at compile time (reflect form)',
    () => {
      const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-scriptc-diag-reflect-'));
      try {
        const project = writeScriptcProject(
          base,
          `import {createJsonParseFn, createValidateFn} from '@mionjs/run-types';
const sample: {id: number} = {id: 1};
const dynSample: {meta: Record<string, unknown>} = {meta: {}};
export const parseMutate = createJsonParseFn(sample, {strategy: 'mutate'});
export const isDyn = createValidateFn(dynSample);
`
        );
        const result = runCli(['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--no-emit', '--target', 'scriptc'], {
          label: 'compile-scriptc-diag-reflect',
        });
        expect(result.status).toBe(1);
        const output = `${result.stdout}\n${result.stderr}`;
        expect(output).toContain('marker-scriptc-mutate-strategy');
        expect(output).toContain('marker-scriptc-any-or-unknown');
      } finally {
        fs.rmSync(base, {recursive: true, force: true});
      }
    },
    30_000
  );

  register(
    'exits 2 on conflicting --emit-mode or --fixed-tuples=false',
    () => {
      const base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-scriptc-conflict-'));
      try {
        const project = writeScriptcProject(base, `export const ok = 1;\n`);
        const emitConflict = runCli(
          ['compile', '--cwd', project, '--tsconfig', 'tsconfig.json', '--no-emit', '--target', 'scriptc', '--emit-mode', 'code'],
          {label: 'compile-scriptc-emit-conflict'}
        );
        expect(emitConflict.status).toBe(2);
        expect(emitConflict.stderr).toContain('requires emit-mode "ts"');

        const tupleConflict = runCli(
          [
            'compile',
            '--cwd',
            project,
            '--tsconfig',
            'tsconfig.json',
            '--no-emit',
            '--target',
            'scriptc',
            '--fixed-tuples=false',
          ],
          {label: 'compile-scriptc-tuple-conflict'}
        );
        expect(tupleConflict.status).toBe(2);
        expect(tupleConflict.stderr).toContain('requires fixed-tuples');
      } finally {
        fs.rmSync(base, {recursive: true, force: true});
      }
    },
    30_000
  );
});
