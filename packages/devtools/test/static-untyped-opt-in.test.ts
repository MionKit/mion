// `mion compile --emit-mode static` over a type with untyped members: with no opt in the build fails with
// static-data-untyped as before; `downgradeErrors` or a `@mion-downgrade-error` directive builds its untyped functions,
// which answer like the emitMode both build, while a fully typed case in the same build keeps no untyped word.
import {afterAll, beforeAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {hasBinary} from './helpers/inline.ts';
import {strictestTypeCheck} from './helpers/typedEmit.ts';
import {compileStatic, runProject, staticModuleViolations, writeStaticProject, type StaticCase} from './helpers/staticEmit.ts';

const UNTYPED: StaticCase = {
  name: 'untyped',
  source: 'export interface T {name: string; born: Date; extra: any; meta?: unknown; bag: object; empty: {}}',
  valid: `[{name: 'a', born: new Date(0), extra: 1, meta: {tags: ['x'], at: {zone: 'eu'}}, bag: {k: 1}, empty: {}}, {name: 'b', born: new Date(5), extra: 'e', bag: [1], empty: {}}]`,
  invalid: `[{name: 1}, null, {name: 'a', born: 'no', extra: 1}]`,
  wrongDocs: ['"text"', '{"name":1}'],
};

const TYPED: StaticCase = {
  name: 'typed',
  source: 'export interface T {name: string; born: Date; tags: string[]}',
  valid: `[{name: 'a', born: new Date(0), tags: ['x']}]`,
  invalid: `[{name: 1}, null]`,
  wrongDocs: ['"text"'],
};

const ROOTS: StaticCase[] = [
  {name: 'untypedObject', source: 'export type T = object', valid: `[{k: 1}, [1]]`, invalid: `[1, null]`, wrongDocs: ['1']},
  {name: 'untypedEmpty', source: 'export type T = {}', valid: `[{}]`, invalid: `[null]`, wrongDocs: ['null']},
];

const CASES = [UNTYPED, ...ROOTS, TYPED];

function withDowngradeOption(project: string): void {
  const file = path.join(project, 'tsconfig.json');
  const tsconfig = JSON.parse(fs.readFileSync(file, 'utf8')) as {compilerOptions: Record<string, unknown>};
  tsconfig.compilerOptions.plugins = [{name: 'mion', downgradeErrors: ['static-data-untyped']}];
  fs.writeFileSync(file, JSON.stringify(tsconfig));
}

function withDowngradeDirective(project: string): void {
  for (const c of [UNTYPED, ...ROOTS]) {
    const file = path.join(project, 'src', 'cases', `${c.name}.ts`);
    fs.writeFileSync(file, `/* @mion-downgrade-error static-data-untyped */\n${fs.readFileSync(file, 'utf8')}`);
  }
}

const run = hasBinary() ? describe : describe.skip;

run('emitMode static: an untyped member builds only when downgraded', () => {
  let base = '';
  let bothRun: ReturnType<typeof runProject> = {};

  beforeAll(() => {
    base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-static-untyped-'));
    const bothDir = writeStaticProject(path.join(base, 'both'), CASES);
    const both = compileStatic(bothDir, 'both', 'static-untyped-both');
    expect(both.status, both.report).toBe(0);
    bothRun = runProject(bothDir, 'js');
  }, 240_000);

  afterAll(() => {
    if (base) fs.rmSync(base, {recursive: true, force: true});
  });

  it('with no opt in, the build fails with static-data-untyped', () => {
    const project = writeStaticProject(path.join(base, 'strict'), CASES);
    const built = compileStatic(project, 'static', 'static-untyped-strict');
    expect(built.status).toBe(1);
    expect(built.stdout + built.stderr).toContain('static-data-untyped');
  });

  for (const [lever, optIn] of [
    ['downgradeErrors', withDowngradeOption],
    ['@mion-downgrade-error', withDowngradeDirective],
  ] as const) {
    describe(lever, () => {
      let project = '';
      beforeAll(() => {
        project = writeStaticProject(path.join(base, lever.replace(/\W/g, '')), CASES);
        optIn(project);
      });

      it('builds, still printing the finding, and answers like emitMode both in both call shapes', () => {
        const built = compileStatic(project, 'static', `static-untyped-${lever}`);
        expect(built.status, built.report).toBe(0);
        expect(built.stdout + built.stderr).toContain('static-data-untyped');
        const staticRun = runProject(project, 'ts');
        for (const c of CASES) {
          expect(staticRun[c.name]!.static).toEqual(bothRun[c.name]!.static);
          expect(staticRun[c.name]!.value).toEqual(bothRun[c.name]!.value);
          expect(staticRun[c.name]!.value).toEqual(staticRun[c.name]!.static);
        }
        expect(strictestTypeCheck(project, ['dist', '.mion'])).toBe('');
      });

      it('keeps the typed case free of untyped words', () => {
        const typedCase = path.join(project, 'dist', 'cases', 'typed.ts');
        const imported = [...fs.readFileSync(typedCase, 'utf8').matchAll(/from '(\.\.\/\.\.\/\.mion\/[^']+)'/g)].map((m) =>
          path.resolve(path.dirname(typedCase), m[1]!)
        );
        expect(imported.length).toBeGreaterThan(0);
        expect(staticModuleViolations([typedCase, ...imported])).toEqual([]);
      });
    });
  }
});
