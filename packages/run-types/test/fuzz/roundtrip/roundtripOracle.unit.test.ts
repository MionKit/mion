// Pins why RT-AGREE re-encodes through compact too: a loss clone and mutate share shows only against the compact wire.

import {describe, it, expect} from 'vitest';
import {checkRoundtrip, lostKey, type RoundtripViolation} from './roundtripOracle.ts';
import type {CompiledCodecs, WiredCodec} from './roundtripHarness.ts';
import type {GeneratedType, TypeShape} from '../core/typeGen.ts';

type Pair = {a: number; b?: number};

// A keyed lane whose encoder forgets `b`, the loss under test.
const lossyKeyed: WiredCodec = {
  encode: (value) => JSON.stringify({a: (value as Pair).a}),
  decode: (wire) => JSON.parse(wire),
};
const positional: WiredCodec = {
  encode: (value) => JSON.stringify([(value as Pair).a, (value as Pair).b ?? null]),
  decode: (wire) => {
    const [a, b] = JSON.parse(wire) as [number, number | null];
    return b === null ? {a} : {a, b};
  },
};

function compiled(
  codecs: CompiledCodecs['codecs'],
  gen: GeneratedType = {decls: [], root: {kind: 'object', props: []}},
  fixedTuples = false
): CompiledCodecs {
  return {
    gen,
    fixedTuples,
    title: 'stub',
    source: '',
    diagnostics: [],
    errorDiagnostics: [],
    warningDiagnostics: [],
    fnSiteCount: 0,
    validate: () => true,
    codecs,
    wireErrors: {},
  };
}

function agreeViolations(codecs: CompiledCodecs['codecs']): RoundtripViolation[] {
  const out: RoundtripViolation[] = [];
  checkRoundtrip(compiled(codecs), {a: 1, b: 2}, 1, out);
  return out.filter((violation) => violation.oracle === 'RT-AGREE');
}

describe('RT-AGREE reference encoders', () => {
  it('a loss clone and mutate share is caught by the compact reference', () => {
    const violations = agreeViolations({clone: lossyKeyed, mutate: lossyKeyed, compact: positional});
    expect(violations.length).toBeGreaterThan(0);
    expect(violations.every((violation) => violation.message.includes('disagrees with compact'))).toBe(true);
  });

  it('without the compact lane the same loss goes unseen', () => {
    expect(agreeViolations({clone: lossyKeyed, mutate: lossyKeyed})).toEqual([]);
  });
});

describe('RT-KEEPS', () => {
  it('flags a key that every lane loses', () => {
    const out: RoundtripViolation[] = [];
    checkRoundtrip(compiled({clone: lossyKeyed, mutate: lossyKeyed, compact: lossyKeyed}), {a: 1, b: 2}, 1, out);
    expect(out.filter((violation) => violation.oracle === 'RT-KEEPS').map((violation) => violation.lane)).toEqual([
      'clone',
      'mutate',
      'compact',
    ]);
  });

  it('finds a nested key, and takes a left out `undefined` and a Date read as text', () => {
    expect(lostKey({a: [{b: 1, c: 2}]}, {a: [{b: 1}]})).toBe('$.a.0.c');
    expect(lostKey({a: undefined, b: new Date(0)}, {b: '1970-01-01T00:00:00.000Z'})).toBeNull();
  });
});

describe('tuple checks', () => {
  const str: TypeShape = {kind: 'string'};
  const pairGen: GeneratedType = {decls: [], root: {kind: 'tuple', elems: [str, str], optionalFrom: 1}};
  // the fixed form: a missing optional item is its absent marker 0
  const fixed: WiredCodec = {
    encode: (value) => JSON.stringify([(value as string[])[0], (value as string[])[1] ?? 0]),
    decode: (wire) => (JSON.parse(wire) as unknown[]).map((item) => (item === 0 ? undefined : item)),
  };
  const short: WiredCodec = {encode: (value) => JSON.stringify(value), decode: (wire) => JSON.parse(wire)};

  function tupleViolations(codec: WiredCodec, fixedTuples: boolean): RoundtripViolation[] {
    const out: RoundtripViolation[] = [];
    checkRoundtrip(compiled({clone: codec, mutate: codec, compact: codec}, pairGen, fixedTuples), ['a'], 1, out);
    return out;
  }

  it('fixedTuples: RT-TUPLE flags a wire shorter than the fixed length', () => {
    expect(tupleViolations(short, true).map((violation) => violation.oracle)).toContain('RT-TUPLE');
  });

  it('without fixedTuples the short tuple is the wire, and RT-TUPLE flags the full one', () => {
    expect(tupleViolations(short, false)).toEqual([]);
    expect(tupleViolations(fixed, false).map((violation) => violation.oracle)).toContain('RT-TUPLE');
  });

  it('a decoded `undefined` item equals a missing one, so the fixed form passes', () => {
    expect(tupleViolations(fixed, true)).toEqual([]);
  });

  it('RT-VALIDATE flags an unread `null`, unless the item holds it', () => {
    for (const holdsNull of [false, true]) {
      const out: RoundtripViolation[] = [];
      const target = compiled({clone: short, mutate: short, compact: short}, pairGen, false);
      target.validate = (value) => holdsNull || (value as unknown[])[1] !== null;
      checkRoundtrip(target, ['a', undefined], 1, out);
      expect(out.some((violation) => violation.oracle === 'RT-VALIDATE')).toBe(!holdsNull);
      if (holdsNull) expect(out).toEqual([]);
    }
  });

  it('RT-NATIVE flags a decoder that drops a `null` the item holds', () => {
    const dropsNull: WiredCodec = {
      encode: (value) => JSON.stringify(value),
      decode: (wire) => (JSON.parse(wire) as unknown[]).map((item) => item ?? undefined),
    };
    const out: RoundtripViolation[] = [];
    checkRoundtrip(compiled({clone: dropsNull, mutate: dropsNull, compact: dropsNull}, pairGen, false), ['a', null], 1, out);
    expect(out.map((violation) => violation.oracle)).toContain('RT-NATIVE');
  });
});
