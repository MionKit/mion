import {describe, expect, it} from 'vitest';
import {
  type CircularPath,
  CircularReferenceError,
  createJsonEncoderFn,
  createParseFn,
  createRestoreFromJsonFn,
  createValidateFn,
  getRunTypeId,
} from '@mionjs/run-types';
import {assertParseMatchesOracle, createReferenceParse, encodeToWire, expectValidationError} from './oracle.ts';

interface LinkedNode {
  name: string;
  next?: LinkedNode;
}

interface TreeNode {
  label: string;
  children: TreeNode[];
}

interface MutualA {
  name: string;
  b?: MutualB;
}

interface MutualB {
  count: number;
  a?: MutualA;
}

interface SetNode {
  id: number;
  kids: Set<SetNode>;
}

interface MapNode {
  id: number;
  byKey: Map<string, MapNode>;
}

interface MapKeyNode {
  id: number;
  byNode: Map<MapKeyNode, string>;
}

interface PlainAcyclic {
  name: string;
  count: number;
}

type JsonValue = string | number | boolean | null | JsonValue[] | {[key: string]: JsonValue};

function expectCircularError(fn: (v: unknown) => unknown, input: unknown, expectedPath: CircularPath): void {
  try {
    fn(input);
    expect.unreachable('expected CircularReferenceError');
  } catch (err) {
    expect(err instanceof CircularReferenceError).toBe(true);
    expect((err as CircularReferenceError).path).toEqual(expectedPath);
  }
}

describe('parse phase 5: {rejectCircularRefs: true} circular reference guard', () => {
  it('maintains static vs reflection getRunTypeId hash equivalence', () => {
    const linkedSample = {name: 'seed'} as LinkedNode;
    const setSample = {id: 0, kids: new Set<SetNode>()} as SetNode;
    const mapSample = {id: 0, byKey: new Map<string, MapNode>()} as MapNode;
    expect(getRunTypeId<LinkedNode>()).toBe(getRunTypeId(linkedSample));
    expect(getRunTypeId<SetNode>()).toBe(getRunTypeId(setSample));
    expect(getRunTypeId<MapNode>()).toBe(getRunTypeId(mapSample));
  });

  describe('self-referential and deep linked list cycles (static and reflection)', () => {
    const linkedOracle = createReferenceParse(createRestoreFromJsonFn<LinkedNode>(), createValidateFn<LinkedNode>());

    const makeDirectCycle = () => {
      const node: Record<string, unknown> = {name: 'self'};
      node.next = node;
      return node;
    };

    const makeDeepCycle = () => {
      const nodeA: Record<string, unknown> = {name: 'a'};
      const nodeB: Record<string, unknown> = {name: 'b'};
      const nodeC: Record<string, unknown> = {name: 'c'};
      nodeA.next = nodeB;
      nodeB.next = nodeC;
      nodeC.next = nodeA;
      return nodeA;
    };

    const acyclic = {name: 'a', next: {name: 'b', next: {name: 'c'}}};

    it('static createParseFn<LinkedNode>(undefined, {rejectCircularRefs: true})', () => {
      const parseNode = createParseFn<LinkedNode>(undefined, {rejectCircularRefs: true});
      expectCircularError(parseNode, makeDirectCycle(), ['next']);
      expectCircularError(parseNode, makeDeepCycle(), ['next', 'next', 'next']);
      assertParseMatchesOracle(parseNode, linkedOracle, acyclic);
      expectValidationError(parseNode, {name: 123}, 'string');
    });

    it('reflection createParseFn(sample, {rejectCircularRefs: true})', () => {
      const sample = {name: 'seed'} as LinkedNode;
      const parseNode = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseNode, makeDirectCycle(), ['next']);
      expectCircularError(parseNode, makeDeepCycle(), ['next', 'next', 'next']);
      assertParseMatchesOracle(parseNode, linkedOracle, acyclic);
    });

    it('strict checkUnknowns + rejectCircularRefs catches cycles and rejects extra keys', () => {
      const parseStrict = createParseFn<LinkedNode>(undefined, {checkUnknowns: true, rejectCircularRefs: true});
      const sample = {name: 'seed'} as LinkedNode;
      const parseStrictRef = createParseFn(sample, {checkUnknowns: true, rejectCircularRefs: true});
      expectCircularError(parseStrict, makeDirectCycle(), ['next']);
      expectCircularError(parseStrictRef, makeDirectCycle(), ['next']);
      expect(parseStrict(acyclic)).toEqual(acyclic);
      expectValidationError(parseStrict, {name: 'a', extra: 1}, 'never');
      expectValidationError(parseStrictRef, {name: 'a', extra: 1}, 'never');
    });
  });

  describe('tree array cycles and diamond DAG non-cycles (static and reflection)', () => {
    const treeOracle = createReferenceParse(createRestoreFromJsonFn<TreeNode>(), createValidateFn<TreeNode>());

    const makeTreeCycle = () => {
      const root: Record<string, unknown> = {label: 'root', children: []};
      (root.children as unknown[]).push(root);
      return root;
    };

    const makeDiamondDag = () => {
      const shared = {label: 'shared', children: []};
      return {label: 'root', children: [shared, shared]};
    };

    it('static createParseFn<TreeNode>(undefined, {rejectCircularRefs: true})', () => {
      const parseTree = createParseFn<TreeNode>(undefined, {rejectCircularRefs: true});
      expectCircularError(parseTree, makeTreeCycle(), ['children', 0]);
      assertParseMatchesOracle(parseTree, treeOracle, makeDiamondDag());
    });

    it('reflection createParseFn(sample, {rejectCircularRefs: true})', () => {
      const sample = {label: 'seed', children: []} as TreeNode;
      const parseTree = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseTree, makeTreeCycle(), ['children', 0]);
      assertParseMatchesOracle(parseTree, treeOracle, makeDiamondDag());
    });
  });

  describe('mutually recursive cycles (static and reflection)', () => {
    const makeMutualCycle = () => {
      const nodeA: Record<string, unknown> = {name: 'a'};
      const nodeB: Record<string, unknown> = {count: 1, a: nodeA};
      nodeA.b = nodeB;
      return nodeA;
    };

    const acyclic = {name: 'a', b: {count: 1, a: {name: 'leaf'}}};

    it('static createParseFn<MutualA>(undefined, {rejectCircularRefs: true})', () => {
      const mutualOracle = createReferenceParse(createRestoreFromJsonFn<MutualA>(), createValidateFn<MutualA>());
      const parseMutual = createParseFn<MutualA>(undefined, {rejectCircularRefs: true});
      expectCircularError(parseMutual, makeMutualCycle(), ['b', 'a']);
      assertParseMatchesOracle(parseMutual, mutualOracle, acyclic);
    });

    it('reflection createParseFn(sample, {rejectCircularRefs: true})', () => {
      const mutualOracle = createReferenceParse(createRestoreFromJsonFn<MutualA>(), createValidateFn<MutualA>());
      const sample = {name: 'seed'} as MutualA;
      const parseMutual = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseMutual, makeMutualCycle(), ['b', 'a']);
      assertParseMatchesOracle(parseMutual, mutualOracle, acyclic);
    });
  });

  describe('recursive union JsonValue cycles (static and reflection)', () => {
    const jsonOracle = createReferenceParse(createRestoreFromJsonFn<JsonValue>(), createValidateFn<JsonValue>());

    const makeCyclicObj = () => {
      const obj: Record<string, unknown> = {ok: true};
      obj.self = obj;
      return obj;
    };

    const makeCyclicArr = () => {
      const arr: unknown[] = [1];
      arr.push(arr);
      return arr;
    };

    it('static createParseFn<JsonValue>(undefined, {rejectCircularRefs: true})', () => {
      const parseJson = createParseFn<JsonValue>(undefined, {rejectCircularRefs: true});
      expectCircularError(parseJson, makeCyclicObj(), ['self']);
      expectCircularError(parseJson, makeCyclicArr(), [1]);
      assertParseMatchesOracle(parseJson, jsonOracle, {a: [1, true, null, 'hi']});
    });

    it('reflection createParseFn(sample, {rejectCircularRefs: true})', () => {
      const sample = null as JsonValue;
      const parseJson = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseJson, makeCyclicObj(), ['self']);
      expectCircularError(parseJson, makeCyclicArr(), [1]);
      assertParseMatchesOracle(parseJson, jsonOracle, {a: [1, true, null, 'hi']});
    });
  });

  describe('wire Set and Map cycles (static and reflection)', () => {
    const makeSetCycle = () => {
      const node: Record<string, unknown> = {id: 1, kids: []};
      (node.kids as unknown[]).push(node);
      return node;
    };

    const makeMapValueCycle = () => {
      const node: Record<string, unknown> = {id: 1, byKey: []};
      (node.byKey as unknown[]).push(['loop', node]);
      return node;
    };

    const makeMapKeyCycle = () => {
      const node: Record<string, unknown> = {id: 1, byNode: []};
      (node.byNode as unknown[]).push([node, 'loop']);
      return node;
    };

    it('catches wire Set<SetNode> cycle (static and reflection)', () => {
      const parseSet = createParseFn<SetNode>(undefined, {rejectCircularRefs: true});
      const sample = {id: 0, kids: new Set<SetNode>()} as SetNode;
      const parseSetRef = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseSet, makeSetCycle(), ['kids', 0]);
      expectCircularError(parseSetRef, makeSetCycle(), ['kids', 0]);
      const valid = parseSet({id: 1, kids: [{id: 2, kids: []}]});
      expect(valid.kids).toBeInstanceOf(Set);
      expect(valid.kids.size).toBe(1);
    });

    it('catches wire Map<string, MapNode> value cycle (static and reflection)', () => {
      const parseMap = createParseFn<MapNode>(undefined, {rejectCircularRefs: true});
      const sample = {id: 0, byKey: new Map<string, MapNode>()} as MapNode;
      const parseMapRef = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseMap, makeMapValueCycle(), ['byKey', 0, 1]);
      expectCircularError(parseMapRef, makeMapValueCycle(), ['byKey', 0, 1]);
      const valid = parseMap({id: 1, byKey: [['child', {id: 2, byKey: []}]]});
      expect(valid.byKey).toBeInstanceOf(Map);
      expect(valid.byKey.get('child')?.id).toBe(2);
    });

    it('catches wire Map<MapKeyNode, string> key cycle (static and reflection)', () => {
      const parseMapKey = createParseFn<MapKeyNode>(undefined, {rejectCircularRefs: true});
      const sample = {id: 0, byNode: new Map<MapKeyNode, string>()} as MapKeyNode;
      const parseMapKeyRef = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseMapKey, makeMapKeyCycle(), ['byNode', 0, 0]);
      expectCircularError(parseMapKeyRef, makeMapKeyCycle(), ['byNode', 0, 0]);
    });
  });

  describe('checkUnionUnknowns + rejectCircularRefs (static and reflection)', () => {
    type RecursiveUnion = {kind: 'a'; next: RecursiveUnion | null} | {kind: 'b'; count: number};

    const makeUnionCycle = () => {
      const node: Record<string, unknown> = {kind: 'a', next: null};
      node.next = node;
      return node;
    };

    it('catches cycles and rejects extra member keys (static and reflection)', () => {
      const encodeUnion = createJsonEncoderFn<RecursiveUnion>();
      const parseUnion = createParseFn<RecursiveUnion>(undefined, {checkUnionUnknowns: true, rejectCircularRefs: true});
      const sample = {kind: 'b', count: 1} as RecursiveUnion;
      const parseUnionRef = createParseFn(sample, {checkUnionUnknowns: true, rejectCircularRefs: true});
      expectCircularError(parseUnion, makeUnionCycle(), ['next']);
      expectCircularError(parseUnionRef, makeUnionCycle(), ['next']);
      const validVal: RecursiveUnion = {kind: 'a', next: {kind: 'b', count: 2}};
      const validWire = encodeToWire(encodeUnion, validVal);
      expect(parseUnion(validWire)).toEqual(validVal);
      expect(parseUnionRef(validWire)).toEqual(validVal);
      const extraKeyWire: unknown = encodeToWire(encodeUnion, {kind: 'a', next: null});
      if (Array.isArray(extraKeyWire) && extraKeyWire[0] === -1) {
        (extraKeyWire[1] as Record<string, unknown>).count = 1;
      } else {
        (extraKeyWire as Record<string, unknown>).count = 1;
      }
      expectValidationError(parseUnion, extraKeyWire, 'union');
      expectValidationError(parseUnionRef, extraKeyWire, 'union');
    });
  });

  describe('paired recursive union cycles (static and reflection)', () => {
    // A named class writes an object the merged object can't tell apart, so the merged object is the `[-1, value]` pair.
    class PairedStamp {
      constructor(public at: Date) {}
    }
    type PairedNode = {kind: 'a'; next?: PairedNode} | PairedStamp;

    const makePairedCycle = () => {
      const obj: Record<string, unknown> = {kind: 'a'};
      const env: unknown[] = [-1, obj];
      obj.next = env;
      return env;
    };

    it('catches a cycle through the [index, value] pair (static and reflection)', () => {
      const encodeEnv = createJsonEncoderFn<PairedNode>();
      const parseEnv = createParseFn<PairedNode>(undefined, {rejectCircularRefs: true});
      const sample = {kind: 'a'} as PairedNode;
      const parseEnvRef = createParseFn(sample, {rejectCircularRefs: true});
      expectCircularError(parseEnv, makePairedCycle(), [1, 'next']);
      expectCircularError(parseEnvRef, makePairedCycle(), [1, 'next']);
      const validVal: PairedNode = {kind: 'a', next: new PairedStamp(new Date('2026-01-01T00:00:00.000Z'))};
      const validWire = encodeToWire(encodeEnv, validVal);
      expect((validWire as [number, unknown])[0]).toBe(-1);
      expect(parseEnv(validWire)).toEqual(validVal);
      expect(parseEnvRef(validWire)).toEqual(validVal);
    });
  });

  describe('acyclic type with {rejectCircularRefs: true}', () => {
    it('parses normally (static and reflection)', () => {
      const parsePlain = createParseFn<PlainAcyclic>(undefined, {rejectCircularRefs: true});
      const sample = {name: 'seed', count: 0} as PlainAcyclic;
      const parsePlainRef = createParseFn(sample, {rejectCircularRefs: true});
      expect(parsePlain({name: 'ok', count: 1})).toEqual({name: 'ok', count: 1});
      expect(parsePlainRef({name: 'ok', count: 2})).toEqual({name: 'ok', count: 2});
    });
  });
});
