// Row tests for TS walks over RunType kinds: every kind name sits in exactly one answer group, and the real
// function gives that group's answer on the kind's fixture node. Go twin: `expectKindRows` (pkg/schemadoc).

import {expect} from 'vitest';
import type {RunType} from '../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind} from '../../src/go-generated/runTypeKind.generated.ts';
import type {RunTypeKindName} from '../../src/go-generated/runTypeKind.generated.ts';

type KindAnswer<A> = {is: A} | {check: (answer: A, node: RunType) => boolean} | {throws: RegExp};
type KindGroup<A> = KindAnswer<A> & {kinds: readonly RunTypeKindName[]};

export const KIND_NAMES = Object.keys(RunTypeKind) as RunTypeKindName[];

let counter = 0;
export const rtNode = (kind: number, extra: Record<string, unknown> = {}): RunType =>
  ({id: 'k' + counter++, kind, ...extra}) as unknown as RunType;

export const str = (): RunType => rtNode(RunTypeKind.string);
export const prop = (name: string, child: RunType): RunType => rtNode(RunTypeKind.property, {name, child});

/** A minimal well-formed node of the kind: containers hold one string child, a class is a plain user class. */
export function kindFixture(name: RunTypeKindName): RunType {
  const kind = RunTypeKind[name];
  switch (name) {
    case 'literal':
      return rtNode(kind, {literal: 'a'});
    case 'enum':
      return rtNode(kind, {values: ['a', 'b']});
    case 'enumMember':
      return rtNode(kind, {name: 'A', literal: 'a'});
    case 'templateLiteral':
      return rtNode(kind, {children: [rtNode(RunTypeKind.literal, {literal: 'a'}), str()]});
    case 'property':
    case 'propertySignature':
    case 'parameter':
      return rtNode(kind, {name: 'a', child: str()});
    case 'array':
    case 'promise':
    case 'rest':
    case 'tupleMember':
      return rtNode(kind, {child: str()});
    case 'tuple':
      return rtNode(kind, {children: [rtNode(RunTypeKind.tupleMember, {child: str()})]});
    case 'union':
      return rtNode(kind, {children: [str(), rtNode(RunTypeKind.number)]});
    case 'intersection':
      return rtNode(kind, {children: [rtNode(RunTypeKind.objectLiteral, {children: [prop('a', str())]})]});
    case 'objectLiteral':
      return rtNode(kind, {children: [prop('a', str())]});
    case 'class':
      return rtNode(kind, {subKind: RunTypeSubKind.none, typeName: 'Point', children: [prop('a', str())]});
    case 'indexSignature':
      return rtNode(kind, {index: str(), child: str()});
    case 'function':
    case 'method':
    case 'methodSignature':
    case 'callSignature':
      return rtNode(kind, {name: 'f', parameters: [rtNode(RunTypeKind.parameter, {name: 'p', child: str()})], return: str()});
    case 'ref':
      return rtNode(kind, {id: 'target'});
    case 'never':
    case 'any':
    case 'unknown':
    case 'void':
    case 'object':
    case 'string':
    case 'number':
    case 'boolean':
    case 'symbol':
    case 'bigint':
    case 'null':
    case 'undefined':
    case 'regexp':
    case 'typeParameter':
    case 'infer':
      return rtNode(kind);
    default: {
      name satisfies never;
      return rtNode(kind);
    }
  }
}

/** A value the kind's fixture accepts, for walks over a type and a value. `undefined` where no value fits. */
export function kindSample(name: RunTypeKindName): unknown {
  switch (name) {
    // a string, or a slot holding one
    case 'string':
    case 'literal':
    case 'enum':
    case 'enumMember':
    case 'templateLiteral':
    case 'any':
    case 'unknown':
    case 'union':
    case 'property':
    case 'propertySignature':
    case 'parameter':
    case 'tupleMember':
      return 'a';
    case 'number':
      return 1;
    case 'boolean':
      return true;
    case 'bigint':
      return 1n;
    case 'symbol':
      return Symbol('s');
    case 'null':
      return null;
    case 'regexp':
      return /a/;
    case 'object':
      return {};
    case 'array':
    case 'tuple':
    case 'rest':
      return ['a'];
    case 'objectLiteral':
    case 'intersection':
    case 'class':
    case 'indexSignature':
      return {a: 'a'};
    case 'promise':
      return Promise.resolve('a');
    case 'function':
    case 'method':
    case 'methodSignature':
    case 'callSignature':
      return () => 'a';
    case 'never':
    case 'void':
    case 'undefined':
    case 'typeParameter':
    case 'infer':
    case 'ref':
      return undefined;
    default: {
      name satisfies never;
      return undefined;
    }
  }
}

/** Fails, naming each kind, when a kind is in no group or in two, or when the real function gives another answer. */
export function expectKindRows<A>(
  groups: readonly KindGroup<A>[],
  run: (node: RunType, name: RunTypeKindName) => A,
  fixture: (name: RunTypeKindName) => RunType = kindFixture
): void {
  const problems: string[] = [];
  for (const name of KIND_NAMES) {
    const owners = groups.filter((group) => group.kinds.includes(name));
    if (owners.length !== 1) {
      problems.push(`${name}: in ${owners.length} groups, want exactly 1`);
      continue;
    }
    const group = owners[0];
    const node = fixture(name);
    try {
      if ('throws' in group) {
        expect(() => run(node, name)).toThrow(group.throws);
      } else if ('is' in group) {
        expect(run(node, name)).toEqual(group.is);
      } else {
        const answer = run(node, name);
        if (!group.check(answer, node)) problems.push(`${name}: answer ${String(answer)} fails the group's check`);
      }
    } catch (err) {
      problems.push(`${name}: ${(err as Error).message.split('\n')[0]}`);
    }
  }
  if (problems.length > 0) throw new Error(`kind rows:\n${problems.join('\n')}`);
}
