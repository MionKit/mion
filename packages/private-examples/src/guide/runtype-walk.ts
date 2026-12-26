import {
  RunTypeKind,
  type RunType,
  type RunTypeKindValue,
} from '@mionjs/run-types';
import {getRunType} from '@mionjs/run-types';

type Order = {
  id: string;
  total: number;
  items: {sku: string; qty: number}[];
  status: 'open' | 'shipped' | 'cancelled';
};

// start-walk
function describeVisitor(rt: RunType): string {
  const kind = rt.kind as RunTypeKindValue;
  switch (kind) {
    // leaves: no inner types
    case RunTypeKind.string:
      return 'string';
    case RunTypeKind.number:
      return 'number';
    case RunTypeKind.boolean:
      return 'boolean';
    case RunTypeKind.bigint:
      return 'bigint';
    case RunTypeKind.symbol:
      return 'symbol';
    case RunTypeKind.null:
      return 'null';
    case RunTypeKind.undefined:
      return 'undefined';
    case RunTypeKind.void:
      return 'void';
    case RunTypeKind.never:
      return 'never';
    case RunTypeKind.any:
      return 'any';
    case RunTypeKind.unknown:
      return 'unknown';
    case RunTypeKind.object:
      return 'object';
    case RunTypeKind.regexp:
      return 'RegExp';
    case RunTypeKind.templateLiteral:
      return 'string'; // a `${...}` template
    case RunTypeKind.literal: // the value itself
      if (typeof rt.literal === 'bigint') return `${rt.literal}n`;
      if (typeof rt.literal === 'symbol') return 'unique symbol';
      return JSON.stringify(rt.literal);
    case RunTypeKind.enum:
      return (rt.values as unknown[])
        .map((value) => JSON.stringify(value))
        .join(' | ');

    // single child: recurse into `child`
    case RunTypeKind.array:
      return `${describeVisitor(rt.child as RunType)}[]`;
    case RunTypeKind.promise:
      return `Promise<${describeVisitor(rt.child as RunType)}>`;
    case RunTypeKind.rest:
      return `...${describeVisitor(rt.child as RunType)}[]`;
    case RunTypeKind.tupleMember:
      return `${describeVisitor(rt.child as RunType)}${rt.optional ? '?' : ''}`;

    // containers: recurse over `children`
    case RunTypeKind.tuple:
      return `[${(rt.children as RunType[]).map(describeVisitor).join(', ')}]`;
    case RunTypeKind.union:
      return (rt.children as RunType[]).map(describeVisitor).join(' | ');
    case RunTypeKind.intersection:
      return (rt.children as RunType[]).map(describeVisitor).join(' & ');
    case RunTypeKind.objectLiteral:
      return `{ ${(rt.children as RunType[]).map(describeVisitor).join('; ')} }`;

    // members: `name`, `optional` and the member's own `child`
    case RunTypeKind.property:
    case RunTypeKind.propertySignature:
    case RunTypeKind.parameter:
      return `${rt.name as string}${rt.optional ? '?' : ''}: ${describeVisitor(rt.child as RunType)}`;

    // a key type and a value type
    case RunTypeKind.indexSignature:
      return `[key: ${describeVisitor(rt.index as RunType)}]: ${describeVisitor(rt.child as RunType)}`;

    // callables: recurse over `parameters` and `return`
    case RunTypeKind.function:
    case RunTypeKind.method:
    case RunTypeKind.methodSignature:
    case RunTypeKind.callSignature:
      return `(${(rt.parameters as RunType[]).map(describeVisitor).join(', ')}) => ${describeVisitor(rt.return as RunType)}`;

    // builtins (Date, Map, Set, Temporal) have no children: print the name
    case RunTypeKind.class:
      return rt.children
        ? `{ ${(rt.children as RunType[]).map(describeVisitor).join('; ')} }`
        : String(rt.typeName ?? 'object');

    // rare in data shapes
    case RunTypeKind.typeParameter:
    case RunTypeKind.infer:
    case RunTypeKind.ref:
    case RunTypeKind.enumMember:
      return `/* kind ${String(rt.kind)} */`;
    default: {
      kind satisfies never; // TypeScript reports any kind the switch misses
      return `/* kind ${String(rt.kind)} */`;
    }
  }
}

const orderRT = getRunType<Order>();
console.log(describeVisitor(orderRT));
// { id: string; total: number; items: { sku: string; qty: number }[]; status: "cancelled" | "open" | "shipped" }
// end-walk
