import {describe, it, expect} from 'vitest';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {expectKindRows, kindSample, rtNode} from '../../util/kindRows.ts';
import {referenceClone, restElementType} from './referenceClone.ts';

const str = () => rtNode(RunTypeKind.string);
const prop = (name: string, child: RunType, extra: Record<string, unknown> = {}) =>
  rtNode(RunTypeKind.property, {name, child, ...extra});

interface CloneRow {
  input: unknown;
  output: unknown;
}

describe('cloneVisitor every kind has a row', () => {
  const run = (rt: RunType, name: RunTypeKindName): CloneRow => {
    const input = kindSample(name);
    return {input, output: referenceClone(rt, input)};
  };
  const rebuilt = ({input, output}: CloneRow) => output !== input && JSON.stringify(output) === JSON.stringify(input);
  const shared = ({input, output}: CloneRow) => output === input;
  it('answers every kind: shaped values rebuilt, the rest shared', () => {
    expectKindRows<CloneRow>(
      [
        {kinds: ['objectLiteral', 'class', 'array', 'tuple', 'indexSignature'], check: rebuilt},
        // property-like wrappers clone their string child; a union clones the arm the value matches
        {kinds: ['property', 'propertySignature', 'parameter', 'tupleMember', 'union'], check: shared},
        {
          kinds: ['never', 'any', 'unknown', 'void', 'object', 'string', 'number', 'boolean', 'symbol', 'bigint', 'null'],
          check: shared,
        },
        {kinds: ['undefined', 'regexp', 'literal', 'templateLiteral', 'method', 'function', 'promise'], check: shared},
        {kinds: ['typeParameter', 'enum', 'enumMember', 'rest', 'methodSignature', 'infer', 'callSignature'], check: shared},
        // the wire never carries an intersection: its children are member types, not properties, so nothing is kept
        {kinds: ['intersection'], check: ({output}) => JSON.stringify(output) === '{}'},
        // a bare ref root points at a node outside its own graph
        {kinds: ['ref'], throws: /dangling ref "target"/},
      ],
      run
    );
  });
  it('answers the class, tuple, union and ref sub-shapes', () => {
    const date = new Date(5);
    const dateClone = referenceClone(rtNode(RunTypeKind.class, {subKind: RunTypeSubKind.date}), date);
    expect(dateClone).not.toBe(date);
    expect(dateClone).toEqual(date);
    const handle = {};
    expect(referenceClone(rtNode(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable}), handle)).toBe(handle);
    const map = new Map([['k', ['v']]]);
    const mapType = rtNode(RunTypeKind.class, {
      subKind: RunTypeSubKind.map,
      arguments: [
        rtNode(RunTypeKind.parameter, {child: str()}),
        rtNode(RunTypeKind.parameter, {child: rtNode(RunTypeKind.array, {child: str()})}),
      ],
    });
    const mapClone = referenceClone(mapType, map) as Map<string, string[]>;
    expect(mapClone.get('k')).toEqual(['v']);
    expect(mapClone.get('k')).not.toBe(map.get('k'));
    const withRest = rtNode(RunTypeKind.tuple, {
      children: [
        rtNode(RunTypeKind.tupleMember, {child: str()}),
        rtNode(RunTypeKind.tupleMember, {flags: ['rest'], child: str(), position: 1}),
      ],
    });
    expect(referenceClone(withRest, ['a', 'b', 'c'])).toEqual(['a', 'b', 'c']);
    const arrayArm = rtNode(RunTypeKind.array, {child: str()});
    const items = ['a'];
    expect(referenceClone(rtNode(RunTypeKind.union, {children: [str(), arrayArm]}), items)).not.toBe(items);
    const objectArm = rtNode(RunTypeKind.objectLiteral, {children: [prop('a', str())]});
    expect(() => referenceClone(rtNode(RunTypeKind.union, {children: [objectArm]}), {a: 'a'})).toThrow(/object-bearing unions/);
    const target = rtNode(RunTypeKind.objectLiteral, {id: 'obj', children: [prop('a', str())]});
    const viaRef = rtNode(RunTypeKind.array, {child: rtNode(RunTypeKind.ref, {id: 'obj'}), children: [target]});
    expect(referenceClone(viaRef, [{a: 'a', b: 'x'}])).toEqual([{a: 'a'}]);
  });
});

describe('restElementType every kind has a row', () => {
  it('answers every kind: a rest node gives its child, any other kind only through a rest carrier', () => {
    expectKindRows<RunType | null>(
      [
        {kinds: ['rest'], check: (answer) => answer?.kind === RunTypeKind.string},
        {
          kinds: ['never', 'any', 'unknown', 'void', 'object', 'string', 'number', 'boolean', 'symbol', 'bigint', 'null'],
          is: null,
        },
        {kinds: ['undefined', 'regexp', 'literal', 'templateLiteral', 'property', 'method', 'function', 'parameter'], is: null},
        {
          kinds: ['promise', 'class', 'typeParameter', 'enum', 'union', 'intersection', 'array', 'tuple', 'tupleMember'],
          is: null,
        },
        {kinds: ['enumMember', 'objectLiteral', 'indexSignature', 'propertySignature', 'methodSignature', 'infer'], is: null},
        {kinds: ['callSignature', 'ref'], is: null},
      ],
      (rt) => restElementType(rt, new Map())
    );
  });
  it('answers the rest carrier sub-shapes', () => {
    expect(restElementType(rtNode(RunTypeKind.tupleMember, {flags: ['rest'], child: str()}), new Map())?.kind).toBe(
      RunTypeKind.string
    );
    const wrapped = rtNode(RunTypeKind.tupleMember, {child: rtNode(RunTypeKind.rest, {child: str()})});
    expect(restElementType(wrapped, new Map())?.kind).toBe(RunTypeKind.string);
    expect(restElementType(rtNode(RunTypeKind.rest), new Map())).toBeNull();
  });
});
