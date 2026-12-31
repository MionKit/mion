// Published lint integration must follow AGENTS.md marker coverage, including equal ids via ResolverClient.

import fs from 'node:fs';
import {afterAll, beforeAll, describe, expect, it, vi} from 'vitest';
import plugin, {meta, rules, sessionOptions} from '../../src/lint/index.ts';
import {RULE_SPECS, type RuleName} from '../../src/lint/diagnosticRouting.ts';
import {resetSharedSession} from '../../src/lint/session.ts';
import {ResolverClient} from '../../src/core/resolver-client.ts';
import {BIN, hasBinary, makeFixtureProject, runRule, type FixtureProject, type LintReportedProblem} from './fixture.ts';
import {referencesMarkerModule} from '../../src/lint/prefilter.ts';

const FORMS_TS = `import {getRunTypeId} from '@mionjs/run-types';

export const staticId = getRunTypeId<string>();
const s: string = 'hello';
export const reflectId = getRunTypeId(s);
`;

const BAD_FORM_TS = `import {getRunTypeId} from '@mionjs/run-types';

function load(): {name: string} {
  return {name: 'x'};
}
export const id = getRunTypeId(load());
`;

const NARROWED_VALUE_TS = `import {getRunTypeId} from '@mionjs/run-types';

type U = Date | number | string;
const v: U = 'hello';
export const id = getRunTypeId(v);
`;

const GENERIC_MARKER_TS = `import {createValidateFn} from '@mionjs/run-types';

export function makeValidator<T>() {
  return createValidateFn<T>();
}
`;

// A dialect's tableFromType carries a run-types marker, so a file importing only the dialect must be checked.
const DIALECT_PACKAGE_JSON = JSON.stringify({
  name: '@mionjs/drizzle-orm-pg-core',
  exports: {'.': './index.d.ts'},
  peerDependencies: {'@mionjs/run-types': '*'},
});
const DIALECT_DTS = `import type {InjectRunTypeId} from '@mionjs/run-types';
export interface PgTable<Name extends string, Cols> {name: Name; columns: Cols}
export declare function tableFromType<T>(options?: {schema?: string}, id?: InjectRunTypeId<T>): T;
export declare function pgTable(name:string, columns:unknown):PgTable<string,unknown>;
export declare function integer(name:string):unknown;
`;

const DRIZZLE_GENERIC_TS = `import {tableFromType} from '@mionjs/drizzle-orm-pg-core';

export function makeTable<T>() {
  return tableFromType<T>();
}
`;

// A local wrapper of the dialect: its importer names neither package.
const TABLES_TS = `export {tableFromType} from '@mionjs/drizzle-orm-pg-core';
`;

const WRAPPED_GENERIC_TS = `import {tableFromType} from './tables';

export function makeTable<T>() {
  return tableFromType<T>();
}
`;

const WIDGET_TS = `import {createValidateFn} from '@mionjs/run-types';

interface Widget {
  label: string;
  onClick: () => void;
}

export const isWidget = createValidateFn<Widget>();
`;

const PLAIN_TS = `// a hand-written file
export const answer = 42;
`;

// ROUTES_TS carries one finding of each rpc-handler-* code and NO runtypes marker,
// which is the point of the fixture: a route file need not import the marker
// package, so the pre-filter has to admit it on the router signals alone or the
// checks would never run.
const ROUTES_TS = `import {createMionRouter} from '@mionjs/router';
const mion = createMionRouter();
export interface Wire { ok: number; __proto__: string }
export const noReturn = mion.route((ctx, name: string) => name);
export const untyped = mion.route((ctx, name): string => 'x');
export const throws = mion.route((ctx, name: string): string => { throw new Error(name); });
export const badError = mion.route((ctx, name: string): string | Error => 'x');
`;

// The handlers live in one module and the routes that declare them in another,
// which is a normal way to lay a mion server out and something the syntactic
// rules could never check: they only ever saw a function written into the call.
const HANDLERS_TS = `export function noReturn(ctx: unknown, name: string) { return name; }
export const thrower = (ctx: unknown, name: string): string => { throw new Error(name); };
`;

const IMPORTING_ROUTES_TS = `import {createMionRouter} from '@mionjs/router';
import {noReturn, thrower} from './handlers.ts';
const mion = createMionRouter();
export const a = mion.route(noReturn);
export const b = mion.route(thrower);
`;

// The same file written correctly, plus two handler shapes only a resolved call can see.
const CLEAN_ROUTES_TS = `import {createMionRouter, type Handler} from '@mionjs/router';
import {RpcError} from '@mionjs/core';
const mion = createMionRouter();
const named = (ctx: unknown, name: string): string => name;
export const viaRef = mion.route(named);
export const typedConst: Handler = (ctx: unknown, name: string): string | RpcError => name;
export const caught = mion.route((ctx, name: string): string => {
  try { throw new Error(name); } catch { return 'ok'; }
});
`;

// The mockSample fails a JS-only lookbehind, which the resolver's JS sidecar reports as format-sample-mismatch, not the lint worker.
// The local TypeFormat brand is recognised structurally, as in the Go resolver tests.
const UNCHECKED_PATTERN_TS = `import {createValidateFn} from '@mionjs/run-types';

type TypeFormat<Base, Name extends string, Params> = Base & {
  readonly __rtFormatName?: Name;
  readonly __rtFormatParams?: Params;
};

export const isCode = createValidateFn<TypeFormat<string, 'stringFormat', {pattern: {source: '(?<=x)y'; flags: ''; mockSamples: ['nope']}}>>();
`;

// An encoder checks no limit itself, so only the call-site check can report this one.
const WIDE_LIMIT_TS = `import {createJsonEncoderFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';

export const encode = createJsonEncoderFn<{n: TF.Number<{max: number}>}>();
`;

const WRONG_OPTIONS_TS = `import {createJsonEncoderFn} from '@mionjs/run-types';
import * as TF from '@mionjs/run-types/formats';

export const encodeUnknown = createJsonEncoderFn<TF.String<{maxLenght: 5}>>();
export const encodeWrong = createJsonEncoderFn<TF.Number<{min: 9; max: 1}>>();
export const text = TF.string({maxLenght: 5});
export const encodeText = createJsonEncoderFn<TF.String<{maxLength: '5'}>>();
`;

// Runs without the resolver binary.
describe('sessionOptions: timeoutMs, tsconfig and binary are configurable', () => {
  it('reads timeoutMs, tsconfig and binary', () => {
    expect(sessionOptions({mion: {binary: '/x', timeoutMs: 5000, tsconfig: './tsconfig.lint.json'}})).toEqual({
      binary: '/x',
      timeoutMs: 5000,
      tsconfig: './tsconfig.lint.json',
    });
  });

  // Once per key per run, so a lint of a thousand files is not drowned.
  it('warns once per unsupported key, naming it and the supported set', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    try {
      // A key no other test uses: the warning is once per PROCESS.
      sessionOptions({mion: {bogusKnob: '/y', timeoutMs: 1}});
      sessionOptions({mion: {bogusKnob: '/y'}});
      sessionOptions({mion: {bogusKnob: '/y'}});
      const messages = warn.mock.calls.map((call) => String(call[0]));
      expect(messages.filter((message) => message.includes('settings.mion.bogusKnob'))).toHaveLength(1);
      expect(messages[0]).toContain('tsconfig');
      expect(messages[0]).toContain('binary');
    } finally {
      warn.mockRestore();
    }
  });

  it('says nothing about supported keys', () => {
    const warn = vi.spyOn(console, 'warn').mockImplementation(() => {});
    try {
      sessionOptions({mion: {timeoutMs: 1, tsconfig: 'tsconfig.json', binary: '/x'}});
      expect(warn).not.toHaveBeenCalled();
    } finally {
      warn.mockRestore();
    }
  });

  it('is empty when settings are absent or carry no mion bag', () => {
    expect(sessionOptions(undefined)).toEqual({});
    expect(sessionOptions({other: {}})).toEqual({});
  });
});

// recommended is what the docs tell ESLint users to spread.
describe('configs.recommended: the five level rules at their defaults', () => {
  it('registers the mion plugin and sets each level rule to its default', () => {
    const rec = plugin.configs['recommended'] as {plugins: Record<string, unknown>; rules: Record<string, string>};
    expect(rec.plugins).toEqual({mion: plugin});
    expect(rec.rules).toEqual({
      'mion/error': 'error',
      'mion/runtime-error': 'error',
      'mion/dev-error': 'error',
      'mion/warning': 'warn',
      'mion/info': 'off',
    });
  });

  it('exposes exactly the five level rules', () => {
    expect(Object.keys(rules).sort()).toEqual(['dev-error', 'error', 'info', 'runtime-error', 'warning']);
    expect(RULE_SPECS.map((spec) => spec.name)).toEqual(['error', 'runtime-error', 'dev-error', 'warning', 'info']);
  });
});

// oxlint has no plugin-exported presets, but its `extends` takes config FILE paths, so the package ships one.
describe('oxlint-recommended.json: the shipped extends preset matches RULE_SPECS', () => {
  it('carries the dist plugin path and every level rule at its default', () => {
    const presetPath = new URL('../../oxlint-recommended.json', import.meta.url);
    const preset = JSON.parse(fs.readFileSync(presetPath, 'utf8')) as {jsPlugins: string[]; rules: Record<string, string>};
    expect(preset.jsPlugins).toEqual(['./dist/lint/index.js']);
    expect(preset.rules).toEqual(Object.fromEntries(RULE_SPECS.map((spec) => [`mion/${spec.name}`, spec.default])));
  });
});

// locate returns the report-shaped (1-based line, 0-based column) position of
// needle in text, so expectations derive from the fixture instead of
// hand-counted numbers.
function locate(text: string, needle: string): {line: number; column: number} {
  const offset = text.indexOf(needle);
  if (offset < 0) throw new Error(`fixture is missing ${JSON.stringify(needle)}`);
  const before = text.slice(0, offset);
  const line = before.split('\n').length;
  const column = offset - (before.lastIndexOf('\n') + 1);
  return {line, column};
}

describe.runIf(hasBinary())(
  'lint plugin (integration through mion-bin/mion)',
  () => {
    let project: FixtureProject;
    let settings: Record<string, unknown>;
    let originalCwd: string;
    const abs = new Map<string, string>();
    const texts: Record<string, string> = {
      'forms.ts': FORMS_TS,
      'bad-form.ts': BAD_FORM_TS,
      'narrowed-value.ts': NARROWED_VALUE_TS,
      'generic-marker.ts': GENERIC_MARKER_TS,
      'drizzle-generic.ts': DRIZZLE_GENERIC_TS,
      'drizzle-public.ts': `import {createMionRouter} from '@mionjs/router';
import type {Row} from 'drizzle-orm';
export const read=createMionRouter().route((_ctx):Row=>({id:1}));`,
      'drizzle-schema.ts': `import type {PgTable} from '@mionjs/drizzle-orm-pg-core';
import type {Row} from 'drizzle-orm';
export type Users=PgTable<'users',{id:number}>;`,
      'hidden-schema.ts': `import {table,field,convert} from './hidden-barrel.ts';
export const users=table('users',{id:field('id')}); export const db=convert(users);`,
      'aliased-packages.ts': `import type {PgTable} from '@acme/models'; import type {Row} from '@acme/database';
export type Users=PgTable<'users',{id:number}>;`,
      'plain-import.ts': "import {id} from './plain-export.ts'; export const value=id;",
      'plain-export.ts': 'export const id=1;',
      'hidden-barrel.ts': "export * from './hidden-middle.ts';",
      'hidden-middle.ts': "export * from './hidden-impl.ts';",
      'hidden-impl.ts': `export {pgTable as table,integer as field} from '@mionjs/drizzle-orm-pg-core';
export {sql as convert} from 'drizzle-orm';`,
      'tables.ts': TABLES_TS,
      'wrapped-generic.ts': WRAPPED_GENERIC_TS,
      'widget.ts': WIDGET_TS,
      'plain.ts': PLAIN_TS,
      'unchecked-pattern.ts': UNCHECKED_PATTERN_TS,
      'wide-limit.ts': WIDE_LIMIT_TS,
      'wrong-options.ts': WRONG_OPTIONS_TS,
      'routes.ts': ROUTES_TS,
      'clean-routes.ts': CLEAN_ROUTES_TS,
      'handlers.ts': HANDLERS_TS,
      'importing-routes.ts': IMPORTING_ROUTES_TS,
    };

    beforeAll(() => {
      project = makeFixtureProject(texts);
      project.write('node_modules/@mionjs/drizzle-orm-pg-core/package.json', DIALECT_PACKAGE_JSON);
      project.write('node_modules/@mionjs/drizzle-orm-pg-core/index.d.ts', DIALECT_DTS);
      project.write(
        'node_modules/@acme/models/package.json',
        JSON.stringify({name: '@mionjs/drizzle-orm-pg-core', exports: {'.': './index.d.ts'}})
      );
      project.write(
        'node_modules/@acme/models/index.d.ts',
        'export interface PgTable<Name extends string, Cols> {name:Name; columns:Cols}'
      );
      project.write(
        'node_modules/@acme/database/package.json',
        JSON.stringify({name: 'drizzle-orm', exports: {'.': './index.d.ts'}})
      );
      project.write('node_modules/@acme/database/index.d.ts', 'export interface Row {id:number}');
      project.write('node_modules/drizzle-orm/package.json', JSON.stringify({name: 'drizzle-orm', types: 'index.d.ts'}));
      project.write(
        'node_modules/drizzle-orm/index.d.ts',
        'export interface Row {id:number} export declare function sql(value:unknown):unknown;'
      );
      for (const rel of Object.keys(texts)) abs.set(rel, `${project.dir}/${rel}`);
      // The plugin roots the resolver at process.cwd(), exactly like a real
      // editor/CI run from the project root — so drive this in-process suite
      // from the fixture dir. Restored in afterAll. No binary setting:
      // getExePath() resolves the built mion-bin/mion in this repo.
      originalCwd = process.cwd();
      process.chdir(project.dir);
      settings = {};
    });

    afterAll(() => {
      resetSharedSession();
      process.chdir(originalCwd);
      project.cleanup();
    });

    function reportsFor(ruleName: RuleName, rel: string): LintReportedProblem[] {
      return runRule(rules[ruleName], abs.get(rel)!, texts[rel]!, settings);
    }

    function codesFor(ruleName: RuleName, rel: string): string[] {
      return reportsFor(ruleName, rel).map(
        (report) => report.message.match(/^\[([a-z][a-z0-9]*(?:-[a-z0-9]+)+)\]/)?.[1] ?? report.message
      );
    }

    const LEVEL_RULES = ['error', 'runtime-error', 'dev-error', 'warning', 'info'] as const;

    it('exposes the mion namespace', () => {
      expect(meta.name).toBe('mion');
      expect(plugin.configs['recommended']).toBeDefined();
    });

    describe('Family A — compiler diagnostics grouped by family', () => {
      it('reports nothing on a clean file using BOTH getRunTypeId shapes', () => {
        for (const ruleName of LEVEL_RULES) expect(reportsFor(ruleName, 'forms.ts')).toEqual([]);
      });

      it('static and reflection getRunTypeId forms resolve to the SAME cache id (hash equivalence)', async () => {
        const client = new ResolverClient(BIN, project.dir, '', {serverMode: true, singleThreaded: true});
        try {
          await client.setSources({'forms.ts': FORMS_TS});
          const result = await client.scanFiles(['forms.ts']);
          expect(result.sites).toHaveLength(2);
          expect(result.sites[0]!.id).toBe(result.sites[1]!.id);
        } finally {
          client.close();
        }
      });

      it('routes a Warning marker diagnostic (marker-calls-function-for-type, reflection form invoking a function) to mion/warning', () => {
        const reports = reportsFor('warning', 'bad-form.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[marker-calls-function-for-type]');
        expect(reports[0]!.message).toContain('load');
        expect(reports[0]!.line).toBe(locate(BAD_FORM_TS, 'getRunTypeId(load())').line);
        expect(reportsFor('error', 'bad-form.ts')).toEqual([]);
        expect(reportsFor('runtime-error', 'bad-form.ts')).toEqual([]);
      });

      it('routes a Warning marker diagnostic (marker-narrowed-value, narrowed value-first identifier) to mion/warning', () => {
        const reports = reportsFor('warning', 'narrowed-value.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[marker-narrowed-value]');
        expect(reports[0]!.message).toContain('`v`');
        expect(reports[0]!.line).toBe(locate(NARROWED_VALUE_TS, 'getRunTypeId(v)').line);
        expect(reportsFor('error', 'narrowed-value.ts')).toEqual([]);
        expect(reportsFor('runtime-error', 'narrowed-value.ts')).toEqual([]);
      });

      it('routes an Error marker diagnostic (marker-in-generic-function, marker in a generic function) to mion/error', () => {
        const reports = reportsFor('error', 'generic-marker.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[marker-in-generic-function]');
        expect(reports[0]!.line).toBe(locate(GENERIC_MARKER_TS, 'createValidateFn<T>()').line);
        expect(reportsFor('warning', 'generic-marker.ts')).toEqual([]);
      });

      it('checks a file whose marker comes only through a drizzle dialect package (marker-in-generic-function on tableFromType<T>())', () => {
        expect(DRIZZLE_GENERIC_TS).not.toContain('@mionjs/run-types');
        const reports = reportsFor('error', 'drizzle-generic.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[marker-in-generic-function]');
        expect(reports[0]!.line).toBe(locate(DRIZZLE_GENERIC_TS, 'tableFromType<T>()').line);
      });

      it('checks a file whose marker comes through a local wrapper module (marker-in-generic-function on tableFromType<T>())', () => {
        expect(WRAPPED_GENERIC_TS).not.toContain('@mionjs/');
        const reports = reportsFor('error', 'wrapped-generic.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[marker-in-generic-function]');
        expect(reports[0]!.line).toBe(locate(WRAPPED_GENERIC_TS, 'tableFromType<T>()').line);
      });

      it('reports the Info validate-method-dropped method drop only under mion/info', () => {
        expect(reportsFor('warning', 'widget.ts')).toEqual([]);
        expect(reportsFor('error', 'widget.ts')).toEqual([]);
        expect(reportsFor('runtime-error', 'widget.ts')).toEqual([]);
        const reports = reportsFor('info', 'widget.ts');
        expect(reports).toEqual([
          expect.objectContaining({
            message: expect.stringMatching(/\[validate-method-dropped\].*onClick/),
            line: locate(WIDGET_TS, 'createValidateFn<Widget>()').line,
          }),
        ]);
      });

      it('reports a JS-only-pattern sample mismatch as format-sample-mismatch under mion/dev-error at the definition site', () => {
        const reports = reportsFor('dev-error', 'unchecked-pattern.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[format-sample-mismatch]');
        // The resolver's JS engine ran the real regex — the sample 'nope'
        // fails the JS-only lookbehind, so a plain sample mismatch (never a
        // missing-runtime format-no-js-runtime) is reported.
        expect(reports[0]!.message).toContain('nope');
        expect(reports[0]!.message).not.toContain('[format-no-js-runtime]');
        expect(reports[0]!.line).toBe(locate(UNCHECKED_PATTERN_TS, 'createValidateFn<TypeFormat').line);
      });

      it('reports a limit that is not one exact value as an error at the call', () => {
        const reports = reportsFor('dev-error', 'wide-limit.ts');
        expect(reports).toHaveLength(1);
        expect(reports[0]!.message).toContain('[format-invalid-params]');
        expect(reports[0]!.message).toContain('`max` is `number`');
        expect(reports[0]!.line).toBe(locate(WIDE_LIMIT_TS, 'createJsonEncoderFn<{').line);
      });

      it('reports each unknown and wrong option once, in a type and in a builder', () => {
        const reports = reportsFor('dev-error', 'wrong-options.ts');
        expect(reports.sort((first, second) => first.line - second.line).map(({line, message}) => [line, message])).toEqual([
          [4, expect.stringContaining('unknown option `maxLenght`, did you mean `maxLength`?')],
          [5, expect.stringContaining('no value fits both `min: 9` and `max: 1`')],
          [6, expect.stringContaining('unknown option `maxLenght`, did you mean `maxLength`?')],
          [7, expect.stringContaining('`maxLength` must be a number, not `"5"`')],
        ]);
      });
    });

    // A file with no runtypes marker still gets a resolver pass.
    describe('mion route findings', () => {
      it('admits package aliases while Go decides dependency ownership', () => {
        expect(referencesMarkerModule(texts['aliased-packages.ts']!, abs.get('aliased-packages.ts'))).toBe(false);
        expect(texts['aliased-packages.ts']).not.toContain('drizzle');
        expect(codesFor('dev-error', 'aliased-packages.ts')).toEqual(['drizzle-mixed-types']);
        expect(codesFor('dev-error', 'plain-import.ts')).toEqual([]);
      });
      it('admits aliased schema builders and conversion behind multiple local barrels', () => {
        expect(referencesMarkerModule(texts['hidden-schema.ts']!, abs.get('hidden-schema.ts'))).toBe(false);
        expect(texts['hidden-schema.ts']).not.toContain('drizzle');
        expect(codesFor('dev-error', 'hidden-schema.ts')).toEqual(['drizzle-mixed-types']);
      });
      it('routes public Drizzle types to warning and schema isolation to dev-error', () => {
        expect(codesFor('warning', 'drizzle-public.ts')).toEqual(['drizzle-type-not-allowed']);
        expect(codesFor('dev-error', 'drizzle-public.ts')).toEqual([]);
        expect(codesFor('dev-error', 'drizzle-schema.ts')).toEqual(['drizzle-mixed-types']);
        expect(codesFor('warning', 'drizzle-schema.ts')).toEqual([]);
        expect(reportsFor('dev-error', 'drizzle-schema.ts')[0].message).toContain(
          'also type-checks its toDrizzle and query code in a full check'
        );
      });
      it('reports each finding at its level, on a file with no runtypes marker', () => {
        expect(ROUTES_TS).not.toContain('@mionjs/run-types');
        expect(codesFor('dev-error', 'routes.ts').sort()).toEqual([
          'rpc-handler-missing-param-type',
          'rpc-handler-missing-return-type',
          'rpc-handler-returns-non-rpc-error',
          'rpc-handler-throws',
        ]);
        expect(codesFor('error', 'routes.ts')).toEqual([]);
        expect(codesFor('warning', 'routes.ts')).toContain('rpc-handler-non-data-property');
      });

      it('reports nothing on correct routes, including the shapes a syntactic rule could not see', () => {
        for (const ruleName of LEVEL_RULES) {
          expect(reportsFor(ruleName, 'clean-routes.ts'), `mion/${ruleName} fired on a clean file`).toEqual([]);
        }
      });

      // A lint report carries no file, so a finding about a handler defined elsewhere must land at the ROUTE CALL.
      it('checks a handler imported from another module, and reports it at the route call', () => {
        const reports = reportsFor('dev-error', 'importing-routes.ts');
        expect(reports.map((one) => one.message.slice(0, one.message.indexOf(']') + 1)).sort()).toEqual([
          '[rpc-handler-missing-return-type]',
          '[rpc-handler-throws]',
        ]);
        const lines = IMPORTING_ROUTES_TS.split('\n');
        for (const report of reports) {
          const line = lines[report.line - 1];
          expect(line, `report on line ${report.line} of a ${lines.length}-line file`).toBeDefined();
          expect(line, `${report.message.slice(0, report.message.indexOf(']') + 1)} landed on ${JSON.stringify(line)}`).toContain(
            'mion.route('
          );
        }
      });

      it('reports nothing on the handler module by itself', () => {
        expect(reportsFor('dev-error', 'handlers.ts'), 'mion/dev-error fired on a file that declares no route').toEqual([]);
      });
    });

    describe('scoping', () => {
      it('replays from the session cache: a second identical pass returns the same reports', () => {
        const first = reportsFor('dev-error', 'routes.ts');
        expect(first.length).toBeGreaterThan(0);
        expect(reportsFor('dev-error', 'routes.ts')).toEqual(first);
      });

      it('a file no gate admits never reaches the resolver (empty visitor)', () => {
        for (const ruleName of LEVEL_RULES) {
          const visitor = rules[ruleName].create({
            physicalFilename: abs.get('plain.ts')!,
            filename: abs.get('plain.ts')!,
            sourceCode: {text: PLAIN_TS},
            settings,
            report: () => {
              throw new Error('must not report');
            },
          } as never);
          expect(Object.keys(visitor)).toEqual([]);
        }
      });

      it('unnamed virtual buffers are skipped', () => {
        const visitor = rules['warning'].create({
          physicalFilename: '<input>',
          filename: '<input>',
          sourceCode: {text: FORMS_TS},
          settings,
          report: () => {
            throw new Error('must not report');
          },
        } as never);
        expect(Object.keys(visitor)).toEqual([]);
      });
    });
  },
  120_000
);
