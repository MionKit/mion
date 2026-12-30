// The pure half of `miondevx core behaviour-compare` (scripts/lib/behaviour-compare.mjs).
import {describe, expect, it} from 'vitest';
import {
  VARIANT_NAMES,
  brokenProblem,
  compareDigests,
  compileArgs,
  describeDifferences,
  excerpts,
  explainType,
  floorProblem,
  hasFixedTuples,
  mocklessNote,
  moduleExtension,
  parseDigests,
  selectVariants,
  variantsAtOnce,
  verdict,
  // @ts-expect-error untyped .mjs
} from '../../../scripts/lib/behaviour-compare.mjs';

const INPUTS = 'input (its answers are not compared)';

type Rows = Record<string, Record<string, string>>;
const digest = (type: string, rows: Rows, extra: object = {}) => ({
  type,
  counts: {calls: 5000, returned: [10, 10]},
  rows,
  ...extra,
});
const rows = (validate = 'a', inputs = 'i'): Rows => ({mock: {[INPUTS]: inputs, validate, 'encode:clone': 'b'}});

describe('behaviour-compare: variants', () => {
  it('runs every output-compare variant Node can run', () => {
    expect(VARIANT_NAMES).toHaveLength(10);
    expect(VARIANT_NAMES).not.toContain('scriptc');
    expect(selectVariants([])).toEqual(VARIANT_NAMES);
    expect(selectVariants(['ts', 'code'])).toEqual(['code', 'ts']);
    expect(() => selectVariants(['code', 'nope'])).toThrow('unknown variant nope');
  });

  it('runs as many at once as two processes each allow', () => {
    const [cores, memory] = [4, 12 * 1024 ** 3];
    expect(variantsAtOnce({cores, memory})).toBe(2);
    expect(variantsAtOnce({cores: 16, memory})).toBe(3);
    expect(variantsAtOnce({cores, memory, jobs: 2})).toBe(1);
    expect(variantsAtOnce({cores: 1, memory: 0, jobs: 1})).toBe(1);
  });

  it('knows the wire and the file extension of each', () => {
    expect(VARIANT_NAMES.filter(hasFixedTuples)).toEqual(['both-fixed-tuples', 'ts-fixed-tuples']);
    expect(VARIANT_NAMES.filter((name: string) => moduleExtension(name) === 'ts')).toEqual(['ts', 'ts-fixed-tuples']);
  });

  it('keeps functions and symbols in the types', () => {
    const args = compileArgs('ts-fixed-tuples', {cwd: '/c', tsconfig: '/t', genDir: '/g', jsRuntime: '/n'});
    expect(args).toContain('--only-data-types=false');
    expect(args.slice(-3)).toEqual(['--emit-mode', 'ts', '--fixed-tuples']);
  });
});

describe('behaviour-compare: digests', () => {
  it('finds nothing between equal sides', () => {
    expect(compareDigests([digest('t0', rows())], [digest('t0', rows())])).toEqual([]);
  });

  it('names the type and the function that answered differently', () => {
    const base = [digest('t0', rows()), digest('t1', rows())];
    const head = [digest('t0', rows()), digest('t1', rows('x'))];
    expect(compareDigests(base, head)).toEqual([{type: 't1', sites: ['validate']}]);
  });

  it('blames the input, not the answers to it', () => {
    expect(compareDigests([digest('t0', rows())], [digest('t0', rows('x', 'j'))])).toEqual([{type: 't0', sites: [INPUTS]}]);
  });

  it('names the function that caused another input, and that input, whose answers nobody compared', () => {
    const base = digest('t0', {...rows(), 'mock wire:clone': {[INPUTS]: 'w', 'decode:clone': 'd'}});
    const head = digest('t0', {
      mock: {...rows().mock, 'encode:clone': 'x'},
      'mock wire:clone': {[INPUTS]: 'v', 'decode:clone': 'e'},
    });
    expect(compareDigests([base], [head])).toEqual([{type: 't0', sites: ['encode:clone', INPUTS]}]);
  });

  it('counts a function or a stream only one side has', () => {
    const head = digest('t0', {...rows(), extra: {[INPUTS]: 'i'}});
    expect(compareDigests([digest('t0', rows())], [head])).toEqual([{type: 't0', sites: [INPUTS]}]);
    expect(
      compareDigests([digest('t0', {mock: {[INPUTS]: 'i'}})], [digest('t0', {mock: {[INPUTS]: 'i', validate: 'a'}})])
    ).toEqual([{type: 't0', sites: ['validate']}]);
  });

  it('refuses to compare two sets of types', () => {
    expect(() => compareDigests([digest('t0', rows())], [digest('t1', rows())])).toThrow('the same types');
    expect(() => compareDigests([digest('t0', rows())], [])).toThrow('the same types');
  });

  it('reads one digest per line', () => {
    expect(parseDigests('{"type":"a"}\n{"type":"b"}\n')).toEqual([{type: 'a'}, {type: 'b'}]);
  });
});

describe('behaviour-compare: a match that proves nothing', () => {
  const sites = ['validate', 'errors'];

  it('names the first type whose module did not run', () => {
    expect(brokenProblem([digest('t0', rows())])).toBeNull();
    const broken = [digest('t0', rows()), digest('t1', {}, {broken: 'SyntaxError: x'})];
    expect(brokenProblem(broken)).toBe('1 types did not run, first t1: SyntaxError: x');
  });

  it('counts the types that run without mocks', () => {
    const mockless = digest('t1', rows(), {counts: {calls: 5000, returned: [9, 9], isMockless: true}});
    expect(mocklessNote([digest('t0', rows())])).toBeNull();
    expect(mocklessNote([digest('t0', rows()), mockless])).toContain('1 of 2 types run without mocks');
  });

  it('passes a full run', () => {
    expect(floorProblem([digest('t0', rows())], sites)).toBeNull();
  });

  it.each<[string, object, string]>([
    ['almost no calls', {counts: {calls: 3, returned: [1, 1]}}, '3 calls for 1 types'],
    ['a function that never returns', {counts: {calls: 5000, returned: [9, 0]}}, 'errors returned for fewer than'],
    ['no mocks', {counts: {calls: 5000, returned: [9, 9], isMockless: true}}, '1 of 1 types run without mocks'],
  ])('%s', (_name, extra, message) => {
    expect(floorProblem([digest('t0', rows(), extra)], sites)).toContain(message);
  });
});

describe('behaviour-compare: one type in full', () => {
  const answer = (index: number, site: string, text: string) => ['mock', index, site, text];

  it('gives the count and the first example of each function', () => {
    const base = [answer(0, INPUTS, '1'), answer(0, 'validate', 'true'), answer(1, INPUTS, '2'), answer(1, 'validate', 'true')];
    const head = base.map((row) => (row[2] === 'validate' ? [...row.slice(0, 3), 'false'] : row));
    expect(explainType(base, head)).toEqual([
      {site: 'validate', count: 2, stream: 'mock', index: 0, input: '1', base: 'true', head: 'false'},
    ]);
  });

  it('skips the answers to an input that differs', () => {
    const base = [answer(0, INPUTS, '1'), answer(0, 'validate', 'true')];
    const head = [answer(0, INPUTS, '2'), answer(0, 'validate', 'false')];
    expect(explainType(base, head).map(({site}: {site: string}) => site)).toEqual([INPUTS]);
    const cause = explainType([...base, answer(1, 'validate', 'a')], [...head, answer(1, 'validate', 'b')]);
    expect(cause.map(({site}: {site: string}) => site)).toEqual([INPUTS, 'validate']);
  });

  it('shows an answer only one side gave', () => {
    const [found] = explainType([answer(0, 'validate', 'true')], []);
    expect(excerpts(found.base, found.head)).toEqual({base: 'true', head: '(no answer)'});
  });

  it('cuts long texts around the first difference', () => {
    const {base, head} = excerpts(`${'a'.repeat(500)}X${'b'.repeat(500)}`, `${'a'.repeat(500)}Y${'b'.repeat(500)}`);
    expect(base).toBe(`…${'a'.repeat(60)}X${'b'.repeat(59)}…`);
    expect(head).toBe(`…${'a'.repeat(60)}Y${'b'.repeat(59)}…`);
  });
});

describe('behaviour-compare: report and verdict', () => {
  const difference = {
    type: 't1',
    preset: 'data',
    source: '\ntype T = string;',
    sites: [
      {
        site: 'validate',
        variants: ['code', 'ts'],
        example: {count: 3, stream: 'mock', index: 0, input: '"a"', base: 'true', head: 'false'},
      },
    ],
  };
  const ran = {variants: 10, types: 400, calls: 7};

  it('names the type, the function, the variants, the value and both answers', () => {
    const text = describeDifferences([difference, {...difference, type: 't2'}], ['base', 'head'], 1);
    expect(text).toBe(`t1 (data)
    type T = string;
  validate: differs in code, ts
    3 answers, first for mock #0: "a"
    base: true
    head: false

… 1 more types`);
  });

  it('exits 0 on SAME and 1 on DIFFERENT', () => {
    expect(verdict({differences: [], ...ran})).toEqual({
      exitCode: 0,
      line: 'SAME: 400 types, 10 of 10 variants, 7 calls a side',
    });
    expect(verdict({differences: [difference], ...ran})).toEqual({
      exitCode: 1,
      line: 'DIFFERENT: 1 of 400 types, 10 of 10 variants, 7 calls a side',
    });
  });

  it('passes a change that is meant, and still says DIFFERENT', () => {
    const {exitCode, line} = verdict({differences: [difference], ...ran, accepted: true});
    expect(exitCode).toBe(0);
    expect(line).toMatch(/^DIFFERENT: 1 .*Accepted/);
  });
});
