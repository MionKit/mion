import {describe, it, expect} from 'vitest';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {expectKindRows, kindSample, rtNode} from '../../util/kindRows.ts';
import {collectExtrasPositions, extrasPositionVisitor} from './extrasValue.ts';

type Path = Array<string | number>;
const str = () => rtNode(RunTypeKind.string);
const prop = (name: string, child: RunType) => rtNode(RunTypeKind.property, {name, child});
const objectOf = (...members: RunType[]) => rtNode(RunTypeKind.objectLiteral, {children: members});

describe('extrasPositionVisitor every kind has a row', () => {
  const run = (rt: RunType, name: RunTypeKindName): Path[] => {
    const out: Path[] = [];
    extrasPositionVisitor(rt, kindSample(name), [], out);
    return out;
  };
  it('answers every kind: a position at each plain object, nothing at any other kind', () => {
    expectKindRows<Path[]>(
      [
        {kinds: ['objectLiteral', 'class'], is: [[]]},
        // containers holding a string: walked, but a string holds no position
        {kinds: ['array', 'tuple'], is: []},
        // never entered: a union arm or an index signature could declare the key; the wire never carries an
        // intersection; parents unwrap property-like kinds before descending; the rest hold no object
        {kinds: ['union', 'indexSignature', 'intersection', 'property', 'propertySignature', 'parameter', 'tupleMember'], is: []},
        {kinds: ['never', 'any', 'unknown', 'void', 'object', 'string', 'number', 'boolean', 'symbol', 'bigint'], is: []},
        {kinds: ['null', 'undefined', 'regexp', 'literal', 'templateLiteral', 'method', 'function', 'promise'], is: []},
        {kinds: ['typeParameter', 'enum', 'enumMember', 'rest', 'methodSignature', 'infer', 'callSignature', 'ref'], is: []},
      ],
      run
    );
  });
  it('answers the object, class, array and tuple sub-shapes', () => {
    const inner = objectOf(prop('b', str()));
    expect(collectExtrasPositions(objectOf(prop('a', inner)), {a: {b: 'x'}})).toEqual([[], ['a']]);
    const withSig = objectOf(prop('a', str()), rtNode(RunTypeKind.indexSignature, {index: str(), child: str()}));
    expect(collectExtrasPositions(withSig, {a: 'x'})).toEqual([]);
    expect(collectExtrasPositions(rtNode(RunTypeKind.class, {subKind: RunTypeSubKind.date}), new Date(0))).toEqual([]);
    expect(collectExtrasPositions(objectOf(prop('a', str())), new Date(0))).toEqual([]);
    expect(collectExtrasPositions(rtNode(RunTypeKind.array, {child: inner}), [{b: 'x'}, undefined])).toEqual([[0]]);
    const withRest = rtNode(RunTypeKind.tuple, {
      children: [
        rtNode(RunTypeKind.tupleMember, {child: inner}),
        rtNode(RunTypeKind.tupleMember, {flags: ['rest'], child: inner}),
      ],
    });
    expect(collectExtrasPositions(withRest, [{b: 'x'}, {b: 'y'}])).toEqual([[0]]);
  });
});
