// Negative controls for D4: each check fires on a disagreement between T and DataOnly<T> and stays quiet on agreement.

import {describe, expect, it} from 'vitest';
import type {RunType} from '../../../src/runtypes/types.ts';
import {RunTypeKind, RunTypeSubKind, type RunTypeKindName} from '../../../src/go-generated/runTypeKind.generated.ts';
import {expectKindRows, kindFixture} from '../../util/kindRows.ts';
import {
  checkDataOnlyAnswers,
  checkDataOnlyMembers,
  checkDataOnlyRoot,
  dataOnlyView,
  heldNonDataGaps,
  holdsNoDataVisitor,
  memberMismatchVisitor,
  mutationsOf,
} from './dataOnlyOracle.ts';

const ctx = {target: 'T', seed: 1, source: 'type T = …'};
const noRefs = () => undefined;

function node(kind: number, extra: Partial<RunType> = {}): RunType {
  return {id: `${kind}-${Math.random()}`, kind, ...extra} as RunType;
}
function prop(name: string, child: RunType, extra: Partial<RunType> = {}): RunType {
  return node(RunTypeKind.propertySignature, {name, child, ...extra});
}
function object(...children: RunType[]): RunType {
  return node(RunTypeKind.objectLiteral, {children});
}

describe('dataOnlyOracle', () => {
  it('root: fires when DataOnly<T> is never but T validates', () => {
    expect(checkDataOnlyRoot(RunTypeKind.symbol, RunTypeKind.never, false, ctx)?.oracle).toBe('D4');
    expect(checkDataOnlyRoot(RunTypeKind.symbol, RunTypeKind.never, true, ctx)).toBeNull();
    expect(checkDataOnlyRoot(RunTypeKind.never, RunTypeKind.never, false, ctx)).toBeNull();
    expect(checkDataOnlyRoot(RunTypeKind.objectLiteral, RunTypeKind.objectLiteral, false, ctx)).toBeNull();
  });

  it('answers: fires on the first sample the validators disagree on', () => {
    const samples = [
      {label: 'mock', value: {a: 1}},
      {label: 'mock with a removed', value: {}},
    ];
    const strict = (value: unknown) => 'a' in (value as object);
    expect(checkDataOnlyAnswers(samples, strict, () => true, ctx)?.message).toContain('mock with a removed');
    expect(checkDataOnlyAnswers(samples, strict, strict, ctx)).toBeNull();
    expect(
      checkDataOnlyAnswers(
        samples,
        () => 'throws',
        () => false,
        ctx
      )?.oracle
    ).toBe('D4');
  });

  it('members: fires on a member stripped on one side only', () => {
    const str = node(RunTypeKind.string);
    const fn = node(RunTypeKind.function, {notSupported: true});
    const sym = node(RunTypeKind.symbol, {notSupported: true});
    const type = object(prop('a', str), prop('f', fn), prop('s', sym));
    expect(checkDataOnlyMembers(type, object(prop('a', str)), noRefs, ctx)).toBeNull();
    // A symbol DataOnly kept, or a function the Go side kept: both are drift.
    expect(checkDataOnlyMembers(type, object(prop('a', str), prop('s', str)), noRefs, ctx)?.oracle).toBe('D4');
    // A known gap path hides only what lies under it.
    const dataOnly = object(prop('a', str), prop('s', str));
    expect(checkDataOnlyMembers(type, dataOnly, noRefs, ctx, ['$.s'])).toBeNull();
    expect(checkDataOnlyMembers(type, dataOnly, noRefs, ctx, ['$.sx'])?.oracle).toBe('D4');
    const keptByGo = object(prop('a', str), prop('f', str));
    expect(memberMismatchVisitor(keptByGo, object(prop('a', str)), noRefs)).toEqual([
      '$.f is kept in T but dropped by DataOnly<T>',
    ]);
  });

  it('members: compares optional flags and walks nested objects, arrays and class shapes', () => {
    const str = node(RunTypeKind.string);
    const optional = object(prop('a', str, {optional: true}));
    expect(memberMismatchVisitor(optional, object(prop('a', str)), noRefs)).toEqual([
      '$.a is optional in T but not in DataOnly<T>',
    ]);
    const nestedType = object(prop('list', node(RunTypeKind.array, {child: object(prop('x', str), prop('y', str))})));
    const nestedDataOnly = object(prop('list', node(RunTypeKind.array, {child: object(prop('x', str))})));
    expect(memberMismatchVisitor(nestedType, nestedDataOnly, noRefs)).toEqual([
      '$.list[].y is kept in T but dropped by DataOnly<T>',
    ]);
    // A user class as the resolver sends it: no subKind.
    const userClass = node(RunTypeKind.class, {children: [prop('x', str)]});
    expect(memberMismatchVisitor(userClass, object(prop('x', str)), noRefs)).toEqual([]);
    expect(memberMismatchVisitor(userClass, object(), noRefs)).toEqual(['$.x is kept in T but dropped by DataOnly<T>']);
  });

  it('members: a kept native stays that native, while a projected one fires', () => {
    const url = () => node(RunTypeKind.class, {subKind: RunTypeSubKind.url, typeName: 'URL'});
    expect(memberMismatchVisitor(object(prop('link', url())), object(prop('link', url())), noRefs)).toEqual([]);
    expect(
      memberMismatchVisitor(
        object(prop('link', url())),
        object(prop('link', object(prop('href', node(RunTypeKind.string))))),
        noRefs
      )
    ).toEqual(['$.link: the native URL in T is kind objectLiteral in DataOnly<T>']);
    const date = node(RunTypeKind.class, {subKind: RunTypeSubKind.date, typeName: 'Date'});
    expect(memberMismatchVisitor(date, url(), noRefs)).toEqual(['$: the native Date in T is kind class in DataOnly<T>']);
  });

  it('view: removes the members DataOnly<T> drops, down kept members, index values and arrays', () => {
    const str = node(RunTypeKind.string);
    const regexp = node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable, notSupported: true});
    const index = (child: RunType) => node(RunTypeKind.indexSignature, {index: node(RunTypeKind.number), child});
    const inner = object(prop('x', str), prop('re', regexp, {optional: true}));
    const type = object(
      prop('re', regexp, {optional: true}),
      prop('list', node(RunTypeKind.array, {child: inner})),
      index(object(prop('re', regexp)))
    );
    const dataOnly = object(prop('list', node(RunTypeKind.array, {child: object(prop('x', str))})), index(object()));
    const value = {re: /a/, list: [{x: 'a', re: /b/}], 0: {re: /c/}};
    expect(dataOnlyView(value, type, dataOnly, noRefs)).toEqual({list: [{x: 'a'}], 0: {}});
    expect(value.re).toEqual(/a/);
  });

  it('view: removes a function-typed member, which reflects as a method, beside an index signature', () => {
    const fn = node(RunTypeKind.methodSignature, {name: 'fn', notSupported: true});
    const index = node(RunTypeKind.indexSignature, {index: node(RunTypeKind.number), child: node(RunTypeKind.null)});
    const type = object(fn, prop('url', node(RunTypeKind.string), {optional: true}), index);
    const dataOnly = object(prop('url', node(RunTypeKind.string), {optional: true}), index);
    expect(dataOnlyView({fn: () => 1, url: 'u', 0: null}, type, dataOnly, noRefs)).toEqual({url: 'u', 0: null});
    const field = node(RunTypeKind.method, {name: 'fn', notSupported: true});
    const klass = (...children: RunType[]) => node(RunTypeKind.class, {children});
    expect(dataOnlyView({fn: () => 1, 0: null}, klass(field, index), klass(index), noRefs)).toEqual({0: null});
  });

  it('view: walks Map keys and values and Set items', () => {
    const str = node(RunTypeKind.string);
    const regexp = node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable, notSupported: true});
    const arg = (child: RunType) => node(RunTypeKind.parameter, {child});
    const collection = (subKind: number, ...args: RunType[]) => node(RunTypeKind.class, {subKind, arguments: args.map(arg)});
    const withRe = object(prop('x', str), prop('re', regexp, {optional: true}));
    const kept = object(prop('x', str));
    const map = new Map([
      [
        {x: 'k', re: /k/},
        {x: 'v', re: /v/},
      ],
    ]);
    const mapView = dataOnlyView(
      map,
      collection(RunTypeSubKind.map, withRe, withRe),
      collection(RunTypeSubKind.map, kept, kept),
      noRefs
    );
    expect([...(mapView as Map<unknown, unknown>)]).toEqual([[{x: 'k'}, {x: 'v'}]]);
    const setView = dataOnlyView(
      new Set([{x: 'a', re: /a/}]),
      collection(RunTypeSubKind.set, withRe),
      collection(RunTypeSubKind.set, kept),
      noRefs
    );
    expect([...(setView as Set<unknown>)]).toEqual([{x: 'a'}]);
  });

  it('view: follows the one union arm the value fits, and leaves a value several arms fit', () => {
    const str = node(RunTypeKind.string);
    const regexp = node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable, notSupported: true});
    const union = (...children: RunType[]) => node(RunTypeKind.union, {children});
    const tag = (literal: string) => prop('kind', node(RunTypeKind.literal, {literal}));
    const type = union(object(tag('a'), prop('re', regexp)), object(tag('b'), prop('re', str)), node(RunTypeKind.null));
    const dataOnly = union(node(RunTypeKind.null), object(tag('b'), prop('re', str)), object(tag('a')));
    expect(dataOnlyView({kind: 'a', re: /a/}, type, dataOnly, noRefs)).toEqual({kind: 'a'});
    expect(dataOnlyView({kind: 'b', re: 'x'}, type, dataOnly, noRefs)).toEqual({kind: 'b', re: 'x'});
    expect(dataOnlyView({kind: 'c', re: /a/}, type, dataOnly, noRefs)).toEqual({kind: 'c', re: /a/});
    const one = union(object(tag('a'), prop('re', regexp)), regexp);
    expect(dataOnlyView({kind: 'a', re: /a/}, one, object(tag('a')), noRefs)).toEqual({kind: 'a'});
    const alike = union(
      object(prop('x', str), prop('re', regexp, {optional: true})),
      object(prop('x', node(RunTypeKind.number)))
    );
    expect(dataOnlyView({x: 'a', re: /a/}, alike, alike, noRefs)).toEqual({x: 'a', re: /a/});
  });

  it('members: fires when DataOnly<T> keeps a method', () => {
    const fn = node(RunTypeKind.methodSignature, {name: 'fn'});
    expect(memberMismatchVisitor(object(fn), object(fn), noRefs)).toEqual(['$.fn is a method DataOnly<T> keeps']);
    const tuple = (child: RunType) => node(RunTypeKind.tuple, {children: [node(RunTypeKind.tupleMember, {child})]});
    expect(memberMismatchVisitor(tuple(object(fn)), tuple(object(fn)), noRefs)).toEqual([
      '$[0].fn is a method DataOnly<T> keeps',
    ]);
  });

  it('view: walks tuple slots and every index signature of a multi-key index', () => {
    const str = node(RunTypeKind.string);
    const regexp = node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable, notSupported: true});
    const tuple = (child: RunType) => node(RunTypeKind.tuple, {children: [node(RunTypeKind.tupleMember, {child})]});
    const withRe = object(prop('x', str), prop('re', regexp, {optional: true}));
    expect(dataOnlyView([{x: 'a', re: /a/}], tuple(withRe), tuple(object(prop('x', str))), noRefs)).toEqual([{x: 'a'}]);
    const index = (key: number, child: RunType) => node(RunTypeKind.indexSignature, {index: node(key), child});
    const type = object(index(RunTypeKind.string, withRe), index(RunTypeKind.number, withRe));
    const dataOnly = object(index(RunTypeKind.string, object(prop('x', str))), index(RunTypeKind.number, object(prop('x', str))));
    expect(dataOnlyView({a: {x: 'a', re: /a/}, 0: {x: 'b', re: /b/}}, type, dataOnly, noRefs)).toEqual({
      a: {x: 'a'},
      0: {x: 'b'},
    });
  });

  it('gap: names a member, index value or union member holding non-data only deeper inside', () => {
    const str = node(RunTypeKind.string);
    const sym = () => node(RunTypeKind.symbol, {notSupported: true});
    const array = (child: RunType) => node(RunTypeKind.array, {child});
    const union = (...children: RunType[]) => node(RunTypeKind.union, {children});
    const index = (child: RunType) => node(RunTypeKind.indexSignature, {index: str, child});
    expect(heldNonDataGaps(object(prop('a', str), prop('tags', array(sym()))), noRefs)).toEqual(['$.tags']);
    expect(heldNonDataGaps(object(prop('b', object(prop('c', object(prop('s', sym())))))), noRefs)).toEqual(['$.b']);
    expect(heldNonDataGaps(object(prop('a', str), index(array(sym()))), noRefs)).toEqual(['$[key]']);
    expect(heldNonDataGaps(union(str, array(sym())), noRefs)).toEqual(['$|1']);
    expect(heldNonDataGaps(array(object(prop('a', str), prop('m', array(sym())))), noRefs)).toEqual(['$[].m']);
    const slot = (child: RunType) => node(RunTypeKind.tupleMember, {child});
    expect(heldNonDataGaps(node(RunTypeKind.tuple, {children: [slot(object(prop('m', array(sym()))))]}), noRefs)).toEqual([
      '$[0].m',
    ]);
    const set = node(RunTypeKind.class, {subKind: RunTypeSubKind.set, arguments: [slot(object(prop('m', array(sym()))))]});
    expect(heldNonDataGaps(set, noRefs)).toEqual(['$<0>.m']);
    // A methods-only object holds no data, as on the Go side.
    const method = node(RunTypeKind.methodSignature, {name: 'run'});
    expect(heldNonDataGaps(object(prop('a', str), prop('p', object(method))), noRefs)).toEqual(['$.p']);
    // A leaf non-data member is no gap: both sides drop it.
    expect(heldNonDataGaps(object(prop('a', str), prop('s', sym())), noRefs)).toEqual([]);
    // A `never` member, an empty object and a data member keep their owner data.
    expect(heldNonDataGaps(object(prop('o', object(prop('n', node(RunTypeKind.never))))), noRefs)).toEqual([]);
    expect(heldNonDataGaps(object(prop('o', object())), noRefs)).toEqual([]);
    expect(heldNonDataGaps(object(prop('o', array(node(RunTypeKind.never)))), noRefs)).toEqual([]);
  });

  it('mutates by removing and mistyping each member down a few levels', () => {
    const labels = mutationsOf({a: 1, nested: {b: 'x'}}).map((mutation) => mutation.label);
    expect(labels).toEqual([
      'mock with a removed',
      'mock with a wrong-typed',
      'mock with nested removed',
      'mock with nested wrong-typed',
      'mock with nested.b removed',
      'mock with nested.b wrong-typed',
    ]);
    const original = {a: 1};
    expect(mutationsOf(original)[0].value).toEqual({});
    expect(original).toEqual({a: 1});
  });
});

// Each container holds `slot()` where the shared fixture holds a string.
function holding(name: RunTypeKindName, slot: () => RunType): RunType {
  switch (name) {
    case 'union':
      return node(RunTypeKind.union, {children: [slot(), slot()]});
    case 'objectLiteral':
      return object(prop('a', slot()));
    case 'class':
      return node(RunTypeKind.class, {children: [prop('a', slot())]});
    case 'array':
      return node(RunTypeKind.array, {child: slot()});
    case 'tuple':
      return node(RunTypeKind.tuple, {children: [node(RunTypeKind.tupleMember, {child: slot()})]});
    default:
      return kindFixture(name);
  }
}
const symbolLeaf = () => node(RunTypeKind.symbol, {notSupported: true});
const symbolArray = () => node(RunTypeKind.array, {child: symbolLeaf()});
const leafKinds: RunTypeKindName[] = ['never', 'any', 'unknown', 'void', 'object', 'string', 'number', 'boolean', 'symbol'];
const moreLeafKinds: RunTypeKindName[] = ['bigint', 'null', 'undefined', 'regexp', 'literal', 'templateLiteral', 'enum'];
const memberKinds: RunTypeKindName[] = ['property', 'propertySignature', 'parameter', 'tupleMember', 'method', 'function'];
const restKinds: RunTypeKindName[] = ['promise', 'typeParameter', 'intersection', 'enumMember', 'rest', 'indexSignature'];
const lastKinds: RunTypeKindName[] = ['methodSignature', 'infer', 'callSignature', 'ref'];

describe('memberMismatchVisitor every kind has a row', () => {
  it('answers every kind against an empty object: objects compare members, every other kind compares nothing here', () => {
    expectKindRows<string[]>(
      [
        {kinds: ['objectLiteral', 'class'], is: ['$.a is kept in T but dropped by DataOnly<T>']},
        // arrays and tuples compare only against their own kind; unions, Maps and Sets go to the answers check
        {kinds: ['array', 'tuple', 'union'], is: []},
        {kinds: [...leafKinds, ...moreLeafKinds], is: []},
        // a ref the resolver cannot follow has nothing to compare
        {kinds: [...memberKinds, ...restKinds, ...lastKinds], is: []},
      ],
      (rt) => memberMismatchVisitor(rt, object(), noRefs)
    );
  });
  it('answers the container and native sub-shapes', () => {
    const arrayOf = (child: RunType) => node(RunTypeKind.array, {child});
    const tupleOf = (child: RunType) => node(RunTypeKind.tuple, {children: [node(RunTypeKind.tupleMember, {child})]});
    const typeA = () => object(prop('a', node(RunTypeKind.string)));
    expect(memberMismatchVisitor(arrayOf(typeA()), arrayOf(object()), noRefs)).toEqual([
      '$[].a is kept in T but dropped by DataOnly<T>',
    ]);
    expect(memberMismatchVisitor(tupleOf(typeA()), tupleOf(object()), noRefs)).toEqual([
      '$[0].a is kept in T but dropped by DataOnly<T>',
    ]);
    const date = node(RunTypeKind.class, {subKind: RunTypeSubKind.date, typeName: 'Date'});
    expect(memberMismatchVisitor(date, object(), noRefs)).toEqual([
      '$: the native Date in T is kind objectLiteral in DataOnly<T>',
    ]);
    expect(memberMismatchVisitor(date, node(RunTypeKind.class, {subKind: RunTypeSubKind.date}), noRefs)).toEqual([]);
    expect(memberMismatchVisitor(node(RunTypeKind.class, {subKind: RunTypeSubKind.nonSerializable}), object(), noRefs)).toEqual(
      []
    );
    expect(memberMismatchVisitor(typeA(), node(RunTypeKind.string), noRefs)).toEqual([
      '$: an object in T is kind string in DataOnly<T>',
    ]);
  });
});

describe('heldNonDataGapVisitor every kind has a row', () => {
  it('answers every kind holding symbol[]: a gap at each member and union arm, never at an item slot', () => {
    expectKindRows<string[]>(
      [
        {kinds: ['union'], is: ['$|0', '$|1']},
        {kinds: ['objectLiteral', 'class'], is: ['$.a']},
        // an item slot cannot be dropped: its non-data is the container's, found by the parent
        {kinds: ['array', 'tuple'], is: []},
        {kinds: [...leafKinds, ...moreLeafKinds, ...memberKinds, ...restKinds, ...lastKinds], is: []},
      ],
      (rt) => heldNonDataGaps(rt, noRefs),
      (name) => holding(name, symbolArray)
    );
  });
  it('answers the nested and Map sub-shapes', () => {
    const arrayOfObject = node(RunTypeKind.array, {child: object(prop('a', symbolArray()))});
    expect(heldNonDataGaps(arrayOfObject, noRefs)).toEqual(['$[].a']);
    const map = node(RunTypeKind.class, {
      subKind: RunTypeSubKind.map,
      arguments: [
        node(RunTypeKind.parameter, {child: node(RunTypeKind.string)}),
        node(RunTypeKind.parameter, {child: object(prop('b', symbolArray()))}),
      ],
    });
    expect(heldNonDataGaps(map, noRefs)).toEqual(['$<1>.b']);
    expect(heldNonDataGaps(object(prop('a', symbolLeaf())), noRefs)).toEqual([]);
  });
});

describe('holdsNoDataVisitor every kind has a row', () => {
  it('answers every kind holding a non-data leaf: containers whose every slot is non-data hold no data', () => {
    expectKindRows<boolean>(
      [
        {kinds: ['union', 'objectLiteral', 'class', 'array', 'tuple'], is: true},
        // a member kind is never a value; a leaf holds data unless flagged `notSupported` itself (the Go ValueNonData)
        {kinds: [...leafKinds, ...moreLeafKinds, ...memberKinds, ...restKinds, ...lastKinds], is: false},
      ],
      (rt) => holdsNoDataVisitor(rt, noRefs),
      (name) => holding(name, symbolLeaf)
    );
  });
  it('answers the flag, empty, never and Map sub-shapes', () => {
    expect(holdsNoDataVisitor(node(RunTypeKind.string, {notSupported: true}), noRefs)).toBe(true);
    expect(holdsNoDataVisitor(node(RunTypeKind.union, {children: []}), noRefs)).toBe(false);
    expect(holdsNoDataVisitor(node(RunTypeKind.union, {children: [symbolLeaf(), node(RunTypeKind.string)]}), noRefs)).toBe(false);
    expect(holdsNoDataVisitor(object(prop('a', node(RunTypeKind.never))), noRefs)).toBe(false);
    expect(holdsNoDataVisitor(object(prop('a', node(RunTypeKind.never)), prop('b', symbolLeaf())), noRefs)).toBe(false);
    expect(holdsNoDataVisitor(object(), noRefs)).toBe(false);
    expect(holdsNoDataVisitor(node(RunTypeKind.array, {child: node(RunTypeKind.never)}), noRefs)).toBe(false);
    const set = node(RunTypeKind.class, {
      subKind: RunTypeSubKind.set,
      arguments: [node(RunTypeKind.parameter, {child: symbolLeaf()})],
    });
    expect(holdsNoDataVisitor(set, noRefs)).toBe(true);
  });
});
