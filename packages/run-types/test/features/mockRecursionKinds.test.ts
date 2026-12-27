import {describe, expect, it} from 'vitest';
import {RunTypeKind} from '../../src/go-generated/runTypeKind.generated.ts';
import {isRecursive, mockedPartsVisitor} from '../../src/mocking/recursion.ts';
import {expectKindRows, prop, rtNode, str} from '../util/kindRows.ts';

describe('mockedPartsVisitor every kind has a row', () => {
  it('answers every kind: the parts a mock draws from', () => {
    const part = str();
    expectKindRows<number>(
      [
        {kinds: ['array', 'tuple', 'tupleMember', 'parameter', 'rest', 'promise', 'union', 'object', 'objectLiteral'], is: 2},
        {kinds: ['intersection', 'class', 'property', 'propertySignature', 'indexSignature'], is: 2},
        {
          kinds: ['never', 'any', 'unknown', 'void', 'string', 'number', 'boolean', 'symbol', 'bigint', 'null', 'undefined'],
          is: 0,
        },
        {kinds: ['regexp', 'literal', 'templateLiteral', 'enum', 'enumMember', 'typeParameter', 'infer', 'ref'], is: 0},
        {kinds: ['function', 'method', 'methodSignature', 'callSignature'], is: 0},
      ],
      (node) => mockedPartsVisitor({...node, child: part, children: [part], arguments: undefined}).length
    );
  });

  it('a static member is not followed', () => {
    const looping = rtNode(RunTypeKind.class, {children: []});
    looping.children!.push({...prop('shared', looping), isStatic: true});
    expect(isRecursive(looping)).toBe(false);
  });
});
