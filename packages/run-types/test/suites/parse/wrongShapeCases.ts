// Shared by the Node parse suite and the scriptc strict suite: both runtimes must report the same `expected`, `path`
// and `got`, so a scriptc wording change fails the suite.

export enum Color {
  Red = 'red',
  Blue = 'blue',
}

export interface Shape {
  id: number;
  tags: string[];
  at: Date;
  pair: [string, number];
  labels: Set<string>;
  counts: Map<string, number>;
  scores: Record<string, number>;
  nested: {n: number};
  big: bigint;
  lit: 'x';
  mode: 'on' | 'off';
  color: Color;
  opt?: number;
  either: string | number;
}

export const shapeSample: Shape = {
  id: 1,
  tags: ['a'],
  at: new Date('2026-01-01T00:00:00.000Z'),
  pair: ['p', 2],
  labels: new Set(['x']),
  counts: new Map([['k', 3]]),
  scores: {s: 7},
  nested: {n: 4},
  big: 5n,
  lit: 'x',
  mode: 'on',
  color: Color.Red,
  opt: 6,
  either: 'e',
};

const validWire =
  '"id":1,"tags":["a"],"at":"2026-01-01T00:00:00.000Z","pair":["p",2],"labels":["x"],"counts":[["k",3]],"scores":{"s":7},"nested":{"n":4},"big":"5","lit":"x","mode":"on","color":"red","opt":6,"either":"e"';

// The valid wire with one member replaced (or dropped, when value is empty).
function wireWith(member: string, value: string): string {
  const start = validWire.indexOf(`"${member}":`);
  const valueStart = start + member.length + 3;
  let end = valueStart;
  let depth = 0;
  for (; end < validWire.length; end++) {
    const ch = validWire[end];
    if (ch === '[' || ch === '{') depth++;
    if (ch === ']' || ch === '}') depth--;
    if (ch === ',' && depth === 0) break;
  }
  if (value === '') {
    const before = validWire.slice(0, start);
    const after = validWire.slice(end + 1);
    return `{${before}${after}}`.replace(',}', '}');
  }
  return `{${validWire.slice(0, valueStart)}${value}${validWire.slice(end)}}`;
}

export interface WrongShapeCase {
  name: string;
  json: string;
  expected: string;
  path: string;
  got: string;
  // The Node decoder checks only what it converts; it returns the value for a shape it never touches.
  nodeDecoderThrows: boolean;
}

export const validShapeJson = `{${validWire}}`;

export const wrongShapeCases: WrongShapeCase[] = [
  {name: 'root is not an object', json: '5', expected: 'object', path: '$', got: 'number', nodeDecoderThrows: true},
  {
    name: 'number is a string',
    json: wireWith('id', '"1"'),
    expected: 'number',
    path: '$.id',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'required member is missing',
    json: wireWith('id', ''),
    expected: 'number',
    path: '$.id',
    got: 'undefined',
    nodeDecoderThrows: false,
  },
  {
    name: 'array is a string',
    json: wireWith('tags', '"a"'),
    expected: 'array',
    path: '$.tags',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'array item is a number',
    json: wireWith('tags', '["a",1]'),
    expected: 'string',
    path: '$.tags[1]',
    got: 'number',
    nodeDecoderThrows: false,
  },
  {name: 'Date is a number', json: wireWith('at', '5'), expected: 'string', path: '$.at', got: 'number', nodeDecoderThrows: true},
  {
    name: 'tuple is too short',
    json: wireWith('pair', '["p"]'),
    expected: 'tuple',
    path: '$.pair',
    got: 'array',
    nodeDecoderThrows: false,
  },
  {
    name: 'Set is an object',
    json: wireWith('labels', '{}'),
    expected: 'array',
    path: '$.labels',
    got: 'object',
    nodeDecoderThrows: true,
  },
  {
    name: 'Map entry is not a pair',
    json: wireWith('counts', '[["k",3,4]]'),
    expected: 'tuple',
    path: '$.counts[0]',
    got: 'array',
    nodeDecoderThrows: true,
  },
  {
    name: 'Map value is a string',
    json: wireWith('counts', '[["k","3"]]'),
    expected: 'number',
    path: '$.counts[0][1]',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'record is an array',
    json: wireWith('scores', '[7]'),
    expected: 'object',
    path: '$.scores',
    got: 'array',
    nodeDecoderThrows: false,
  },
  {
    name: 'record value is a string',
    json: wireWith('scores', '{"s":"7"}'),
    expected: 'number',
    path: '$.scores.s',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'object is null',
    json: wireWith('nested', 'null'),
    expected: 'object',
    path: '$.nested',
    got: 'null',
    nodeDecoderThrows: true,
  },
  {
    name: 'nested number is a boolean',
    json: wireWith('nested', '{"n":true}'),
    expected: 'number',
    path: '$.nested.n',
    got: 'boolean',
    nodeDecoderThrows: false,
  },
  {
    name: 'bigint is a number',
    json: wireWith('big', '5'),
    expected: 'string',
    path: '$.big',
    got: 'number',
    nodeDecoderThrows: true,
  },
  {
    name: 'literal is another string',
    json: wireWith('lit', '"y"'),
    expected: 'literal',
    path: '$.lit',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'literal union is another string',
    json: wireWith('mode', '"no"'),
    expected: 'union',
    path: '$.mode',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'enum is another string',
    json: wireWith('color', '"green"'),
    expected: 'enum',
    path: '$.color',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'optional member is a string',
    json: wireWith('opt', '"6"'),
    expected: 'number',
    path: '$.opt',
    got: 'string',
    nodeDecoderThrows: false,
  },
  {
    name: 'union is a boolean',
    json: wireWith('either', 'true'),
    expected: 'union',
    path: '$.either',
    got: 'boolean',
    nodeDecoderThrows: false,
  },
];
