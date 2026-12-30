// The base and the head run in two processes, so every type and value must come out the same twice.

import {mkdtempSync, readdirSync, rmSync} from 'node:fs';
import {tmpdir} from 'node:os';
import path from 'node:path';
import {describe, expect, it} from 'vitest';
import {MockRandom} from '../../../src/mocking/mockRandom.ts';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind} from '../../../src/go-generated/runTypeKind.generated.ts';
import {planCorpus, writeCorpus, type CorpusType} from './corpus.ts';
import {encodeInput} from './encodeResult.ts';
import {NO_VALUE, pumpStream, textStreams, valueStreams, type Subject} from './inputStreams.ts';
import {tieValue} from './tiedValue.ts';

const node = (kind: number, extra: object): RunType => ({id: `n${kind}`, kind, ...extra}) as unknown as RunType;
const property = (name: string, child: RunType): RunType => node(RunTypeKind.property, {name, child});
const text = node(RunTypeKind.string, {});
const leaf = node(RunTypeKind.objectLiteral, {children: [property('name', text)]});
/** `{left: Leaf; right: Leaf; list: Leaf[]}` **/
const pair = node(RunTypeKind.objectLiteral, {
  children: [property('left', leaf), property('right', leaf), property('list', node(RunTypeKind.array, {child: leaf}))],
});
/** `Node = {name: string; next?: Node}` **/
const linked = node(RunTypeKind.objectLiteral, {children: [property('name', text)]});
linked.children!.push(node(RunTypeKind.property, {name: 'next', child: linked, optional: true}));

const drawn = (id: string): CorpusType => planCorpus(7, 40).find((type) => type.id === id)!;

describe('behaviour corpus', () => {
  it('draws the same types twice, and keeps the types of a shorter corpus', () => {
    const sources = (count: number, seed = 7) => planCorpus(seed, count).map(({id, source}) => `${id} ${source}`);
    expect(sources(40)).toEqual(sources(40));
    expect(sources(40).slice(0, sources(20).length)).toEqual(sources(20));
    expect(sources(40, 8)).not.toEqual(sources(40));
  });

  it('holds every preset, and gives each type its own id', () => {
    const types = planCorpus(7, 10);
    expect(new Set(types.map(({preset}) => preset))).toEqual(
      new Set(['fixed', 'format', 'wild', 'data', 'nondata', 'structural', 'recursive'])
    );
    expect(new Set(types.map(({id}) => id)).size).toBe(types.length);
  });

  it('leaves out a type TypeScript refuses, and says why', () => {
    const dir = mkdtempSync(path.join(tmpdir(), 'behaviour-corpus-'));
    try {
      const type = (id: string, source: string): CorpusType => ({id, preset: 'fixed', source});
      const {kept, invalid} = writeCorpus(dir, [type('good', 'type T = string;'), type('bad', 'type T = Missing;')]);
      expect(kept.map(({id}) => id)).toEqual(['good']);
      expect([...invalid.keys()]).toEqual(['bad']);
      expect(invalid.get('bad')).toContain('Missing');
      expect(readdirSync(path.join(dir, 'src'))).toEqual(['good.ts']);
    } finally {
      rmSync(dir, {recursive: true, force: true});
    }
  }, 60_000);
});

describe('behaviour values', () => {
  const subject = (runType: RunType, type: CorpusType): Subject => ({
    id: type.id,
    seed: 7,
    gen: type.gen,
    runType,
    mock: (options) => {
      const random = new MockRandom(options.mock?.seed);
      return runType === text ? random.string(8) : {name: random.string(5), next: {name: random.string(5)}};
    },
    fixedTuples: false,
  });

  it('builds the same values twice', () => {
    const build = () =>
      valueStreams(subject(linked, drawn('t1'))).flatMap((stream) =>
        Array.from({length: stream.count}, (_, index) => {
          const value = stream.build(index);
          return `${stream.name} ${index} ${value === NO_VALUE ? 'no value' : encodeInput(value).text}`;
        })
      );
    const names = valueStreams(subject(linked, drawn('t1'))).map(({name}) => name);
    expect(names.sort()).toEqual(
      [
        'corrupt',
        'cycle',
        'extras',
        'hidden',
        'invalid',
        'junk',
        'mock',
        'mockData',
        'mockFull',
        'model',
        'planted',
        'shared',
      ].sort()
    );
    expect(build()).toEqual(build());
  });

  it('builds the same texts twice, attacks included', () => {
    const type = planCorpus(7, 1).find(({id}) => id === 'format_email')!;
    const build = () => textStreams(subject(text, type), [1n, 'a'], '"a@b.co"');
    expect(build().map(({name}) => name)).toEqual(['json', 'text', 'hostile']);
    expect(build()).toEqual(build());
    const pumps = () =>
      Array.from({length: pumpStream(subject(text, type))!.count}, (_, at) => pumpStream(subject(text, type))!.build(at));
    expect(pumps()).toEqual(pumps());
    expect(pumpStream(subject(linked, drawn('t1')))).toBeNull();
  });

  it('keeps going for a type with no mock and no RunType', () => {
    const streams = valueStreams({id: 'x', seed: 7, fixedTuples: false});
    expect(streams.map(({name}) => name)).toEqual(['junk']);
  });
});

describe('tieValue', () => {
  const first = () => 0;

  it('puts one object at two places that hold the same type', () => {
    const value = {left: {name: 'a'}, right: {name: 'b'}, list: [{name: 'c'}]};
    const shared = tieValue(pair, value, 'shared', first) as typeof value;
    expect(shared.right).toBe(shared.left);
    expect(value.right).toEqual({name: 'b'});
  });

  it('puts an object inside itself', () => {
    const value = {name: 'a', next: {name: 'b'}};
    const cycle = tieValue(linked, value, 'cycle', first) as {next: unknown};
    expect(cycle.next).toBe(cycle);
    expect(tieValue(linked, value, 'shared', first)).toBeNull();
  });

  it('answers null when no two places hold one type', () => {
    expect(tieValue(leaf, {name: 'a'}, 'shared', first)).toBeNull();
    expect(tieValue(pair, {left: {name: 'a'}}, 'cycle', first)).toBeNull();
  });
});
