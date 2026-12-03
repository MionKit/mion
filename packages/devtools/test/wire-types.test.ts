// `mion compile --emit-mode ts` writes `.mion/types/w/<id>.ts` per JSON type: `W_<id>` is exactly what the clone and
// mutate encoders write, `WP_<id>` the typed `JSON.parse` target. Every case runs in both call shapes; the real
// encoder documents, pasted as literals, must type check as both, and decode back to the sample.
import {afterAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {hasBinary} from './helpers/inline.ts';
import {isTypeOnlyModule, stripParityViolation, strictestTypeCheck, typeModuleViolation} from './helpers/typedEmit.ts';
import {
  buildWireFixture,
  compileProject,
  errorsIn,
  namedWireModule,
  readWireModule,
  typedKeywords,
  wireCheckFile,
  writeWireProject,
  type WireCase,
  type WireRun,
} from './helpers/wireTypes.ts';
import {CASES} from './helpers/wireCases.ts';

const OVERRIDE_TS = `import {createJsonEncoderFn, overrideJsonEncoder} from '@mionjs/run-types';
export interface Money {cents: bigint}
export interface Invoice {id: number; price: Money}
overrideJsonEncoder<Money>((v) => '"' + String((v as Money).cents) + '"');
export const encodeInvoice = createJsonEncoderFn<Invoice>();
const invoice: Invoice = {id: 1, price: {cents: 1n}};
export const encodeInvoiceValue = createJsonEncoderFn(invoice);
`;

const NOT_DATA_TS = `import {createJsonEncoderFn} from '@mionjs/run-types';
export interface Job {id: string; steps: Array<() => void>}
export const encodeJob = createJsonEncoderFn<Job>();
const job: Job = {id: 'a', steps: []};
export const encodeJobValue = createJsonEncoderFn(job);
`;

const register = hasBinary() ? describe : describe.skip;

interface Built {
  base: string;
  project: string;
  typesDir: string;
  run: WireRun;
  /** tsc output over every check file, '' when clean. **/
  tsc: string;
  checks: Record<string, string>;
}

type CallShape = 'static' | 'value';

let base: string | undefined;
let built: Built | Error | undefined;

afterAll(() => {
  if (base) fs.rmSync(base, {recursive: true, force: true});
});

// Built once for every test; a failed build fails each test with the same error instead of building again.
function build(): Built {
  built ??= buildOnce();
  if (built instanceof Error) throw built;
  return built;
}

function buildOnce(): Built | Error {
  base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-wire-types-'));
  try {
    return buildProject(base);
  } catch (err) {
    return err instanceof Error ? err : new Error(String(err));
  }
}

function buildProject(base: string): Built {
  const {project, typesDir, run} = buildWireFixture(base, CASES, {'override.ts': OVERRIDE_TS});
  const checks: Record<string, string> = {};
  fs.mkdirSync(path.join(project, 'checks'));
  for (const wireCase of CASES) {
    for (const shape of ['static', 'value'] as const) {
      const result = run[wireCase.name][shape];
      const module = readWireModule(typesDir, result.id);
      if (!module) continue;
      const documents = [...result.clone, ...result.mutate];
      const check = wireCheckFile('../.mion/types/w', result.id, documents, module.WP !== null, wireCase.bad);
      checks[`${wireCase.name}.${shape}`] = check;
      fs.writeFileSync(path.join(project, `checks/${wireCase.name}.${shape}.ts`), check);
    }
  }
  const tsc = strictestTypeCheck(project, ['checks', '.mion']);
  return {base, project, typesDir, run, tsc, checks};
}

/** One case in one call shape: the printed texts, the strict check of every document, the round trip, no untyped word. **/
function checkShape(wireCase: WireCase, shape: CallShape): void {
  const {typesDir, run, tsc, checks} = build();
  const result = run[wireCase.name][shape];
  const module = readWireModule(typesDir, result.id);
  expect(module, `no wire module for ${wireCase.name}`).toBeDefined();
  // 1. The printed texts.
  expect(module!.W).toBe(wireCase.W);
  expect(module!.WP).toBe(wireCase.WP);
  for (const [typeName, text] of Object.entries(wireCase.refs ?? {})) {
    expect(namedWireModule(typesDir, typeName)?.W, typeName).toBe(text);
  }
  // 2. + 4. Every real document fits W_ and WP_, every bad one fails W_ (an unused expect-error is an error).
  expect(errorsIn(tsc, `checks/${wireCase.name}.${shape}.ts`)).toEqual([]);
  // 3. Each document decodes back to its sample, clone and mutate.
  expect(result.roundTrip.every(Boolean), JSON.stringify(result)).toBe(true);
  // 5. No any anywhere, no unknown in WP_ or a check file, unknown in W_ only where the source wrote it.
  expect(typedKeywords(checks[`${wireCase.name}.${shape}`])).toEqual([]);
  if (module!.WP !== null) expect(typedKeywords(`type X = ${module!.WP};`)).toEqual([]);
  const exact = typedKeywords(`type X = ${module!.W};`);
  expect(exact.filter((word) => word === 'any')).toEqual([]);
  if (!wireCase.untyped) expect(exact).toEqual([]);
}

register('wire types: emitMode ts writes W_ / WP_ per JSON type', () => {
  for (const wireCase of CASES) {
    describe(wireCase.name, () => {
      it('static call shape', () => checkShape(wireCase, 'static'));
      it('value call shape', () => checkShape(wireCase, 'value'));
      it('both call shapes name one type id, so one wire module', () => {
        const {run} = build();
        expect(run[wireCase.name].value.id).toBe(run[wireCase.name].static.id);
      });
    });
  }

  it('the strict type check names no other file', () => {
    const {tsc} = build();
    expect(tsc.split('\n').filter((line) => line && !line.startsWith('checks/'))).toEqual([]);
  });

  it('a json override writes no wire module for its type or a type that names it', () => {
    const {typesDir} = build();
    const names = fs
      .readdirSync(path.join(typesDir, 'w'))
      .map((file) => readWireModule(typesDir, file.replace(/\.ts$/, ''))!.typeName);
    expect(names).not.toContain('Money');
    expect(names).not.toContain('Invoice');
  });

  it('wire modules feed no id or hash: the function modules equal an emitMode both build', () => {
    const {typesDir} = build();
    const bothDir = path.join(build().base, 'both', 'types');
    const bothModules = (fs.readdirSync(bothDir, {recursive: true}) as string[]).filter((name) => name.endsWith('.js')).sort();
    const typedModules = (fs.readdirSync(typesDir, {recursive: true}) as string[])
      .filter((name) => name.endsWith('.ts'))
      .map((name) => name.split(path.sep).join('/'))
      .sort();
    for (const name of typedModules) {
      const text = fs.readFileSync(path.join(typesDir, name), 'utf8');
      if (isTypeOnlyModule(name)) {
        expect(typeModuleViolation(name, text)).toBeNull();
        continue;
      }
      const twin = name.replace(/\.ts$/, '.js');
      expect(bothModules).toContain(twin);
      expect(stripParityViolation(name, text, fs.readFileSync(path.join(bothDir, twin), 'utf8'))).toBeNull();
    }
    expect(typedModules.filter((name) => !isTypeOnlyModule(name)).length).toBe(bothModules.length);
    expect(typedModules.some((name) => name.startsWith('w/'))).toBe(true);
  });

  it('a type that is not data fails through its encoder error and writes no wire module, in both call shapes', () => {
    const notDataBase = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-wire-not-data-'));
    try {
      const project = writeWireProject(notDataBase, [], {'job.ts': NOT_DATA_TS});
      const typed = compileProject(project, 'ts', path.join(project, '.mion'), 'wire-types-not-data');
      const output = typed.stdout + typed.stderr;
      expect(typed.status).not.toBe(0);
      // One error per call shape, the same one the both build raises.
      expect(output).toContain('error json-prepare-clone-function-root (2)');
      const wireDir = path.join(project, '.mion', 'types', 'w');
      const names = fs.existsSync(wireDir)
        ? fs
            .readdirSync(wireDir)
            .map((file) => readWireModule(path.join(project, '.mion', 'types'), file.replace(/\.ts$/, ''))!.typeName)
        : [];
      expect(names).not.toContain('Job');
    } finally {
      fs.rmSync(notDataBase, {recursive: true, force: true});
    }
  });
});
