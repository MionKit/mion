import {describe, it, expect} from 'vitest';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {expectKindRows, kindSample} from '../../util/kindRows.ts';
import {
  invalidValueVisitor,
  mutationTargetVisitor,
  collectMutationTargets,
  mutateToInvalid,
  applyMutation,
  type InvalidValue,
  type MutationTarget,
} from './invalidValue.ts';

// --- tiny RunType builders (hand-built graphs; no Go binary needed) ---
let counter = 0;
const node = (kind: number, extra: Record<string, unknown> = {}): RunType =>
  ({id: 'n' + counter++, kind, ...extra}) as unknown as RunType;
const str = (): RunType => node(RunTypeKind.string);
const num = (): RunType => node(RunTypeKind.number);
const bool = (): RunType => node(RunTypeKind.boolean);
const anyN = (): RunType => node(RunTypeKind.any);
const literal = (value: unknown): RunType => node(RunTypeKind.literal, {literal: value});
const prop = (name: string, child: RunType, optional = false): RunType => node(RunTypeKind.property, {name, child, optional});
const obj = (...props: RunType[]): RunType => node(RunTypeKind.objectLiteral, {children: props});
const arr = (child: RunType): RunType => node(RunTypeKind.array, {child});
const tuple = (...members: RunType[]): RunType =>
  node(RunTypeKind.tuple, {children: members.map((m) => node(RunTypeKind.tupleMember, {child: m}))});
const union = (...children: RunType[]): RunType => node(RunTypeKind.union, {children});

describe('fuzz / invalidValueVisitor', () => {
  it('produces a disjoint-typed, provably-invalid value per atomic kind', () => {
    expect(typeof invalidValueVisitor(str()).value).not.toBe('string');
    expect(typeof invalidValueVisitor(num()).value).not.toBe('number');
    expect(typeof invalidValueVisitor(bool()).value).not.toBe('boolean');
    expect(typeof invalidValueVisitor(node(RunTypeKind.bigint)).value).not.toBe('bigint');
    expect(typeof invalidValueVisitor(node(RunTypeKind.symbol)).value).not.toBe('symbol');
    for (const k of [RunTypeKind.string, RunTypeKind.number, RunTypeKind.boolean, RunTypeKind.bigint]) {
      expect(invalidValueVisitor(node(k)).proven).toBe(true);
    }
  });

  it('cannot prove an invalid value for any / unknown', () => {
    expect(invalidValueVisitor(anyN()).proven).toBe(false);
    expect(invalidValueVisitor(node(RunTypeKind.unknown)).proven).toBe(false);
  });

  it('mutates a literal to a different value of changed type/value', () => {
    expect(invalidValueVisitor(literal('x')).value).not.toBe('x');
    expect(invalidValueVisitor(literal(5)).value).not.toBe(5);
    expect(invalidValueVisitor(literal(true)).value).toBe(false);
    expect(invalidValueVisitor(literal('x')).proven).toBe(true);
  });

  it('produces a value outside the enum set', () => {
    const enumNode = node(RunTypeKind.enum, {values: ['RED', 'GREEN', 'BLUE']});
    const {value, proven} = invalidValueVisitor(enumNode);
    expect(proven).toBe(true);
    expect(['RED', 'GREEN', 'BLUE']).not.toContain(value);
  });
});

describe('fuzz / collectMutationTargets', () => {
  it('finds every required object property as a target', () => {
    const schema = obj(prop('a', str()), prop('b', num()));
    const targets = collectMutationTargets(schema, {a: 'hello', b: 7});
    const paths = targets.map((t) => t.path.join('.'));
    expect(paths.sort()).toEqual(['a', 'b']);
  });

  it('descends into array elements present in the value', () => {
    const schema = obj(prop('list', arr(str())));
    const targets = collectMutationTargets(schema, {list: ['a', 'b']});
    const paths = targets.map((t) => t.path.join('.')).sort();
    expect(paths).toEqual(['list.0', 'list.1']);
  });

  it('descends into fixed tuple members', () => {
    const schema = tuple(str(), num());
    const targets = collectMutationTargets(schema, ['x', 3]);
    expect(targets.map((t) => t.path.join('.')).sort()).toEqual(['0', '1']);
  });

  it('never targets positions governed by a union (could re-accept)', () => {
    const schema = obj(prop('u', union(str(), num())));
    expect(collectMutationTargets(schema, {u: 'hello'})).toHaveLength(0);
  });

  it('never targets positions governed by any (accepts everything)', () => {
    const schema = obj(prop('x', anyN()));
    expect(collectMutationTargets(schema, {x: 5})).toHaveLength(0);
  });

  it('skips optional properties the mock omitted (undefined slot)', () => {
    const schema = obj(prop('a', str()), prop('b', num(), true));
    const targets = collectMutationTargets(schema, {a: 'hi', b: undefined});
    expect(targets.map((t) => t.path.join('.'))).toEqual(['a']);
  });
});

describe('fuzz / mutateToInvalid', () => {
  it('corrupts exactly one position and leaves the original untouched', () => {
    const schema = obj(prop('a', str()), prop('b', num()));
    const original = {a: 'hello', b: 7};
    const result = mutateToInvalid(schema, original, mulberry(1));
    expect(result).not.toBeNull();
    expect(original).toEqual({a: 'hello', b: 7}); // immutability
    const mutated = result!.value as Record<string, unknown>;
    const path = result!.target.path[0] as 'a' | 'b';
    // the corrupted field now holds a wrong-typed value
    if (path === 'a') expect(typeof mutated.a).not.toBe('string');
    if (path === 'b') expect(typeof mutated.b).not.toBe('number');
  });

  it('falls back to whole-value replacement when no deep target exists', () => {
    // object whose only property is `any` → no descendable target, but the
    // root objectLiteral itself is provably invalidatable (replace with 42).
    const schema = obj(prop('x', anyN()));
    const result = mutateToInvalid(schema, {x: 5}, mulberry(2));
    expect(result).not.toBeNull();
    expect(result!.target.path).toEqual([]);
    expect(typeof result!.value).not.toBe('object');
  });

  it('returns null when invalidity cannot be proven (any root)', () => {
    expect(mutateToInvalid(anyN(), 'anything', mulberry(3))).toBeNull();
  });

  it('returns null for an unconstrained union root', () => {
    expect(mutateToInvalid(union(str(), num()), 'hello', mulberry(4))).toBeNull();
  });
});

describe('fuzz / applyMutation', () => {
  it('deep-clones the spine without mutating the input', () => {
    const original = {outer: {inner: ['a', 'b']}};
    const mutated = applyMutation(original, ['outer', 'inner', 1], 999) as typeof original;
    expect(original.outer.inner[1]).toBe('b');
    expect(mutated.outer.inner[1]).toBe(999);
    expect(mutated.outer).not.toBe(original.outer); // spine cloned
  });

  it('replaces the whole value for an empty path', () => {
    expect(applyMutation({a: 1}, [], 42)).toBe(42);
  });
});

// local deterministic RNG so target selection is reproducible in tests
function mulberry(seed: number): () => number {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) | 0;
    let t = Math.imul(state ^ (state >>> 15), 1 | state);
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t;
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

describe('invalidValueVisitor every kind has a row', () => {
  const is = (value: unknown) => ({is: {value, proven: true}});
  it('answers every kind with a wrong value, proven where the validator never accepts it', () => {
    expectKindRows<InvalidValue>(
      [
        {kinds: ['never', 'null', 'undefined', 'void'], ...is(0)},
        // property-like kinds answer for their string child
        {kinds: ['string', 'templateLiteral', 'bigint', 'property', 'propertySignature', 'parameter', 'tupleMember'], ...is(123)},
        {kinds: ['number'], ...is('not-a-number')},
        {kinds: ['boolean'], ...is('not-a-boolean')},
        {kinds: ['symbol'], ...is('not-a-symbol')},
        {kinds: ['regexp'], ...is('not-a-regexp')},
        {kinds: ['object', 'array', 'tuple', 'rest', 'objectLiteral', 'intersection', 'indexSignature', 'class'], ...is(42)},
        {kinds: ['literal'], ...is('a\u0000__fuzz')},
        {kinds: ['enum'], ...is('__fuzz_not_in_enum__')},
        // a catch-all or a kind with no data value: a fresh symbol, never proven
        {
          kinds: ['any', 'unknown', 'union', 'method', 'function', 'promise', 'typeParameter', 'enumMember'],
          check: (answer) => !answer.proven && typeof answer.value === 'symbol',
        },
        {
          kinds: ['methodSignature', 'infer', 'callSignature', 'ref'],
          check: (answer) => !answer.proven && typeof answer.value === 'symbol',
        },
      ],
      (rt) => invalidValueVisitor(rt)
    );
  });
  it('answers the literal, enum, class and member sub-shapes', () => {
    expect(invalidValueVisitor(literal(5))).toEqual({value: 6, proven: true});
    expect(invalidValueVisitor(literal(10n))).toEqual({value: 11n, proven: true});
    expect(invalidValueVisitor(literal(null))).toEqual({value: 0, proven: true});
    expect(invalidValueVisitor(node(RunTypeKind.enum, {values: []})).proven).toBe(true);
    expect(invalidValueVisitor(node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable})).proven).toBe(false);
    expect(invalidValueVisitor(node(RunTypeKind.class, {subKind: RunTypeSubKind.date}))).toEqual({value: 42, proven: true});
    expect(invalidValueVisitor(node(RunTypeKind.property, {name: 'a'})).proven).toBe(false);
  });
});

describe('mutationTargetVisitor every kind has a row', () => {
  const run = (rt: RunType, name: RunTypeKindName): MutationTarget[] => {
    const out: MutationTarget[] = [];
    mutationTargetVisitor(rt, kindSample(name), [], out);
    return out;
  };
  const stringAt = (path: Array<string | number>) => ({is: [{path, value: 123, kind: RunTypeKind.string}]});
  it('answers every kind: members and items it descends, a root target for a provable leaf, nothing elsewhere', () => {
    expectKindRows<MutationTarget[]>(
      [
        {kinds: ['objectLiteral', 'class'], ...stringAt(['a'])},
        {kinds: ['array', 'tuple'], ...stringAt([0])},
        {kinds: ['property', 'propertySignature', 'parameter', 'tupleMember'], ...stringAt([])},
        {
          kinds: ['never', 'void', 'object', 'string', 'number', 'boolean', 'symbol', 'bigint', 'null', 'undefined'],
          check: (out, rt) => out.length === 1 && out[0].path.length === 0 && out[0].kind === rt.kind,
        },
        {
          kinds: ['regexp', 'literal', 'templateLiteral', 'enum', 'rest'],
          check: (out, rt) => out.length === 1 && out[0].path.length === 0 && out[0].kind === rt.kind,
        },
        // catch-alls it must not descend, kinds with no provable wrong value, and an intersection: the wire never
        // carries one, and its children are member types, not properties, so it finds no member to corrupt
        {kinds: ['union', 'any', 'unknown', 'indexSignature', 'promise', 'function', 'method', 'methodSignature'], is: []},
        {kinds: ['callSignature', 'typeParameter', 'infer', 'enumMember', 'ref', 'intersection'], is: []},
      ],
      run
    );
  });
  it('answers the class, tuple and value sub-shapes', () => {
    const dateTargets: MutationTarget[] = [];
    mutationTargetVisitor(node(RunTypeKind.class, {subKind: RunTypeSubKind.date}), new Date(0), [], dateTargets);
    expect(dateTargets).toEqual([{path: [], value: 42, kind: RunTypeKind.class}]);
    const opaque: MutationTarget[] = [];
    mutationTargetVisitor(node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable}), {}, [], opaque);
    expect(opaque).toEqual([]);
    const withRest = node(RunTypeKind.tuple, {
      children: [node(RunTypeKind.tupleMember, {child: str()}), node(RunTypeKind.rest, {child: str()})],
    });
    expect(collectMutationTargets(withRest, ['a', 'b', 'c']).map((t) => t.path)).toEqual([[0]]);
    expect(collectMutationTargets(arr(str()), 'not an array')).toEqual([]);
  });
});
