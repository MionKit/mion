import {describe, expect, it} from 'vitest';
import {createParseFn, createRestoreFromJsonFn, createValidateFn, getRunTypeId} from '@mionjs/run-types';
import '@mionjs/run-types/formats';
import type * as TF from '@mionjs/run-types/formats';
import {assertParseMatchesOracle, createReferenceParse, expectValidationError} from './oracle.ts';

interface LinkedNode {
  value: number;
  createdAt: Date;
  next?: LinkedNode;
}

interface TreeNode {
  id: TF.String<{minLength: 2}>;
  count: bigint;
  children: TreeNode[];
}

interface MutualA {
  tag: 'a';
  name: string;
  b?: MutualB;
}

interface MutualB {
  tag: 'b';
  amount: number;
  a?: MutualA;
}

type NestedNums = number | NestedNums[];

type JsonValue = string | number | boolean | null | JsonValue[] | {[key: string]: JsonValue};

function buildTreeWire(depth: number, leafOverride?: Record<string, unknown>): Record<string, unknown> {
  if (depth === 0) {
    return leafOverride ?? {id: 'leaf', count: '5', children: []};
  }
  return {
    id: `n${depth}`,
    count: String(depth),
    children: [{id: `sib${depth}`, count: '0', children: []}, buildTreeWire(depth - 1, leafOverride)],
  };
}

describe('parse phase 5: recursive and mutually recursive types', () => {
  it('maintains static vs reflection getRunTypeId hash equivalence for recursive types', () => {
    const linkedSample = {value: 0, createdAt: new Date()} as LinkedNode;
    const treeSample = {id: 'seed' as TF.String<{minLength: 2}>, count: 0n, children: []} as TreeNode;
    const mutualSample = {tag: 'a', name: 'seed'} as MutualA;
    const jsonSample = null as JsonValue;

    expect(getRunTypeId<LinkedNode>()).toBe(getRunTypeId(linkedSample));
    expect(getRunTypeId<TreeNode>()).toBe(getRunTypeId(treeSample));
    expect(getRunTypeId<MutualA>()).toBe(getRunTypeId(mutualSample));
    expect(getRunTypeId<JsonValue>()).toBe(getRunTypeId(jsonSample));
  });

  describe('self-referential LinkedNode (static and reflection)', () => {
    const linkedOracle = createReferenceParse(createRestoreFromJsonFn<LinkedNode>(), createValidateFn<LinkedNode>());
    const validChain = {
      value: 1,
      createdAt: '2026-01-01T00:00:00.000Z',
      next: {
        value: 2,
        createdAt: '2026-01-02T00:00:00.000Z',
        next: {
          value: 3,
          createdAt: '2026-01-03T00:00:00.000Z',
        },
      },
    };
    const badTailDate = {
      value: 1,
      createdAt: '2026-01-01T00:00:00.000Z',
      next: {
        value: 2,
        createdAt: 'not-a-date',
      },
    };
    const withExtraKeys = {
      value: 1,
      createdAt: '2026-01-01T00:00:00.000Z',
      extra: 'drop',
      next: {
        value: 2,
        createdAt: '2026-01-02T00:00:00.000Z',
        nestedExtra: true,
      },
    };

    it('static createParseFn<LinkedNode>() matches oracle', () => {
      const parseLinked = createParseFn<LinkedNode>();
      for (const input of [validChain, badTailDate, withExtraKeys, null, {value: 'bad', createdAt: '2026-01-01T00:00:00.000Z'}]) {
        assertParseMatchesOracle(parseLinked, linkedOracle, input);
      }
      const parsed = parseLinked(validChain);
      expect(parsed.createdAt).toBeInstanceOf(Date);
      expect(parsed.next?.next?.createdAt).toBeInstanceOf(Date);
    });

    it('reflection createParseFn(sample) matches oracle', () => {
      const sample = {value: 0, createdAt: new Date()} as LinkedNode;
      const parseLinked = createParseFn(sample);
      for (const input of [validChain, badTailDate, withExtraKeys, null]) {
        assertParseMatchesOracle(parseLinked, linkedOracle, input);
      }
    });

    it('strict checkUnknowns rejects undeclared keys at depth', () => {
      const parseStrict = createParseFn<LinkedNode>(undefined, {checkUnknowns: true});
      const sample = {value: 0, createdAt: new Date()} as LinkedNode;
      const parseStrictRef = createParseFn(sample, {checkUnknowns: true});
      expect(parseStrict(validChain).next?.value).toBe(2);
      expect(parseStrictRef(validChain).next?.value).toBe(2);
      expectValidationError(parseStrict, withExtraKeys, 'never');
      expectValidationError(parseStrictRef, withExtraKeys, 'never');
    });
  });

  describe('deep TreeNode with wire decode & format errors at depth 5 (static and reflection)', () => {
    const treeOracle = createReferenceParse(createRestoreFromJsonFn<TreeNode>(), createValidateFn<TreeNode>());
    const validDepth5 = buildTreeWire(5);
    const wireErrorDepth5 = buildTreeWire(5, {id: 'leaf', count: 'not-a-bigint', children: []});
    const formatErrorDepth5 = buildTreeWire(5, {id: 'x', count: '5', children: []});
    const typeErrorDepth5 = buildTreeWire(5, {id: 'leaf', count: 5, children: []});

    it('static createParseFn<TreeNode>() matches oracle at depth 5', () => {
      const parseTree = createParseFn<TreeNode>();
      for (const input of [validDepth5, wireErrorDepth5, formatErrorDepth5, typeErrorDepth5, []]) {
        assertParseMatchesOracle(parseTree, treeOracle, input);
      }
      const parsed = parseTree(validDepth5);
      expect(parsed.count).toBe(5n);
      expect(parsed.children[1]?.children[1]?.children[1]?.children[1]?.children[1]?.id).toBe('leaf');
      expect(parsed.children[1]?.children[1]?.children[1]?.children[1]?.children[1]?.count).toBe(5n);
      expectValidationError(parseTree, wireErrorDepth5, 'bigint');
      expectValidationError(parseTree, formatErrorDepth5, 'stringFormat');
    });

    it('reflection createParseFn(sample) matches oracle at depth 5', () => {
      const sample = {id: 'seed' as TF.String<{minLength: 2}>, count: 0n, children: []} as TreeNode;
      const parseTree = createParseFn(sample);
      for (const input of [validDepth5, wireErrorDepth5, formatErrorDepth5, typeErrorDepth5]) {
        assertParseMatchesOracle(parseTree, treeOracle, input);
      }
    });
  });

  describe('mutually recursive MutualA <-> MutualB (static and reflection)', () => {
    const validMutual = {
      tag: 'a',
      name: 'root',
      b: {
        tag: 'b',
        amount: 10,
        a: {
          tag: 'a',
          name: 'mid',
          b: {tag: 'b', amount: 20},
        },
      },
    };
    const badDeepB = {
      tag: 'a',
      name: 'root',
      b: {
        tag: 'b',
        amount: 10,
        a: {
          tag: 'a',
          name: 'mid',
          b: {tag: 'b', amount: 'oops'},
        },
      },
    };
    const badDeepA = {
      tag: 'a',
      name: 'root',
      b: {
        tag: 'b',
        amount: 10,
        a: {tag: 'a', name: 42},
      },
    };

    it('static createParseFn<MutualA>() matches oracle', () => {
      const mutualOracle = createReferenceParse(createRestoreFromJsonFn<MutualA>(), createValidateFn<MutualA>());
      const parseMutual = createParseFn<MutualA>();
      for (const input of [validMutual, badDeepB, badDeepA, {tag: 'b', amount: 1}]) {
        assertParseMatchesOracle(parseMutual, mutualOracle, input);
      }
    });

    it('reflection createParseFn(sample) matches oracle', () => {
      const mutualOracle = createReferenceParse(createRestoreFromJsonFn<MutualA>(), createValidateFn<MutualA>());
      const sample = {tag: 'a', name: 'seed'} as MutualA;
      const parseMutual = createParseFn(sample);
      for (const input of [validMutual, badDeepB, badDeepA]) {
        assertParseMatchesOracle(parseMutual, mutualOracle, input);
      }
    });
  });

  describe('recursive array NestedNums & recursive union JsonValue (static and reflection)', () => {
    const nestedOracle = createReferenceParse(createRestoreFromJsonFn<NestedNums>(), createValidateFn<NestedNums>());
    const jsonOracle = createReferenceParse(createRestoreFromJsonFn<JsonValue>(), createValidateFn<JsonValue>());

    const nestedInputs: unknown[] = [1, [1, [2, [3, [4, [5]]]]], [], [1, ['bad']], [1, [NaN]]];
    const jsonInputs: unknown[] = [
      'hello',
      42,
      true,
      null,
      [1, 'two', false, null, {deep: [true, {nested: 'ok'}]}],
      {a: 1, b: [2, {c: null, d: 'end'}]},
      [1, {bad: undefined}],
      {bad: NaN},
      undefined,
    ];

    it('static createParseFn<NestedNums>() matches oracle', () => {
      const parseNested = createParseFn<NestedNums>();
      for (const input of nestedInputs) {
        assertParseMatchesOracle(parseNested, nestedOracle, input);
      }
    });

    it('reflection createParseFn(nestedSample) matches oracle', () => {
      const sample = 0 as NestedNums;
      const parseNested = createParseFn(sample);
      for (const input of nestedInputs) {
        assertParseMatchesOracle(parseNested, nestedOracle, input);
      }
    });

    it('static createParseFn<JsonValue>() matches oracle', () => {
      const parseJson = createParseFn<JsonValue>();
      for (const input of jsonInputs) {
        assertParseMatchesOracle(parseJson, jsonOracle, input);
      }
    });

    it('reflection createParseFn(jsonSample) matches oracle', () => {
      const sample = null as JsonValue;
      const parseJson = createParseFn(sample);
      for (const input of jsonInputs) {
        assertParseMatchesOracle(parseJson, jsonOracle, input);
      }
    });
  });
});
