// Circular-reference GUARD cases for the validation suite. Each recursive TYPE
// is fed a runtime VALUE that contains a reference cycle; with the per-call
// `{rejectCircularRefs: true}` option armed, `createValidateFn` returns false and
// `createGetValidationErrorsFn` records a `{expected: 'circular'}` entry instead
// of recursing forever. Acyclic controls (DAG, disarmed) prove the guard stays
// inert when there is no real cycle / when not armed.

import {createGetValidationErrorsFn, createValidateFn} from '@mionjs/run-types';
import type {CircularGuardValidationCase} from '../../util/circularGuardAsserts.ts';

export const CIRCULAR_GUARD = {
  cycle_object_property: {
    title: 'Cycle through an object property',
    description: 'Self-referential `{name; next?}` with `a.next = a`.',
    validate: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      const inference: Node = {name: 'a'};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      const inference: Node = {name: 'a'};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {name: string; next?: unknown} = {name: 'a'};
      node.next = node;
      return node;
    },
    expectValid: false,
  },

  // `book?: Book | null` is a union with no type of its own in the program, so nothing else tells it is met twice.
  cycle_not_through_root: {
    title: 'Cycle that never goes back to the root type',
    description: 'Models linked by `?: X | null`, with `author.book.shop.book = author.book`.',
    validate: () => {
      interface Author {
        id: string;
        book?: Book | null;
        shop?: Shop | null;
      }
      interface Book {
        id: string;
        author?: Author | null;
        shop?: Shop | null;
      }
      interface Shop {
        id: string;
        author?: Author | null;
        book?: Book | null;
      }
      return createValidateFn<Author>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Author {
        id: string;
        book?: Book | null;
        shop?: Shop | null;
      }
      interface Book {
        id: string;
        author?: Author | null;
        shop?: Shop | null;
      }
      interface Shop {
        id: string;
        author?: Author | null;
        book?: Book | null;
      }
      const inference: Author = {id: 'author'};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Author {
        id: string;
        book?: Book | null;
        shop?: Shop | null;
      }
      interface Book {
        id: string;
        author?: Author | null;
        shop?: Shop | null;
      }
      interface Shop {
        id: string;
        author?: Author | null;
        book?: Book | null;
      }
      return createGetValidationErrorsFn<Author>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Author {
        id: string;
        book?: Book | null;
        shop?: Shop | null;
      }
      interface Book {
        id: string;
        author?: Author | null;
        shop?: Shop | null;
      }
      interface Shop {
        id: string;
        author?: Author | null;
        book?: Book | null;
      }
      const inference: Author = {id: 'author'};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const shop: {id: string; book?: unknown} = {id: 'shop'};
      const book = {id: 'book', shop};
      shop.book = book;
      return {id: 'author', book};
    },
    expectValid: false,
  },

  cycle_array_element: {
    title: 'Cycle through an array element',
    description: 'Recursive `{label; children: Node[]}` with `t.children.push(t)`.',
    validate: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      const inference: Node = {label: 'a', children: []};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      const inference: Node = {label: 'a', children: []};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {label: string; children: unknown[]} = {label: 'r', children: []};
      node.children.push(node);
      return node;
    },
    expectValid: false,
  },

  cycle_tuple_slot: {
    title: 'Cycle through a tuple slot',
    description: 'Recursive `{head: number; tail?: [Node]}` with `a.tail = [a]`.',
    validate: () => {
      interface Node {
        head: number;
        tail?: [Node];
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        head: number;
        tail?: [Node];
      }
      const inference: Node = {head: 1};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        head: number;
        tail?: [Node];
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        head: number;
        tail?: [Node];
      }
      const inference: Node = {head: 1};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {head: number; tail?: unknown[]} = {head: 1};
      node.tail = [node];
      return node;
    },
    expectValid: false,
  },

  cycle_index_signature: {
    title: 'Cycle through an index-signature value',
    description: 'Recursive record `{[key: string]: Node}` with `a.self = a`.',
    validate: () => {
      interface Node {
        [key: string]: Node;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        [key: string]: Node;
      }
      const inference: Node = {};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        [key: string]: Node;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        [key: string]: Node;
      }
      const inference: Node = {};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: Record<string, unknown> = {};
      node.self = node;
      return node;
    },
    expectValid: false,
  },

  cycle_map_value: {
    title: 'Cycle through a Map value',
    description: 'Recursive `{name; children: Map<string, Node>}` with `a.children.set(k, a)`.',
    validate: () => {
      interface Node {
        name: string;
        children: Map<string, Node>;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        children: Map<string, Node>;
      }
      const inference: Node = {name: 'a', children: new Map()};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        children: Map<string, Node>;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        children: Map<string, Node>;
      }
      const inference: Node = {name: 'a', children: new Map()};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {name: string; children: Map<string, unknown>} = {name: 'a', children: new Map()};
      node.children.set('self', node);
      return node;
    },
    expectValid: false,
  },

  cycle_map_key: {
    title: 'Cycle through a Map key',
    description: 'Recursive `{name; byNode: Map<Node, string>}` with `a.byNode.set(a, v)`.',
    validate: () => {
      interface Node {
        name: string;
        byNode: Map<Node, string>;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        byNode: Map<Node, string>;
      }
      const inference: Node = {name: 'a', byNode: new Map()};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        byNode: Map<Node, string>;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        byNode: Map<Node, string>;
      }
      const inference: Node = {name: 'a', byNode: new Map()};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {name: string; byNode: Map<unknown, string>} = {name: 'a', byNode: new Map()};
      node.byNode.set(node, 'self');
      return node;
    },
    expectValid: false,
  },

  cycle_set_item: {
    title: 'Cycle through a Set item',
    description: 'Recursive `{name; tags: Set<Node>}` with `a.tags.add(a)`.',
    validate: () => {
      interface Node {
        name: string;
        tags: Set<Node>;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        tags: Set<Node>;
      }
      const inference: Node = {name: 'a', tags: new Set()};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        tags: Set<Node>;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        tags: Set<Node>;
      }
      const inference: Node = {name: 'a', tags: new Set()};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {name: string; tags: Set<unknown>} = {name: 'a', tags: new Set()};
      node.tags.add(node);
      return node;
    },
    expectValid: false,
  },

  cycle_union_member: {
    title: 'Cycle through a union member',
    description: 'Linked list `{value: number; next: Node | null}` with `a.next = a`.',
    validate: () => {
      interface Node {
        value: number;
        next: Node | null;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        value: number;
        next: Node | null;
      }
      const inference: Node = {value: 1, next: null};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        value: number;
        next: Node | null;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        value: number;
        next: Node | null;
      }
      const inference: Node = {value: 1, next: null};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const node: {value: number; next: unknown} = {value: 1, next: null};
      node.next = node;
      return node;
    },
    expectValid: false,
  },

  cycle_deeply_nested: {
    title: 'Cycle behind several plain-object levels',
    description: 'Recursive `{name; a: {b: {c?: Node}}}` with `root.a.b.c = root`.',
    validate: () => {
      interface Node {
        name: string;
        a: {b: {c?: Node}};
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        a: {b: {c?: Node}};
      }
      const inference: Node = {name: 'r', a: {b: {}}};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        a: {b: {c?: Node}};
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        a: {b: {c?: Node}};
      }
      const inference: Node = {name: 'r', a: {b: {}}};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const root: {name: string; a: {b: {c?: unknown}}} = {name: 'r', a: {b: {}}};
      root.a.b.c = root;
      return root;
    },
    expectValid: false,
  },

  cycle_under_noncircular_root: {
    title: 'Cycle in a child under a non-circular root',
    description: 'Non-recursive `{id; node?: Recursive}` whose `Recursive` child cycles.',
    validate: () => {
      interface Recursive {
        name: string;
        next?: Recursive;
      }
      interface Wrapper {
        id: number;
        node?: Recursive;
      }
      return createValidateFn<Wrapper>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Recursive {
        name: string;
        next?: Recursive;
      }
      interface Wrapper {
        id: number;
        node?: Recursive;
      }
      const inference: Wrapper = {id: 1};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Recursive {
        name: string;
        next?: Recursive;
      }
      interface Wrapper {
        id: number;
        node?: Recursive;
      }
      return createGetValidationErrorsFn<Wrapper>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Recursive {
        name: string;
        next?: Recursive;
      }
      interface Wrapper {
        id: number;
        node?: Recursive;
      }
      const inference: Wrapper = {id: 1};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const child: {name: string; next?: unknown} = {name: 'x'};
      child.next = child;
      return {id: 1, node: child};
    },
    expectValid: false,
  },

  cycle_mutual: {
    title: 'Mutual cycle across two types',
    description: 'Cross-referential `A{name; b?: B}` / `B{tag; a?: A}` with `a.b = b; b.a = a`.',
    validate: () => {
      interface A {
        name: string;
        b?: B;
      }
      interface B {
        tag: string;
        a?: A;
      }
      return createValidateFn<A>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface A {
        name: string;
        b?: B;
      }
      interface B {
        tag: string;
        a?: A;
      }
      const inference: A = {name: 'a'};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface A {
        name: string;
        b?: B;
      }
      interface B {
        tag: string;
        a?: A;
      }
      return createGetValidationErrorsFn<A>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface A {
        name: string;
        b?: B;
      }
      interface B {
        tag: string;
        a?: A;
      }
      const inference: A = {name: 'a'};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const a: {name: string; b?: unknown} = {name: 'a'};
      const b: {tag: string; a?: unknown} = {tag: 'b'};
      a.b = b;
      b.a = a;
      return a;
    },
    expectValid: false,
  },

  dag_shared_acyclic: {
    title: 'Shared-but-acyclic DAG is not a cycle',
    description: 'A node reachable by two paths but never on its own descent stack — must validate.',
    validate: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      const inference: Node = {label: 'a', children: []};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        label: string;
        children: Node[];
      }
      const inference: Node = {label: 'a', children: []};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      const shared = {label: 'shared', children: [] as unknown[]};
      return {label: 'root', children: [shared, shared]};
    },
    expectValid: true,
  },

  dag_multi_level_shared: {
    title: 'Deep diamond DAG (shared, multi-level) is not a cycle',
    description:
      'Each level references the same child twice (`a === b`); acyclic, so the guard must pass. Pins the fully-explored memo — without it the guard re-walks each shared subtree per path (exponential).',
    validate: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      const inference: Node = {name: 'a'};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      const inference: Node = {name: 'a'};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      // A diamond DAG: every node's `a` and `b` point at the SAME next node, so
      // the guard reaches each node by 2^depth paths. Kept shallow (the emitted
      // validator that runs after the guard also re-walks shared subtrees).
      let head: {name: string; a?: unknown; b?: unknown} = {name: 'leaf'};
      for (let i = 0; i < 5; i++) head = {name: 'n' + i, a: head, b: head};
      return head;
    },
    expectValid: true,
  },

  reentrant_getter_walk: {
    title: 'A getter that re-enters another armed guard cannot corrupt the walk',
    scriptc: {
      skip: 'no-compile',
      reason: 'scriptc has no `Object.defineProperty`: it has no scriptc lowering yet',
      version: '0.5.1',
    },
    description:
      'Reading `a` runs a getter that synchronously validates a DIFFERENT cyclic value with its own armed validator; the outer cycle (via `b`) must still be detected. Pins the per-call walk state — shared closure state would let the inner call clobber the outer stack/skeleton and miss the cycle (→ the real validator recurses forever).',
    validate: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      return createValidateFn<Node>(undefined, {rejectCircularRefs: true});
    },
    validateReflect: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      const inference: Node = {name: 'a'};
      return createValidateFn(inference, {rejectCircularRefs: true});
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      return createGetValidationErrorsFn<Node>(undefined, {rejectCircularRefs: true});
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        a?: Node;
        b?: Node;
      }
      const inference: Node = {name: 'a'};
      return createGetValidationErrorsFn(inference, {rejectCircularRefs: true});
    },
    getValue: () => {
      // A separate armed validator over its own cyclic value, invoked from a
      // getter DURING the outer walk (walk order visits `a` before `b`).
      interface Inner {
        label: string;
        next?: Inner;
      }
      const innerCyclic: {label: string; next?: unknown} = {label: 'i'};
      innerCyclic.next = innerCyclic;
      const checkInner = createValidateFn<Inner>(undefined, {rejectCircularRefs: true});
      const outer: {name: string; a?: unknown; b?: unknown} = {name: 'o'};
      Object.defineProperty(outer, 'a', {
        enumerable: true,
        get() {
          checkInner(innerCyclic as Inner); // re-entrant armed walk (returns false)
          return undefined; // `a` contributes nothing to the outer walk
        },
      });
      outer.b = outer; // the REAL cycle the outer guard must still catch
      return outer;
    },
    expectValid: false,
  },

  disarmed_acyclic: {
    title: 'Disarmed guard leaves acyclic validation unchanged',
    description: 'No `{rejectCircularRefs}` — a normal acyclic value validates exactly as without the feature.',
    validate: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      return createValidateFn<Node>();
    },
    validateReflect: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      const inference: Node = {name: 'a'};
      return createValidateFn(inference);
    },
    getValidationErrors: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      return createGetValidationErrorsFn<Node>();
    },
    getValidationErrorsReflect: () => {
      interface Node {
        name: string;
        next?: Node;
      }
      const inference: Node = {name: 'a'};
      return createGetValidationErrorsFn(inference);
    },
    getValue: () => ({name: 'a', next: {name: 'b'}}),
    expectValid: true,
  },
} as const satisfies Record<string, CircularGuardValidationCase>;
