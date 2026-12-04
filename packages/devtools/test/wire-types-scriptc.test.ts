// Opt-in, needs MION_SCRIPTC_BIN: each fully typed case becomes a program reading its documents as `WP_<id>` and
// writing them back as `W_<id>`; it must pass the native gate (no dynamic tier) and print each document unchanged.
// An untyped case's native run is static-emit-scriptc's.
import {afterAll, describe, expect, it} from 'vitest';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {spawnSync} from 'node:child_process';
import {hasBinary} from './helpers/inline.ts';
import {buildWireFixture, readWireModule, typedKeywords, type WireCase} from './helpers/wireTypes.ts';
import {CASES} from './helpers/wireCases.ts';

const SCRIPTC = process.env.MION_SCRIPTC_BIN ?? '';
const register = SCRIPTC && hasBinary() ? describe : describe.skip;

interface Program {
  file: string;
  expected: string[];
}

/** The parse target is always WP_: the exact type is never a `JSON.parse` target (scriptc aborts on its narrowing). **/
// scriptc refuses a value typed with an optional tuple slot (the guard test below): such a W_ gets no value.
const OPTIONAL_SLOT = /\?[,\]]/;

function programFor(id: string, documents: readonly string[], withExact: boolean): string {
  const lines = [
    `import type {W_${id}, WP_${id}} from '../.mion/types/w/${id}.ts';`,
    `const documents: string[] = ${JSON.stringify(documents)};`,
    'for (const doc of documents) {',
    `  const parsed = JSON.parse(doc) as WP_${id};`,
    '  console.log(JSON.stringify(parsed));',
    '}',
  ];
  if (withExact)
    documents.forEach((doc, i) => {
      lines.push(`const exact${i}: W_${id} = ${doc};`);
      lines.push(`console.log(JSON.stringify(exact${i}));`);
    });
  return lines.join('\n') + '\n';
}

/** Runs scriptc; a spawn failure or a crash throws, so no test reads it as scriptc's own verdict. **/
function scriptc(args: string[], cwd: string): {status: number; output: string} {
  const run = spawnSync(SCRIPTC, args, {cwd, encoding: 'utf8'});
  if (run.error) throw run.error;
  const output = `${run.stdout ?? ''}${run.stderr ?? ''}`;
  if (run.status === null) throw new Error(`scriptc ${args.join(' ')} stopped by ${run.signal}:\n${output}`);
  return {status: run.status, output};
}

/** The native gate: static-only coverage passes AND no statement falls to the dynamic tier. **/
function gate(file: string, cwd: string): {status: number; output: string; dynamic: boolean} {
  const coverage = scriptc(['coverage', file, '--tier', 'static-only', '--fail-on', 'blockers'], cwd);
  return {...coverage, dynamic: /in dynamic tier/.test(coverage.output)};
}

interface Fixture {
  project: string;
  ids: Record<string, string>;
  programs: Record<string, Program>;
}

let base: string | undefined;
let fixture: Fixture | Error | undefined;

afterAll(() => {
  if (base) fs.rmSync(base, {recursive: true, force: true});
});

// Built on first use, so a skipped run compiles nothing; a failed build fails each test with its error, never rebuilding.
function build(): Fixture {
  fixture ??= buildOnce();
  if (fixture instanceof Error) throw fixture;
  return fixture;
}

function buildOnce(): Fixture | Error {
  base = fs.mkdtempSync(path.join(os.tmpdir(), 'rt-wire-scriptc-'));
  try {
    return buildPrograms(base);
  } catch (err) {
    return err instanceof Error ? err : new Error(String(err));
  }
}

// Each program reads the documents of both call shapes: they name one type id, so one wire module.
function buildPrograms(base: string): Fixture {
  const {project, typesDir, run} = buildWireFixture(base, CASES);
  const ids: Record<string, string> = {};
  const programs: Record<string, Program> = {};
  fs.mkdirSync(path.join(project, 'native'));
  for (const wireCase of WITH_PARSE_FORM) {
    const {static: staticShape, value: valueShape} = run[wireCase.name];
    if (valueShape.id !== staticShape.id) throw new Error(`${wireCase.name}: the call shapes name two type ids`);
    if (readWireModule(typesDir, staticShape.id)?.WP == null) throw new Error(`${wireCase.name}: no parse form`);
    const documents = [...new Set([staticShape, valueShape].flatMap((shape) => [...shape.clone, ...shape.mutate]))];
    const file = `native/${wireCase.name}.ts`;
    const withExact = !OPTIONAL_SLOT.test(wireCase.W);
    fs.writeFileSync(path.join(project, file), programFor(staticShape.id, documents, withExact));
    ids[wireCase.name] = staticShape.id;
    programs[wireCase.name] = {file, expected: withExact ? [...documents, ...documents] : documents};
  }
  return {project, ids, programs};
}

const WITH_PARSE_FORM: readonly WireCase[] = CASES.filter((wireCase) => wireCase.WP !== null && !wireCase.untyped);

register('wire types under scriptc (MION_SCRIPTC_BIN)', () => {
  for (const wireCase of WITH_PARSE_FORM) {
    it(`${wireCase.name}: passes the static-only gate, builds, and reads each document back`, () => {
      const {project, programs} = build();
      const {file, expected} = programs[wireCase.name];
      expect(typedKeywords(fs.readFileSync(path.join(project, file), 'utf8'))).toEqual([]);
      const coverage = gate(file, project);
      expect(coverage.status, coverage.output).toBe(0);
      expect(coverage.dynamic, coverage.output).toBe(false);
      const out = path.join(project, 'native', wireCase.name);
      const built = scriptc(['build', file, '-o', out, '--tier', 'static-only'], project);
      expect(built.status, built.output).toBe(0);
      const ran = spawnSync(out, [], {encoding: 'utf8'});
      expect(ran.status, ran.stderr).toBe(0);
      // scriptc writes keys in the type's declared order: compare the values, not the key order.
      const parse = (line: string): unknown => JSON.parse(line);
      expect(ran.stdout.trim().split('\n').map(parse)).toEqual(expected.map(parse));
    });
  }

  it('string[] | number[] | Date: an empty array parses under either array index', () => {
    const {project, ids} = build();
    const file = 'native/empty_arrays.ts';
    fs.writeFileSync(path.join(project, file), programFor(ids.union_array_arms, ['[0,[]]', '[1,[]]'], true));
    const coverage = gate(file, project);
    expect(coverage.status, coverage.output).toBe(0);
    expect(coverage.dynamic, coverage.output).toBe(false);
  });

  // A tuple with an optional slot cannot be a value in a static build; when scriptc accepts it, revisit the tuple parse forms.
  it('a value holding a tuple with an optional slot is a blocker', () => {
    const {project} = build();
    const file = 'native/optional_slot_value.ts';
    fs.writeFileSync(path.join(project, file), 'const pair: [number, string?] = [1];\nconsole.log(JSON.stringify(pair));\n');
    expect(gate(file, project).status).not.toBe(0);
  });
});
