// Each union member writes its own JSON; only a member colliding with another on its JSON kind is the
// `[index, value]` pair, fixed by the TYPE, not by the value:
//
//   no collision          ->  every member bare           {a:string} | {b:number}
//   Date beside a string  ->  the Date is [index, value]  {a:string} | Date | string
//
// A bare object a caller can hang an undeclared key on has no index to dispatch on, so each family picks the arm from
// the value's own shape. That is where the arms can drift apart.
//
// One row per union shape, every encode and decode function on the same value.

import {describe, expect, it} from 'vitest';
import {createJsonDecoderFn, createJsonEncoderFn, isParseValidationError, type InjectTypeFnArgs} from '../../src/index.ts';
import {getRTFunction} from '../../src/runtime/index.ts';

// mion's `clone` strategy decodes with `rjs`, which has no createX factory: it is recovered through
// the marker, the same wrapper shape the router's generated call site uses. The primitive takes a
// parsed value; parsing here makes it string-in like the factories, so one row feeds every decoder.
function cloneDecoder<T>(id?: InjectTypeFnArgs<T, 'restoreFromJsonClone'>) {
  const restore = getRTFunction<'restoreFromJsonClone'>(id);
  return (wire: string) => restore(JSON.parse(wire));
}
// The mutate decode, the one family that KEEPS undeclared keys on purpose.
function mutateDecoder<T>(id?: InjectTypeFnArgs<T, 'restoreFromJsonMutate'>) {
  const restore = getRTFunction<'restoreFromJsonMutate'>(id);
  return (wire: string) => restore(JSON.parse(wire));
}

type TwoObjects = {a: string} | {b: number};
type Discriminated = {k: 1; a: string} | {k: 2; b: number};
type ObjectOrPrimitive = {a: string} | number;
type ObjectInsideArray = {a: string}[] | number;
type BesidePair = {a: string} | Date | string;
type AllPaired = string[] | Set<string>;
type IndexSignatureMember = Record<string, number> | {a: string};

describe('every union decode answers the same', () => {
  // `removeUnknownKeys` is absent: it refuses object unions (unknown-keys-object-union) and must keep refusing, not quietly agree.
  const rows = {
    'two object members, bare wire': {
      clean: {a: 'x'},
      value: {a: 'x'},
      wide: {a: 'x', evil: 1},
      fns: () => ({
        cloneEncoder: createJsonEncoderFn<TwoObjects>(undefined, {strategy: 'clone'}),
        compactEncoder: createJsonEncoderFn<TwoObjects>(undefined, {strategy: 'compact'}),
        cloneDecoder: cloneDecoder<TwoObjects>(),
        cloneJsonDecoder: createJsonDecoderFn<TwoObjects>(undefined, {strategy: 'clone'}),
        compactDecoder: createJsonDecoderFn<TwoObjects>(undefined, {strategy: 'compact'}),
        mutateDecoder: mutateDecoder<TwoObjects>(),
      }),
    },
    'discriminated members, bare wire': {
      clean: {k: 1, a: 'x'},
      value: {k: 1, a: 'x'},
      wide: {k: 1, a: 'x', evil: 1},
      fns: () => ({
        cloneEncoder: createJsonEncoderFn<Discriminated>(undefined, {strategy: 'clone'}),
        compactEncoder: createJsonEncoderFn<Discriminated>(undefined, {strategy: 'compact'}),
        cloneDecoder: cloneDecoder<Discriminated>(),
        cloneJsonDecoder: createJsonDecoderFn<Discriminated>(undefined, {strategy: 'clone'}),
        compactDecoder: createJsonDecoderFn<Discriminated>(undefined, {strategy: 'compact'}),
        mutateDecoder: mutateDecoder<Discriminated>(),
      }),
    },
    'object beside a primitive, bare wire': {
      clean: {a: 'x'},
      value: {a: 'x'},
      wide: {a: 'x', evil: 1},
      fns: () => ({
        cloneEncoder: createJsonEncoderFn<ObjectOrPrimitive>(undefined, {strategy: 'clone'}),
        compactEncoder: createJsonEncoderFn<ObjectOrPrimitive>(undefined, {strategy: 'compact'}),
        cloneDecoder: cloneDecoder<ObjectOrPrimitive>(),
        cloneJsonDecoder: createJsonDecoderFn<ObjectOrPrimitive>(undefined, {strategy: 'clone'}),
        compactDecoder: createJsonDecoderFn<ObjectOrPrimitive>(undefined, {strategy: 'compact'}),
        mutateDecoder: mutateDecoder<ObjectOrPrimitive>(),
      }),
    },
    // No object member at all: an array is an ATOMIC member of the flat layout, so the object is
    // one level further down than any gate keyed on "has object members" can see.
    'object inside an array member, bare wire': {
      clean: [{a: 'x'}],
      value: [{a: 'x'}],
      wide: [{a: 'x', evil: 1}],
      fns: () => ({
        cloneEncoder: createJsonEncoderFn<ObjectInsideArray>(undefined, {strategy: 'clone'}),
        compactEncoder: createJsonEncoderFn<ObjectInsideArray>(undefined, {strategy: 'compact'}),
        cloneDecoder: cloneDecoder<ObjectInsideArray>(),
        cloneJsonDecoder: createJsonDecoderFn<ObjectInsideArray>(undefined, {strategy: 'clone'}),
        compactDecoder: createJsonDecoderFn<ObjectInsideArray>(undefined, {strategy: 'compact'}),
        mutateDecoder: mutateDecoder<ObjectInsideArray>(),
      }),
    },
    // The Date member collides with the string and is the pair; the object stays bare beside it.
    'object beside a paired member': {
      clean: {a: 'x'},
      value: {a: 'x'},
      wide: {a: 'x', evil: 1},
      fns: () => ({
        cloneEncoder: createJsonEncoderFn<BesidePair>(undefined, {strategy: 'clone'}),
        compactEncoder: createJsonEncoderFn<BesidePair>(undefined, {strategy: 'compact'}),
        cloneDecoder: cloneDecoder<BesidePair>(),
        cloneJsonDecoder: createJsonDecoderFn<BesidePair>(undefined, {strategy: 'clone'}),
        compactDecoder: createJsonDecoderFn<BesidePair>(undefined, {strategy: 'compact'}),
        mutateDecoder: mutateDecoder<BesidePair>(),
      }),
    },
  };

  // The first plain object of a wire tree, the one `plantIntoWire` writes into and the one a decoder
  // answers for. Compact pairs some of these shapes and writes others bare, and either way the
  // object is in there somewhere, so the test never assumes a layout.
  function firstObject(tree: unknown): Record<string, unknown> | null {
    if (Array.isArray(tree)) {
      for (const item of tree) {
        const found = firstObject(item);
        if (found) return found;
      }
      return null;
    }
    if (tree === null || typeof tree !== 'object') return null;
    return tree as Record<string, unknown>;
  }

  // Plant the undeclared key into an already-encoded wire. Each decoder is fed the wire ITS OWN
  // encoder writes.
  function plantIntoWire(wire: unknown): boolean {
    const host = firstObject(wire);
    if (!host) return false;
    host.evil = 1;
    return true;
  }

  const PAIRS = [
    ['cloneEncoder', 'cloneDecoder'],
    ['cloneEncoder', 'cloneJsonDecoder'],
    ['compactEncoder', 'compactDecoder'],
  ] as const;

  for (const [name, row] of Object.entries(rows)) {
    it(`deletes an undeclared key planted on the wire: ${name}`, () => {
      const fns = row.fns();
      for (const [encKey, decKey] of PAIRS) {
        const wire = JSON.parse(fns[encKey](structuredClone(row.value) as never) as string);
        if (!plantIntoWire(wire)) {
          // compact turns a nested object POSITIONAL, so that wire carries no keys at all and an
          // undeclared one cannot be expressed on it. Assert that rather than skipping quietly: a
          // wire that still has keys and refused the plant would be a hole in this test.
          expect(JSON.stringify(wire), `${encKey} wrote keys but nothing was planted`).not.toContain('":');
          continue;
        }
        expect(fns[decKey](JSON.stringify(wire)), `${encKey} -> ${decKey}`).toStrictEqual(row.clean);
      }
    });

    it(`drops an undeclared key on encode: ${name}`, () => {
      const fns = row.fns();
      for (const encKey of ['cloneEncoder', 'compactEncoder'] as const) {
        const clean = fns[encKey](structuredClone(row.value) as never) as string;
        expect(JSON.parse(fns[encKey](structuredClone(row.wide) as never) as string), encKey).toStrictEqual(JSON.parse(clean));
      }
    });

    it(`round-trips its own wire: ${name}`, () => {
      const fns = row.fns();
      for (const [encKey, decKey] of PAIRS) {
        const wire = fns[encKey](structuredClone(row.value) as never) as string;
        expect(fns[decKey](wire), `${encKey} -> ${decKey}`).toStrictEqual(row.clean);
      }
    });

    it(`the mutate decode keeps the key, which is its contract: ${name}`, () => {
      const fns = row.fns();
      const wire = JSON.parse(fns.cloneEncoder(structuredClone(row.wide) as never) as string);
      // The clone encoder already dropped it, so plant straight onto the wire to give mutate
      // something to keep.
      plantIntoWire(wire);
      const restored = fns.mutateDecoder(JSON.stringify(wire));
      const found = JSON.stringify(restored).includes('"evil"');
      expect(found, 'mutate must not strip').toBe(true);
    });
  }

  // An index-signature member declares every key union-wide: no family, encoders included, may drop `evil`.
  // Which member a key belongs to is validation's question, not a decoder's.
  it('keeps every key when a member carries an index signature', () => {
    const wide = {a: 'x', evil: 1};
    const wire = JSON.stringify(wide);
    // Each strategy is spelled at its own call site: the build reads it as a literal, and a variable
    // resolves to no strategy and falls back silently.
    const clone = createJsonEncoderFn<IndexSignatureMember>(undefined, {strategy: 'clone'})(structuredClone(wide)) as string;
    const compact = createJsonEncoderFn<IndexSignatureMember>(undefined, {strategy: 'compact'})(structuredClone(wide)) as string;
    expect(JSON.parse(clone), 'clone').toStrictEqual(wide);
    expect(JSON.parse(compact), 'compact').toStrictEqual(wide);
    expect(cloneDecoder<IndexSignatureMember>()(wire), 'rjs').toStrictEqual(wide);
    expect(createJsonDecoderFn<IndexSignatureMember>(undefined, {strategy: 'clone'})(wire), 'clone decoder').toStrictEqual(wide);
    expect(createJsonDecoderFn<IndexSignatureMember>(undefined, {strategy: 'compact'})(wire), 'compact').toStrictEqual(wide);
  });

  // Every attempt must throw the parse error with the SAME message; only agreement is pinned, so rewording stays cheap.
  function expectSameRefusal(attempts: Record<string, () => unknown>): void {
    const thrown = Object.entries(attempts).map(([name, run]) => {
      try {
        run();
        return {name, isParseError: false, message: 'DID NOT THROW'};
      } catch (err) {
        return {name, isParseError: isParseValidationError(err), message: (err as Error).message};
      }
    });
    for (const entry of thrown) expect(entry.isParseError, `${entry.name} must throw: ${entry.message}`).toBe(true);
    const first = thrown[0];
    for (const entry of thrown) expect(entry.message, `${entry.name} vs ${first.name}`).toBe(first.message);
  }

  // Every member of an array and a Set is the pair: a bare object is none, and nothing assumes an index for it. Every
  // decoder refuses, and refuses the SAME way.
  it('every decoder refuses a bare object where only pairs are written', () => {
    expectSameRefusal({
      cloneDecoder: () => cloneDecoder<AllPaired>()('{"a":"x"}'),
      cloneJsonDecoder: () => createJsonDecoderFn<AllPaired>(undefined, {strategy: 'clone'})('{"a":"x"}'),
      compactDecoder: () => createJsonDecoderFn<AllPaired>(undefined, {strategy: 'compact'})('{"a":"x"}'),
      mutateJsonDecoder: () => createJsonDecoderFn<AllPaired>(undefined, {strategy: 'mutate'})('{"a":"x"}'),
      mutateDecoder: () => mutateDecoder<AllPaired>()('{"a":"x"}'),
    });
  });

  // An index naming no member is refused the same way, so the guard is on the VALUE of the index,
  // not merely on the wire being a two-slot array.
  it('every decoder refuses an index that names no member', () => {
    expectSameRefusal({
      cloneDecoder: () => cloneDecoder<BesidePair>()('[99,{"a":"x"}]'),
      cloneJsonDecoder: () => createJsonDecoderFn<BesidePair>(undefined, {strategy: 'clone'})('[99,{"a":"x"}]'),
      compactDecoder: () => createJsonDecoderFn<BesidePair>(undefined, {strategy: 'compact'})('[99,{"a":"x"}]'),
      mutateDecoder: () => mutateDecoder<BesidePair>()('[99,{"a":"x"}]'),
    });
  });

  // The other direction: a union carrying nothing keyed must stay compiled away, so none of the
  // above was bought by making every union walk its members.
  it('leaves a union of primitives alone', () => {
    type Primitives = string | number;
    expect(createJsonDecoderFn<Primitives>(undefined, {strategy: 'clone'})('"hi"')).toBe('hi');
    expect(createJsonDecoderFn<Primitives>(undefined, {strategy: 'compact'})('"hi"')).toBe('hi');
    expect(cloneDecoder<Primitives>()('"hi"')).toBe('hi');
    expect(createJsonEncoderFn<Primitives>(undefined, {strategy: 'compact'})('hi')).toBe('"hi"');
  });
});
