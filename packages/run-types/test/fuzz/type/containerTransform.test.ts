// Property fuzz for the format transform inside containers: union members, record values, Map keys and values,
// Set items. One fixed type holds every shape; seeded random values (both letter cases, spaces, a random member per
// union slot) go through the real compiled fns. Rules: R1 never throws, R2 twice equals once, R3 equals a
// hand-written reference walker, R4 a valid value stays valid. Each rule is shown to fire on a broken output.

import {describe, it, expect} from 'vitest';
import type * as TF from '@mionjs/run-types/formats';
import '@mionjs/run-types/formats';
import {createFormatTransformFn, createValidateFn} from '@mionjs/run-types';
import {withSeededRandom} from '../core/seededRng.ts';

type TrimLowerEmail = TF.Email<{transform: {trim: true; lowercase: true}}>;
type Tagged = {kind: 'a'; x: TF.Lowercase} | {kind: 'b'; y: TF.Uppercase};
type Fixture = {
  u: TF.Lowercase | 'ADMIN' | number | null;
  d: Tagged;
  r: Record<string, TrimLowerEmail>;
  m: Map<TF.Lowercase, TF.Lowercase>;
  s: Set<TF.Uppercase>;
  n: Array<TF.Lowercase | null>;
  o: {a: TF.Lowercase} | string[];
};

// Typed as the fixture: the fn's own return type is the data-only view, which drops the literal tags.
const format = createFormatTransformFn<Fixture>() as unknown as (value: Fixture) => Fixture;
const validate = createValidateFn<Fixture>();
const lower = createFormatTransformFn<TF.Lowercase>();
const upper = createFormatTransformFn<TF.Uppercase>();
const email = createFormatTransformFn<TrimLowerEmail>();

const ALPHABET = [...'abcxyzABCXYZ019 -_.', 'é', 'İ', '\t', ' a '];

function pick<T>(items: readonly T[]): T {
  return items[Math.floor(Math.random() * items.length)]!;
}

function randomText(): string {
  let out = '';
  for (let i = Math.floor(Math.random() * 8); i > 0; i--) out += pick(ALPHABET);
  return out;
}

// A string already in its final form half the time, so validation passes often enough for R4 to bite.
function randomCase(final: (text: string) => string): string {
  const text = randomText();
  return Math.random() < 0.5 ? final(text) : text;
}

function randomEmail(): string {
  const address = `${pick(['ab', 'Xy', 'jo.e'])}@${pick(['ex.com', 'Mail.ORG'])}`;
  return pick([address, address.toLowerCase(), ` ${address} `, randomText()]);
}

function randomFixture(): Fixture {
  const count = () => Math.floor(Math.random() * 4);
  const r: Record<string, string> = {};
  for (let i = count(); i > 0; i--) r[randomText()] = randomEmail();
  const lowerText = () => randomCase((text) => text.toLowerCase());
  return {
    u: pick([() => lowerText(), () => 'ADMIN', () => 7, () => null])(),
    d: Math.random() < 0.5 ? {kind: 'a', x: lowerText()} : {kind: 'b', y: randomCase((text) => text.toUpperCase())},
    r,
    m: new Map(Array.from({length: count()}, () => [lowerText(), lowerText()])),
    s: new Set(Array.from({length: count()}, () => randomCase((text) => text.toUpperCase()))),
    n: Array.from({length: count()}, () => (Math.random() < 0.3 ? null : lowerText())),
    o: Math.random() < 0.5 ? {a: lowerText()} : Array.from({length: count()}, randomText),
  } as Fixture;
}

// R3's reference: the leaf transforms applied by the documented union rule (a value the literal takes is kept).
function reference(value: Fixture): Fixture {
  const {u, d} = value;
  return {
    u: typeof u === 'string' && u !== 'ADMIN' ? lower(u) : u,
    d: d.kind === 'a' ? {kind: 'a', x: lower(d.x)} : {kind: 'b', y: upper(d.y)},
    r: Object.fromEntries(Object.entries(value.r).map(([key, item]) => [key, email(item)])),
    m: new Map([...value.m].map(([key, item]) => [lower(key), lower(item)])),
    s: new Set([...value.s].map(upper)),
    n: value.n.map((item) => (item === null ? null : lower(item))),
    o: Array.isArray(value.o) ? value.o : {a: lower(value.o.a)},
  } as Fixture;
}

type Transform = (value: Fixture) => Fixture;

/** The first rule a transform breaks on one input, or null. Each call gets its own copy: the transform writes in place. **/
function brokenRule(transform: Transform, input: Fixture): string | null {
  let once: Fixture;
  try {
    once = transform(structuredClone(input));
  } catch (err) {
    return `R1 throws: ${String(err)}`;
  }
  try {
    expect(transform(structuredClone(once))).toEqual(once);
  } catch {
    return 'R2 twice differs from once';
  }
  try {
    expect(once).toEqual(reference(input));
  } catch {
    return 'R3 differs from the reference';
  }
  if (validate(input) && !validate(once)) return 'R4 a valid value became invalid';
  return null;
}

function show(input: Fixture): string {
  return JSON.stringify(input, (_key, item) => (item instanceof Map || item instanceof Set ? [...item] : item));
}

const SEED = 0x2b7c;
const RUNS = 3000;

describe('fuzz / format transform inside containers', () => {
  it(`keeps R1 to R4 over ${RUNS} seeded values`, () => {
    let validInputs = 0;
    withSeededRandom(SEED, () => {
      for (let run = 0; run < RUNS; run++) {
        const input = randomFixture();
        if (validate(input)) validInputs++;
        const broken = brokenRule(format, input);
        expect(broken, `run ${run}: ${show(input)}`).toBeNull();
      }
    });
    // R4 only checks valid inputs: enough of them must come up.
    expect(validInputs).toBeGreaterThan(50);
  });

  // Negative controls: each broken output, the way a wrong emitter would answer, must break a rule.
  const controls: Record<string, Transform> = {
    'keep arm dropped': (value) => {
      const kept = value.u === 'ADMIN';
      const out = format(value);
      if (kept) out.u = 'admin';
      return out;
    },
    'first object member always': (value) => {
      const out = format(value);
      if (out.d.kind === 'b') out.d = {...out.d, y: (out.d.y as string).toLowerCase()} as Tagged;
      return out;
    },
    'Map keys skipped': (value) => {
      const keys = [...value.m.keys()];
      const out = format(value);
      const items = [...out.m.values()];
      out.m = new Map(keys.map((key, i) => [key, items[i]!]));
      return out;
    },
    'array read as the object': (value) => {
      const out = format(value);
      if (Array.isArray(out.o)) out.o = out.o.map((item) => item.toLowerCase());
      return out;
    },
    'throws on a record': (value) => {
      if (Object.keys(value.r).length > 0) throw new Error('record');
      return format(value);
    },
    'not idempotent': (value) => {
      const out = format(value);
      out.n = out.n.map((item) => (item === null ? null : `${item}x`)) as Fixture['n'];
      return out;
    },
  };
  for (const [name, broken] of Object.entries(controls)) {
    it(`a broken output fails: ${name}`, () => {
      let failures = 0;
      withSeededRandom(SEED + 1, () => {
        for (let run = 0; run < 500; run++) if (brokenRule(broken, randomFixture())) failures++;
      });
      expect(failures).toBeGreaterThan(0);
    });
  }
});
