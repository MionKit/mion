// Phase 2 fuzzes the TYPES themselves, where Phase 1 fuzzes values: each random type becomes a real
// declaration with one createX<T>() / getRunTypeId<T>() call site per family, and the whole
// Go resolver → plugin → runtime pipeline must handle it without crashing.
//
// The space is intentionally adversarial — not just clean DTOs:
//   - scalars + literals + `Date` / `RegExp` / `bigint`,
//   - arrays, tuples (labeled + unlabeled — labels are id data), objects
//     (optional / readonly / method / non-ident keys),
//   - index signatures + `Record<…>`, unions, intersections,
//   - native builtins `Map` / `Set` / `Promise`,
//   - non-serialisable kinds: `function`, `symbol`, `any` / `unknown` /
//     `never` / `void` / `undefined`,
//   - named declarations: `interface` (incl. RECURSIVE / circular), `declare
//     class` (with methods), `enum`.
//
// Whether a generated type is fully serialisable is NOT a generation-time
// concern — the resolver's own diagnostics classify it at run time
// (typeFuzzRunner.ts), and the oracle tier is chosen from that. So the generator
// is free to emit anything that type-checks; robustness (no crash, valid emit)
// is policed on everything, the strong value oracles only on the serialisable
// subset.
//
// Everything draws from the global `Math.random`, so wrapping a generation in
// `withSeededRandom(seed, …)` (seededRng.ts) replays the whole type — decls and
// all — byte-for-byte from one seed.

// --- abstract shape model ---

export type TypeShape =
  | {kind: 'number'}
  | {kind: 'string'}
  | {kind: 'boolean'}
  | {kind: 'bigint'}
  | {kind: 'null'}
  | {kind: 'undefined'}
  | {kind: 'date'}
  | {kind: 'url'}
  | {kind: 'regexp'}
  | {kind: 'literal'; value: string | number | boolean}
  | {kind: 'any'}
  | {kind: 'unknown'}
  | {kind: 'never'}
  | {kind: 'void'}
  | {kind: 'symbol'}
  | {kind: 'array'; elem: TypeShape; structural?: CollectionStructural}
  // `labels` names every slot (parallel to elems, all-or-nothing — the TS
  // grammar) and renders `[k0: A, k1: B]`; the schema side renders the
  // tsLabels dialect keyword. Generated only under `GenOptions.tupleLabels`.
  // `optionalFrom`: elems from this index on are optional (`B?`); `rest`: a trailing `...C[]` whose label, when
  // labelled, is `labels[elems.length]`. Both only under `GenOptions.tupleOptionalRest`.
  | {kind: 'tuple'; elems: TypeShape[]; labels?: string[]; optionalFrom?: number; rest?: TypeShape}
  | {kind: 'object'; props: PropShape[]; index?: TypeShape; indexKey?: IndexKeyKind[]}
  // `key`: a format on the key type, `Record<TF.Email, V>`; generated only under `keyFormats`.
  | {kind: 'record'; value: TypeShape; key?: FormatLeafName; structural?: ObjectStructural}
  | {kind: 'union'; members: TypeShape[]}
  | {kind: 'intersection'; members: TypeShape[]}
  // A Set takes the ARRAY structural bag (it is an array on the wire), a Map
  // the two count keys of it; both generated only under `structuralFormats`.
  | {kind: 'map'; key: TypeShape; value: TypeShape; structural?: CollectionStructural}
  | {kind: 'set'; elem: TypeShape; structural?: CollectionStructural}
  | {kind: 'promise'; value: TypeShape}
  | {kind: 'function'; params: TypeShape[]; ret: TypeShape}
  // Non-serialisable native binary kinds (DataOnly strips them to `never`).
  | {kind: 'arraybuffer'}
  | {kind: 'sharedarraybuffer'}
  | {kind: 'dataview'}
  | {kind: 'typedarray'; name: TypedArrayName}
  // Type-format leaves (branded string/number constraints).
  | {kind: 'format'; name: FormatLeafName}
  | {kind: 'ref'; name: string};

/** The format-leaf vocabulary the generator draws from. Two rules govern it:
 *
 *  COVERAGE — every format feature the product ships must be generatable:
 *  all 19 `BrandBySchemaFormat` keyword rows, both content keywords, and
 *  representative param constraints (length / pattern / numeric bounds), so
 *  every lane's oracles (mock / validate / encode / translate) can
 *  reach every feature under random composition.
 *
 *  NO DUPLICATION — `tsText` spells the SHIPPED brand (`TF.*`, imported by
 *  the fixture preamble below), never a hand-written restatement of its
 *  encoding. The `schema` field is the keyword row under test, not a copy of
 *  a type: when a brand's lowering changes, the type-first side moves
 *  automatically and the id oracles fail LOUDLY at the exact leaf — the
 *  opposite of the retired hand-copied aliases, which drifted silently until
 *  they surfaced as mystery id mismatches hundreds of types into a soak
 *  (the `email` incident).
 *
 *  `valid` values satisfy the format; `counter` values satisfy the BASE kind
 *  but fail the format; `test` is a reference predicate for the OFFLINE
 *  oracle only (shapeValue.unit) — the integration lanes always defer to the
 *  real engine. **/
export type FormatLeafName =
  // Param constraints (the mechanical keyword↔param rows).
  | 'emailish'
  | 'minLen50'
  | 'maxLen8'
  | 'patternA'
  | 'integer'
  | 'min0max100'
  // The 19 `format:` keyword rows (BrandBySchemaFormat).
  | 'email'
  | 'idnEmail'
  | 'uuid'
  | 'date'
  | 'time'
  | 'dateTime'
  | 'hostname'
  | 'idnHostname'
  | 'ipv4'
  | 'ipv6'
  | 'uri'
  | 'uriReference'
  | 'uriTemplate'
  | 'iri'
  | 'iriReference'
  | 'stringDuration'
  | 'regex'
  | 'jsonPointer'
  | 'relativeJsonPointer'
  // The content keywords.
  | 'base64'
  | 'jsonContent'
  // Have no JSON Schema keyword.
  | 'mixedCase'
  | 'cityName'
  | 'creditCard'
  | 'min5max50';

/** Structural constraint params the generator can attach to an array / Set /
 *  Map / record shape. Rendered through the SHIPPED `TF.FormattedArray` /
 *  `TF.FormattedSet` / `TF.FormattedMap` / `TF.FormattedObject` wrappers;
 *  generated ONLY under `GenOptions.structuralFormats` so the value /
 *  roundtrip lanes never see them (their value generators don't enforce the
 *  constraints — id convergence is the only oracle here).
 *
 *  One bag for the three collection families, matching the shipped
 *  `FormattedCollectionParams`. **/
export interface CollectionStructural {
  uniqueItems?: true;
  minItems?: number;
  maxItems?: number;
  /** `contains` with a PINNED child: the plain number for an array or Set
   *  (`{type: 'number'}` ↔ `rt$child: number`), the tuple `[unknown, number]`
   *  for a Map, whose entry is its `[key, value]` pair. min 1 spells NO
   *  minContains on the schema side (the Contains default). Rendered as the raw
   *  __rtContains sentinel. `own` takes the collection's own item type instead, so every item matches. **/
  contains?: {min: number; max?: number; own?: true};
}
export interface ObjectStructural {
  minProperties?: number;
  maxProperties?: number;
  /** Fixed vocabulary (the pinned door leg): '^n_' keys map to numbers. **/
  patternProps?: true;
  /** Fixed typed child (the pinned ShortKeys twin): string & maxLength 3. **/
  propNames?: true;
}

/** The email pattern the fuzz brand carries (fixture alias + oracle predicate
 *  share it). Deliberately backslash-free — see FUZZ_FORMAT_PREAMBLE. **/
export const FUZZ_EMAIL_PATTERN = '^[a-z0-9.]+@[a-z0-9-]+[.][a-z]{2,}$';
export interface FormatLeafSpec {
  family: 'string' | 'number' | 'bigint';
  tsText: string;
  schema: Record<string, unknown>;
  /** Drawn only by a lane that asks for `ALL_FORMAT_LEAVES`. **/
  lateLeaf?: true;
  valid: readonly (string | number | bigint)[];
  counter: readonly (string | number | bigint)[];
  /** Reference predicate (base-kind check INCLUDED) for the offline oracle in
   *  shapeValue.unit — the integration lanes still defer to the real engine. **/
  test: (value: unknown) => boolean;
}
export const FORMAT_LEAVES: Record<FormatLeafName, FormatLeafSpec> = {
  // --- param constraints -----------------------------------------------------
  // A plain pattern brand sharing FUZZ_EMAIL_PATTERN with its schema twin and
  // its predicate; flags 'u' because the `pattern` keyword compiles in unicode
  // mode. NOT the `email` format keyword — that is the `email` leaf below,
  // spelled as the brand the keyword actually lowers to.
  emailish: {
    family: 'string',
    tsText: `TF.String<{pattern: {source: '${FUZZ_EMAIL_PATTERN}'; flags: 'u'}}>`,
    schema: {type: 'string', pattern: FUZZ_EMAIL_PATTERN},
    valid: ['ada@example.com', 'bob.builder@test.org'],
    counter: ['plain words', 'missing-at.example.com'],
    test: (value) => typeof value === 'string' && new RegExp(FUZZ_EMAIL_PATTERN).test(value),
  },
  // minLength 50, NOT a small bound: a bound in the middle of the random
  // string-length distribution (uniform over [1, 100]) keeps both the valid
  // and the failing side dense under random draws.
  minLen50: {
    family: 'string',
    tsText: 'TF.String<{minLength: 50}>',
    schema: {type: 'string', minLength: 50},
    valid: ['this-string-is-definitely-at-least-fifty-characters-long', 'x'.repeat(60)],
    counter: ['short', ''],
    test: (value) => typeof value === 'string' && value.length >= 50,
  },
  maxLen8: {
    family: 'string',
    tsText: 'TF.String<{maxLength: 8}>',
    schema: {type: 'string', maxLength: 8},
    valid: ['short', ''],
    counter: ['definitely longer than eight'],
    test: (value) => typeof value === 'string' && value.length <= 8,
  },
  patternA: {
    family: 'string',
    // flags 'u': the schema twin spells this as the `pattern` keyword, which
    // the door compiles in unicode mode, so the type-first side has to say so
    // too for the two to converge on one id.
    tsText: "TF.String<{pattern: {source: '^a'; flags: 'u'}}>",
    schema: {type: 'string', pattern: '^a'},
    valid: ['abc', 'a'],
    counter: ['b-side', 'zzz'],
    test: (value) => typeof value === 'string' && /^a/.test(value),
  },
  integer: {
    family: 'number',
    tsText: 'TF.Integer',
    schema: {type: 'integer'},
    valid: [0, 42, -3],
    counter: [1.5, -0.25],
    test: (value) => typeof value === 'number' && Number.isInteger(value),
  },
  min0max100: {
    family: 'number',
    tsText: 'TF.Number<{min: 0; max: 100}>',
    schema: {type: 'number', minimum: 0, maximum: 100},
    valid: [0, 50, 100],
    counter: [-1, 101.5],
    test: (value) => typeof value === 'number' && value >= 0 && value <= 100,
  },
  // --- the 19 `format:` keyword rows ----------------------------------------
  // EmailAddress, not Email: the keyword means the full RFC 5321 grammar (see
  // BrandBySchemaFormat). The old hand-copied leaf paired this keyword with a
  // pattern brand and could never converge — the incident that led to the
  // no-duplication rule above.
  email: {
    family: 'string',
    tsText: 'TF.EmailAddress',
    schema: {type: 'string', format: 'email'},
    valid: ['ada@example.com', 'bob.builder@test.org'],
    counter: ['plain words', 'missing-at.example.com'],
    test: (value) => typeof value === 'string' && /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(value),
  },
  idnEmail: {
    family: 'string',
    tsText: 'TF.IdnEmail',
    schema: {type: 'string', format: 'idn-email'},
    valid: ['ada@example.com', 'züri@example.com'],
    counter: ['plain words', 'missing-at.example.com'],
    test: (value) => typeof value === 'string' && /^[^\s@]+@[^\s@]+\.[^\s@]+$/u.test(value),
  },
  uuid: {
    family: 'string',
    tsText: 'TF.UUID',
    schema: {type: 'string', format: 'uuid'},
    valid: ['3f2504e0-4f89-41d3-9a0c-0305e82c3301', 'f47ac10b-58cc-4372-a567-0e02b2c3d479'],
    counter: ['not-a-uuid', '12345'],
    test: (value) => typeof value === 'string' && /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(value),
  },
  date: {
    family: 'string',
    tsText: 'TF.StringDate',
    schema: {type: 'string', format: 'date'},
    valid: ['2024-01-15', '1999-12-31'],
    counter: ['15-01-2024', 'not-a-date'],
    test: (value) => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value),
  },
  time: {
    family: 'string',
    tsText: 'TF.StringTime',
    schema: {type: 'string', format: 'time'},
    // TF.StringTime's default is {format: 'ISO'} — RFC 3339 full-time, which
    // REQUIRES the trailing Z / ±HH:MM offset (isTimeString_ISO_TZ). A bare
    // 'HH:mm:ss' never validated; the old pool just predated this leaf being
    // drawn by the fixed-seed lanes.
    valid: ['12:30:45Z', '23:59:59+02:00'],
    counter: ['25:99:99x', 'not-a-time'],
    test: (value) => typeof value === 'string' && /^\d{2}:\d{2}:\d{2}/.test(value) && !/x$/.test(value),
  },
  dateTime: {
    family: 'string',
    tsText: 'TF.StringDateTime',
    schema: {type: 'string', format: 'date-time'},
    valid: ['2024-01-15T12:30:45Z', '1999-12-31T23:59:59Z'],
    counter: ['2024-01-15 12:30:45x', 'not-a-datetime'],
    test: (value) => typeof value === 'string' && /^\d{4}-\d{2}-\d{2}[Tt ]\d{2}:\d{2}/.test(value) && !/x$/.test(value),
  },
  hostname: {
    family: 'string',
    tsText: 'TF.Hostname',
    schema: {type: 'string', format: 'hostname'},
    valid: ['example.com', 'localhost'],
    counter: ['-bad', 'under_score'],
    test: (value) =>
      typeof value === 'string' &&
      /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$/.test(value) &&
      value.length <= 253,
  },
  idnHostname: {
    family: 'string',
    tsText: 'TF.IdnHostname',
    schema: {type: 'string', format: 'idn-hostname'},
    valid: ['example.com', 'bücher.example'],
    counter: ['-bad', 'has space'],
    test: (value) => typeof value === 'string' && value.length > 0 && !/[\s_]/.test(value) && !/^-|-$/.test(value),
  },
  ipv4: {
    family: 'string',
    tsText: 'TF.IPv4',
    schema: {type: 'string', format: 'ipv4'},
    valid: ['192.168.0.1', '8.8.8.8'],
    counter: ['not-an-ip', '1.2.3'],
    test: (value) => typeof value === 'string' && /^(\d{1,3}\.){3}\d{1,3}$/.test(value),
  },
  ipv6: {
    family: 'string',
    tsText: 'TF.IPv6',
    schema: {type: 'string', format: 'ipv6'},
    valid: ['::1', '2001:db8::8a2e:370:7334'],
    counter: ['not-an-ip', '192.168.0.1'],
    test: (value) => typeof value === 'string' && value.includes(':') && /^[0-9A-Fa-f:.]+$/.test(value),
  },
  uri: {
    family: 'string',
    tsText: 'TF.Uri',
    schema: {type: 'string', format: 'uri'},
    valid: ['https://example.com/a', 'mailto:ada@example.com'],
    counter: ['../relative', 'a b'],
    test: (value) => typeof value === 'string' && /^[A-Za-z][A-Za-z0-9+\-.]*:\S*$/.test(value) && !/[^\x00-\x7F]/.test(value),
  },
  uriReference: {
    family: 'string',
    tsText: 'TF.UriReference',
    schema: {type: 'string', format: 'uri-reference'},
    valid: ['/abs/path', '#frag'],
    counter: ['a b', 'http://example.com/ä'],
    test: (value) => typeof value === 'string' && !/[\s]/.test(value) && !/[^\x00-\x7F]/.test(value),
  },
  uriTemplate: {
    family: 'string',
    tsText: 'TF.UriTemplate',
    schema: {type: 'string', format: 'uri-template'},
    valid: ['http://example.com/{id}', '{/path*}'],
    counter: ['http://example.com/{id', 'a b'],
    test: (value) =>
      typeof value === 'string' &&
      /^(?:[^\x00-\x20"'<>\\^\x60{|}\x7F]|\{[+#./;?&=,!@|]?(?:[A-Za-z0-9_]|%[0-9A-Fa-f]{2})(?:\.?(?:[A-Za-z0-9_]|%[0-9A-Fa-f]{2}))*(?::[1-9][0-9]{0,3}|\*)?(?:,(?:[A-Za-z0-9_]|%[0-9A-Fa-f]{2})(?:\.?(?:[A-Za-z0-9_]|%[0-9A-Fa-f]{2}))*(?::[1-9][0-9]{0,3}|\*)?)*\})*$/.test(
        value
      ),
  },
  iri: {
    family: 'string',
    tsText: 'TF.Iri',
    schema: {type: 'string', format: 'iri'},
    valid: ['https://example.com/päth', 'mailto:ada@example.com'],
    counter: ['../päth', 'a b'],
    test: (value) => typeof value === 'string' && /^[A-Za-z][A-Za-z0-9+\-.]*:\S*$/.test(value),
  },
  iriReference: {
    family: 'string',
    tsText: 'TF.IriReference',
    schema: {type: 'string', format: 'iri-reference'},
    valid: ['/relative/päth', '#フラグ'],
    counter: ['a b'],
    test: (value) => typeof value === 'string' && !/[\s]/.test(value),
  },
  stringDuration: {
    family: 'string',
    tsText: 'TF.StringDuration',
    schema: {type: 'string', format: 'duration'},
    valid: ['P4DT12H30M5S', 'P2W'],
    counter: ['P1Y2D', 'PT0.5S'],
    test: (value) =>
      typeof value === 'string' &&
      /^P(?:\d+W|(?:\d+Y(?:\d+M(?:\d+D)?)?|\d+M(?:\d+D)?|\d+D)(?:T(?:\d+H(?:\d+M(?:\d+S)?)?|\d+M(?:\d+S)?|\d+S))?|T(?:\d+H(?:\d+M(?:\d+S)?)?|\d+M(?:\d+S)?|\d+S))$/.test(
        value
      ),
  },
  regex: {
    family: 'string',
    tsText: 'TF.RegexString',
    schema: {type: 'string', format: 'regex'},
    valid: ['^a.*b$', '[0-9]+'],
    counter: ['(unclosed', '+dangling'],
    test: (value) => {
      if (typeof value !== 'string') return false;
      try {
        new RegExp(value);
        return true;
      } catch {
        return false;
      }
    },
  },
  jsonPointer: {
    family: 'string',
    tsText: 'TF.JsonPointer',
    schema: {type: 'string', format: 'json-pointer'},
    valid: ['/store/book/0', '/a~1b'],
    counter: ['no-leading-slash', '/a~2b'],
    test: (value) => typeof value === 'string' && /^(?:\/(?:[^~\/]|~[01])*)*$/.test(value),
  },
  relativeJsonPointer: {
    family: 'string',
    tsText: 'TF.RelativeJsonPointer',
    schema: {type: 'string', format: 'relative-json-pointer'},
    valid: ['1/foo', '2#'],
    counter: ['01', '/foo'],
    test: (value) => typeof value === 'string' && /^(?:0|[1-9][0-9]*)(?:#|(?:\/(?:[^~\/]|~[01])*)*)$/.test(value),
  },
  // --- the content keywords ---------------------------------------------------
  base64: {
    family: 'string',
    tsText: 'TF.Base64',
    schema: {type: 'string', contentEncoding: 'base64'},
    valid: ['', 'QQ==', 'SGVsbG8='],
    counter: ['QQ=', 'not base64!'],
    test: (value) => typeof value === 'string' && /^(?:[A-Za-z0-9+/]{4})*(?:[A-Za-z0-9+/]{2}==|[A-Za-z0-9+/]{3}=)?$/.test(value),
  },
  jsonContent: {
    family: 'string',
    tsText: 'TF.JsonContent',
    schema: {type: 'string', contentMediaType: 'application/json'},
    valid: ['{}', '7', 'true'],
    counter: ['not json', '{'],
    test: (value) => {
      if (typeof value !== 'string') return false;
      try {
        JSON.parse(value);
        return true;
      } catch {
        return false;
      }
    },
  },
  // 'MiXeD' and 'mixed' become equal, so collections drop a value.
  mixedCase: {
    family: 'string',
    tsText:
      "TF.String<{maxLength: 9; transform: {lowercase: true}; mockSamples: ['MiXeD', 'mixed', 'UPPER', 'Two Words', 'x1', 'Y2']}>",
    schema: {type: 'string', maxLength: 9},
    lateLeaf: true,
    valid: ['short', 'MiXeD'],
    counter: ['longer than nine'],
    test: (value) => typeof value === 'string' && value.length <= 9,
  },
  cityName: {
    family: 'string',
    tsText: "TF.String<{generator: 'city'; minLength: 5; maxLength: 12}>",
    schema: {type: 'string', minLength: 5, maxLength: 12},
    lateLeaf: true,
    valid: ['Lisbon', 'Springfield'],
    counter: ['Rome', 'longer than twelve'],
    test: (value) => typeof value === 'string' && value.length >= 5 && value.length <= 12,
  },
  creditCard: {
    family: 'string',
    tsText: 'TF.CreditCard',
    schema: {type: 'string'},
    lateLeaf: true,
    valid: ['4111111111111111', '378282246310005'],
    counter: ['4111', 'no card'],
    test: (value) => typeof value === 'string' && /^\d(?:[ -]?\d){11,18}$/.test(value),
  },
  min5max50: {
    family: 'bigint',
    tsText: 'TF.BigInt<{min: 5n; max: 50n; multipleOf: 5n}>',
    schema: {type: 'string'},
    lateLeaf: true,
    valid: [5n, 25n, 50n],
    counter: [0n, 7n, 55n],
    test: (value) => typeof value === 'bigint' && value >= 5n && value <= 50n && value % 5n === 0n,
  },
};
export const ALL_FORMAT_LEAVES = Object.keys(FORMAT_LEAVES) as readonly FormatLeafName[];
/** The default pool, drawn by index: a new name here changes the type of every pinned seed. **/
export const FORMAT_LEAF_NAMES = ALL_FORMAT_LEAVES.filter((name) => !FORMAT_LEAVES[name].lateLeaf);

/** The format leaves whose values have a JSON maximum: every number leaf (a
 *  number always spells at most 24 bytes) and the one bounded string leaf. The
 *  json-size lane's `formatLeafPool`. **/
export const BOUNDED_FORMAT_LEAVES: readonly FormatLeafName[] = (Object.keys(FORMAT_LEAVES) as FormatLeafName[]).filter(
  (name) => FORMAT_LEAVES[name].family === 'number' || name === 'maxLen8'
);

/** The package import, never `src/`: `DataOnly` comes from the package too, and with two copies of the brand symbols
 *  it takes a formatted array apart. **/
export const FUZZ_FORMAT_PREAMBLE = "import type * as TF from '@mionjs/run-types/formats';";

/** Reads the `structural` field, never a kind list: a stale kind list once let bounded Sets and Maps into an
 *  oracle whose value generator ignores their constraints. Every reader goes through here. **/
export function hasStructuralParams(shape: TypeShape): boolean {
  return 'structural' in shape && shape.structural !== undefined;
}

// Walk every shape a generated type reaches (declaration members and the root),
// stopping at the first hit. Shared by the two whole-type predicates below.
function anyShape(gen: GeneratedType, predicate: (shape: TypeShape) => boolean): boolean {
  let found = false;
  const walk = (shape: TypeShape): void => {
    if (found) return;
    if (predicate(shape)) {
      found = true;
      return;
    }
    childShapes(shape).forEach(walk);
  };
  for (const decl of gen.decls) declShapes(decl).forEach(walk);
  walk(gen.root);
  return found;
}

/** True when any shape in the generated type renders a `TF.*` spelling —
 *  format leaves or structural array/record/set/map decorations — i.e.
 *  exactly when the renderers must prepend a format preamble. **/
export function usesFormatLeaves(gen: GeneratedType): boolean {
  return anyShape(gen, (shape) => shape.kind === 'format' || hasStructuralParams(shape));
}

/** True when any shape in the generated type carries a structural params bag.
 *  A lane whose VALUE generator does not model the collection keywords must gate
 *  its conformance oracles on this. **/
export function genHasStructuralParams(gen: GeneratedType): boolean {
  return anyShape(gen, hasStructuralParams);
}

/** Every direct child shape of a node (shared by the small walkers here and
 *  the convert lane's convertibility filter). **/
export function childShapes(shape: TypeShape): TypeShape[] {
  switch (shape.kind) {
    case 'array':
    case 'set':
      return [shape.elem];
    case 'record':
    case 'promise':
      return [shape.value];
    case 'map':
      return [shape.key, shape.value];
    case 'tuple':
      return tupleChildren(shape);
    case 'union':
    case 'intersection':
      return shape.members;
    case 'function':
      return [...shape.params, shape.ret];
    case 'object':
      return [...shape.props.map((p) => p.shape), ...(shape.index ? [shape.index] : [])];
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'null':
    case 'undefined':
    case 'date':
    case 'url':
    case 'regexp':
    case 'literal':
    case 'any':
    case 'unknown':
    case 'never':
    case 'void':
    case 'symbol':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
    case 'format':
    case 'ref':
      return [];
    default: {
      shape satisfies never;
      return [];
    }
  }
}

/** Every shape a declaration holds: member and call-signature shapes, or an alias's target. **/
export function declShapes(decl: Decl): TypeShape[] {
  switch (decl.kind) {
    case 'interface':
      return [...decl.props.map((prop) => prop.shape), ...(decl.calls ?? []).flatMap((sig) => [...sig.params, sig.ret])];
    case 'class':
      return decl.props.map((prop) => prop.shape);
    case 'enum':
      return [];
    case 'type':
      return [decl.shape];
    default: {
      decl satisfies never;
      return [];
    }
  }
}

/** The typed-array constructors the generator can emit — a representative
 *  slice (all are non-serialisable `ArrayBufferView`s under DataOnly). **/
export type TypedArrayName = 'Uint8Array' | 'Int32Array' | 'Float64Array';
const TYPED_ARRAY_NAMES: TypedArrayName[] = ['Uint8Array', 'Int32Array', 'Float64Array'];

/** The key kinds a generated index signature can use, alone or as a union
 *  (`[k: number]`, `[k: string | symbol]`, …). All are valid TypeScript; the
 *  resolver SPLITS a union key into one index signature per kind, so the value
 *  generators + the product mock handle each kind independently. **/
export type IndexKeyKind = 'string' | 'number' | 'symbol';
const INDEX_KEY_KINDS: IndexKeyKind[] = ['string', 'number', 'symbol'];

/** A non-empty random subset of {string, number, symbol} — the index key type. **/
function randomIndexKey(): IndexKeyKind[] {
  const chosen = INDEX_KEY_KINDS.filter(() => chance(0.5));
  return chosen.length ? chosen : [pick(INDEX_KEY_KINDS)];
}

/** A call signature on a callable interface (`(a0: P): R`). An interface that
 *  carries one is itself function-like, so DataOnly strips it to `never`. **/
export interface CallSigShape {
  params: TypeShape[];
  ret: TypeShape;
}

export interface PropShape {
  /** Raw property key (may be a non-identifier — renderer quotes it). **/
  name: string;
  optional: boolean;
  readonly: boolean;
  /** Render as a method signature (`m(): R`) rather than `m: (…) => R`. **/
  method: boolean;
  shape: TypeShape;
}

// HERITAGE — `extends` on an interface or a class.
//
// `props` always holds the FLATTENED member list (inherited first, then own,
// an overridden member replaced in place). That is deliberately the same view
// the resolver hands the emitters: the TS checker merges inherited members
// into the reflected `children`, and `extendsArguments` / `extends` are
// metadata no emitter reads. Every consumer of `decl.props` is therefore
// already correct for a derived decl with no change of its own.
//
// `ownProps` is the RENDERED subset (what this declaration itself spells), and
// it shares its PropShape objects with `props` so an in-place edit stays
// coherent. Set only when `extends` is.
export type Decl =
  // `calls` (when present) makes this a CALLABLE interface — function-like, so
  // DataOnly strips a ref to it the same way it strips a bare function.
  | {kind: 'interface'; name: string; props: PropShape[]; calls?: CallSigShape[]; extends?: string[]; ownProps?: PropShape[]}
  | {kind: 'type'; name: string; shape: TypeShape}
  | {kind: 'class'; name: string; props: PropShape[]; extends?: string[]; ownProps?: PropShape[]}
  | {kind: 'enum'; name: string; members: EnumMember[]};

export interface EnumMember {
  name: string;
  value?: string | number;
}

/** A complete generated type: zero or more named declarations + the root type
 *  expression that the createX<T>() sites target. **/
export interface GeneratedType {
  decls: Decl[];
  root: TypeShape;
}

export interface GenOptions {
  maxDepth: number;
  maxBreadth: number;
  /** Master switch: when false, restrict to the serialisable subset (drives the
   *  strong-oracle sweep); when true, the full adversarial space (adds the broad
   *  edge kinds `any` / `unknown` / `never` / `void` and primitive-branded
   *  intersections). **/
  wild: boolean;
  /** Emit the DataOnly-STRIPPED kinds — `symbol`, functions, property methods,
   *  callable interfaces, `Promise`, `declare class`, and the non-serialisable
   *  natives (`ArrayBuffer` / typed arrays / `DataView`). Orthogonal to `wild`:
   *  the DataOnly fuzz lane sets this true with `wild` false so the contract is
   *  exercised without `any`/`unknown` noise. **/
  nonDataTypes: boolean;
  /** Emit non-identifier property keys sometimes. **/
  weirdKeys: boolean;
  /** Generate named decls (interfaces / classes / enums), including recursive
   *  interfaces. **/
  named: boolean;
  /** Emit the STRUCTURAL format surface: formattedArray / formattedObject
   *  params on arrays and records. Only id-convergence oracles turn this on —
   *  the value lanes' generators don't enforce the constraints, so a
   *  valid-value draw could violate them. **/
  structuralFormats?: boolean;
  /** Sometimes adds rules a mock always meets. Take values from the mock: the shape's own generator reads no rule. **/
  countRules?: boolean;
  /** Emit only types whose JSON size has a maximum: every string leaf is a
   *  bounded format, every array carries `maxItems`, every Map / Set a
   *  `maxSize`, and the open-ended kinds (records, bigint) are never drawn.
   *  The json-size lane sets it so most generated types carry a
   *  `jsonMaxBytes` to check the serializer against; pair it with a
   *  `formatLeafPool` of bounded leaves (BOUNDED_FORMAT_LEAVES). **/
  boundedSizes?: boolean;
  /** The format leaves this lane may draw (default: all of FORMAT_LEAF_NAMES). **/
  formatLeafPool?: readonly FormatLeafName[];
  /** Emit LABELED tuples sometimes (`[k0: A, k1: B]` — every slot named, the
   *  TS all-or-nothing rule). Labels fold into the structural id, so every
   *  lane may generate them. The value lanes are unaffected (validation is
   *  positional). **/
  tupleLabels?: boolean;
  /** Emit tuples with trailing optional items and a trailing rest (`[A, B?, ...C[]]`), each slot a fixed JSON
   *  position. A rest is never drawn under `boundedSizes`: it has no maximum. **/
  tupleOptionalRest?: boolean;
  /** Emit `declare class` decls and refs to them. Decoupled from
   *  `nonDataTypes` on purpose: a plain user class carrying only data
   *  properties IS data — validation matches it structurally, and the
   *  emitters treat it exactly like an object literal. Methods on it still
   *  ride `nonDataTypes` like any other method. **/
  classes?: boolean;
  /** Emit heritage clauses — `declare class B extends A`, `interface D
   *  extends B, C` — including a narrowing property override. Off by default
   *  because a lane that MUTATES `decl.props` in place (the type-modification
   *  fuzzer) would rename an inherited member on the wrong declaration. **/
  heritage?: boolean;
  /** Also draw unions whose members write the same JSON kind (`Date | string | bigint | URL`), where the encoder
   *  writes a member index. Off by default: one more union flavour in the draw would move every seed-pinned type. **/
  collidingUnions?: boolean;
  /** Also draw records keyed by a format, and unions whose member such a key picks. Off by default, as above. **/
  keyFormats?: boolean;
}

/** The formats a record key is drawn from. **/
const KEY_FORMATS: readonly FormatLeafName[] = ['email', 'uuid', 'maxLen8', 'integer', 'min0max100'];

export const WILD_GEN_OPTIONS: GenOptions = {
  maxDepth: 4,
  maxBreadth: 4,
  wild: true,
  nonDataTypes: true,
  weirdKeys: true,
  named: true,
  tupleLabels: true,
  tupleOptionalRest: true,
  classes: true,
  heritage: true,
};

/** Serialisable-only preset — the strong value oracles (O1/O2/O5/O6) need clean
 *  round-trippable types. Still includes recursive interfaces, Map/Set,
 *  records, intersections — everything that round-trips (a RegExp is not
 *  data, so it rides with the non-data kinds). **/
export const DATA_GEN_OPTIONS: GenOptions = {
  maxDepth: 4,
  maxBreadth: 4,
  wild: false,
  nonDataTypes: false,
  weirdKeys: true,
  named: true,
  tupleLabels: true,
  tupleOptionalRest: true,
  classes: true,
  heritage: true,
};

/** DataOnly-contract preset — clean serialisable base PLUS the stripped kinds
 *  (symbol / function / method / callable interface / Promise / class / native),
 *  with `wild` off so the lane isn't drowned in `any`/`unknown`. Drives the
 *  DataOnly serialize-vs-drop-vs-fail oracle. **/
export const NONDATA_GEN_OPTIONS: GenOptions = {
  maxDepth: 4,
  maxBreadth: 4,
  wild: false,
  nonDataTypes: true,
  weirdKeys: true,
  named: true,
  tupleLabels: true,
  tupleOptionalRest: true,
  classes: true,
  heritage: true,
};

// keep DEFAULT pointed at the wild space — the headline behaviour.
export const DEFAULT_GEN_OPTIONS = WILD_GEN_OPTIONS;

// --- seeded helpers (all over the swapped-in Math.random) ---

function rnd(): number {
  return Math.random();
}
function int(maxExclusive: number): number {
  return Math.floor(rnd() * maxExclusive);
}
function pick<T>(items: readonly T[]): T {
  return items[int(items.length)];
}
function chance(p: number): boolean {
  return rnd() < p;
}

// Names shaped to break an emitted string literal (quotes, a backslash, a
// newline, a Unicode line terminator, unicode, a `$`) plus the generated-code
// scan's marker: any of them escaping its quotes is a finding there.
const WEIRD_KEYS = [
  'a-b',
  '1x',
  'has space',
  'class',
  '__proto__like',
  'k.dot',
  '9',
  'with"quote',
  "it's",
  'back\\slash',
  'line\nbreak',
  'ls\u2028sep',
  'caf\u00e9',
  '$dollar',
  "'); rt_injected_marker(); ('",
  // One imported type name per run-types module: as a key it must import nothing.
  'RTUtils',
  'RTValidationError',
];

// Generation context — collects named decls and bounds recursion. `refs` holds
// the decls that are in scope as `ref` targets (interfaces/classes/enums).
interface Ctx {
  opts: GenOptions;
  decls: Decl[];
  refs: {name: string; kind: Decl['kind']}[];
  nameSeq: number;
}

function freshName(ctx: Ctx, prefix: string): string {
  return `${prefix}${ctx.nameSeq++}`;
}

/** Generate a whole type: a handful of named decls (some recursive) + a root.
 *  The decls are generated up front and the root references them only some of the
 *  time, so a decl the root never reaches would be an ORPHAN declaration — emitted
 *  into the source but unrelated to the type the createX<root>() site actually
 *  targets, i.e. pure noise. `pruneUnreachableDecls` drops those, so every
 *  generated type is a single coherent graph rooted at `root` (the decls that
 *  survive are exactly the named types the root depends on). **/
export function genType(opts: GenOptions = DEFAULT_GEN_OPTIONS): GeneratedType {
  const ctx: Ctx = {opts, decls: [], refs: [], nameSeq: 0};
  if (opts.named) {
    const declCount = int(3); // 0–2 named decls
    for (let i = 0; i < declCount; i++) genDecl(ctx);
  }
  const root = genShape(ctx, 0);
  flattenHeritage(ctx.decls);
  return pruneUnreachableDecls({decls: ctx.decls, root});
}

/** Recompute every derived declaration's FLATTENED member list, once, after
 *  all declarations exist.
 *
 *  It cannot be done eagerly at declaration time: the mutual-knot pass adds a
 *  member to an EARLIER interface after a later one has already extended it,
 *  so an eagerly-copied list goes stale and the model ends up claiming fewer
 *  members than the source actually declares — which makes the generated value
 *  miss a required property. Declarations are in declaration order (a base
 *  always precedes what extends it), so one forward pass propagates through a
 *  chain and a diamond alike.
 *
 *  `onDerived` runs on each derived declaration just BEFORE its flattened view
 *  is rebuilt, with the inherited members it is about to merge and free to
 *  replace `ownProps`. The type-modification fuzzer uses it to re-derive a
 *  narrowing override against a base its own edits may have just retyped: the
 *  hook has to ride the SAME forward pass, or a middle link in a chain would be
 *  repaired against a base view that is still stale. **/
export function flattenHeritage(
  decls: Decl[],
  onDerived?: (decl: Extract<Decl, {props: PropShape[]}>, inherited: PropShape[]) => void
): void {
  const byName = new Map(decls.map((decl) => [decl.name, decl] as const));
  for (const decl of decls) {
    if (decl.kind !== 'interface' && decl.kind !== 'class') continue;
    if (!decl.extends?.length) continue;
    const bases = decl.extends.map((name) => byName.get(name)).filter((base): base is Decl => base !== undefined);
    const inherited = inheritedProps(bases);
    onDerived?.(decl, inherited);
    const own = decl.ownProps ?? [];
    const ownNames = new Set(own.map((prop) => prop.name));
    // An overridden member is supplied by `own`, so drop the base's version.
    decl.props = [...inherited.filter((prop) => !ownNames.has(prop.name)), ...own];
  }
}

/** Drop every declared type the root cannot reach (transitively, through
 *  decl-to-decl references). Keeps the type coherent: no orphan declarations
 *  floating beside a root that never uses them. **/
function pruneUnreachableDecls(gen: GeneratedType): GeneratedType {
  if (gen.decls.length === 0) return gen;
  const byName = new Map(gen.decls.map((decl) => [decl.name, decl] as const));
  const reached = new Set<string>();
  const rootRefs = new Set<string>();
  collectRefs(gen.root, rootRefs);
  const stack = [...rootRefs];
  while (stack.length) {
    const name = stack.pop()!;
    if (reached.has(name) || !byName.has(name)) continue;
    reached.add(name);
    for (const ref of declRefs(byName.get(name)!)) stack.push(ref);
  }
  if (reached.size === gen.decls.length) return gen; // all referenced — nothing to prune
  return {decls: gen.decls.filter((decl) => reached.has(decl.name)), root: gen.root};
}

/** Which kind of declaration to generate.
 *
 *  Heritage needs an earlier decl of the SAME kind to extend, and the decl
 *  count is only 0-2, so left alone a derived decl is vanishingly rare. Raising
 *  the count is the wrong lever: more named decls means `genShape` returns a
 *  ref far more often, which starves the leaf generators and measurably cost
 *  the security lane its injection-marker coverage. Biasing the KIND of a
 *  later decl toward one already present costs nothing in the shape
 *  distribution and is all heritage needs. **/
function pickDeclKind(ctx: Ctx, withClasses: boolean): 'interface' | 'class' | 'enum' {
  const pool = withClasses
    ? (['interface', 'interface', 'class', 'enum'] as const)
    : (['interface', 'interface', 'enum'] as const);
  if (ctx.opts.heritage && ctx.decls.length > 0 && chance(0.6)) {
    const extendable = ctx.decls.filter((decl) => decl.kind === 'interface' || (withClasses && decl.kind === 'class'));
    if (extendable.length) return pick(extendable).kind as 'interface' | 'class';
  }
  return pick(pool);
}

/** Pick 1 (class) or 1-2 (interface) already-declared decls of `kind` to
 *  extend. Bases come from EARLIER decls only, so the rendered block always
 *  declares a base ahead of its derived type, and a heritage cycle is
 *  impossible. **/
function pickBases(ctx: Ctx, kind: 'interface' | 'class', max: number): Decl[] {
  if (!ctx.opts.heritage) return [];
  const candidates = ctx.decls.filter((decl) => decl.kind === kind);
  if (candidates.length === 0 || !chance(0.6)) return [];
  const first = pick(candidates);
  if (max < 2 || candidates.length < 2) return [first];
  // Compatible second parents are rare (see compatibleParents — in practice
  // they are the DIAMOND cases), so take one whenever it exists rather than
  // rolling again on top of an already-narrow pool.
  const compatible = candidates.filter((decl) => decl.name !== first.name && compatibleParents(first, decl));
  if (compatible.length === 0 || !chance(0.7)) return [first];
  return [first, pick(compatible)];
}

/** Two parents may be extended together only when every name they share
 *  carries the SAME member. TypeScript rejects `interface D extends B, C` when
 *  B and C declare one name with different types ("Named property 'p0' of
 *  types 'B' and 'C' are not identical").
 *
 *  Object identity is the right test, and it is what makes a DIAMOND work: a
 *  shared ancestor's members are inherited by reference through
 *  `inheritedProps`, so both parents hold the very same PropShape and the
 *  declaration is legal. Two unrelated parents that merely happen to reuse a
 *  name hold different objects and are refused. **/
function compatibleParents(first: Decl, second: Decl): boolean {
  if (first.kind !== 'interface' && first.kind !== 'class') return false;
  if (second.kind !== 'interface' && second.kind !== 'class') return false;
  const firstByName = new Map(first.props.map((prop) => [prop.name, prop] as const));
  return second.props.every((prop) => {
    const mine = firstByName.get(prop.name);
    return mine === undefined || mine === prop;
  });
}

/** Merge the bases' flattened members into one inherited list, deduped by name
 *  (a diamond inherits its shared ancestor's member ONCE, which is what the
 *  checker does). First declaration wins, so the merge is order-stable. **/
function inheritedProps(bases: Decl[]): PropShape[] {
  const out: PropShape[] = [];
  const seen = new Set<string>();
  for (const base of bases) {
    if (base.kind !== 'interface' && base.kind !== 'class') continue;
    for (const prop of base.props) {
      if (seen.has(prop.name)) continue;
      seen.add(prop.name);
      out.push(prop);
    }
  }
  return out;
}

/** The literal kinds a narrowing override may use, keyed by the base member's
 *  own kind. Narrowing to a literal of the SAME primitive is always assignable,
 *  which is what keeps the emitted override valid TypeScript. **/
function narrowedOverride(prop: PropShape): PropShape | null {
  const value =
    prop.shape.kind === 'string'
      ? pick(['fixed', 'other'])
      : prop.shape.kind === 'number'
        ? int(4)
        : prop.shape.kind === 'boolean'
          ? true
          : undefined;
  if (value === undefined) return null;
  // optional / readonly are copied verbatim: changing either makes the
  // override unassignable and the whole fixture stops compiling.
  return {name: prop.name, optional: prop.optional, readonly: prop.readonly, method: false, shape: {kind: 'literal', value}};
}

/** Assemble a derived declaration's two member lists. `props` is the flattened
 *  view (inherited, overrides applied in place, then own); `ownProps` is what
 *  the declaration itself spells. Own members whose name collides with an
 *  inherited one are dropped rather than redeclared — an incompatible
 *  redeclaration is a TS error, and the deliberate override below is the one
 *  sanctioned way to restate a name. **/
function deriveProps(bases: Decl[], own: PropShape[]): {props: PropShape[]; ownProps: PropShape[]} {
  const inherited = inheritedProps(bases);
  const inheritedNames = new Set(inherited.map((prop) => prop.name));
  const ownKept = own.filter((prop) => !inheritedNames.has(prop.name));
  const ownProps = [...ownKept];
  let flattened = [...inherited];
  // Sometimes narrow ONE inherited primitive member to a literal.
  const overridable = inherited.filter((prop) => !prop.method && narrowedOverride(prop) !== null);
  if (overridable.length && chance(0.3)) {
    const target = pick(overridable);
    const override = narrowedOverride(target)!;
    ownProps.unshift(override);
    flattened = flattened.map((prop) => (prop.name === override.name ? override : prop));
  }
  return {props: [...flattened, ...ownKept], ownProps};
}

/** A minimal declaration to inherit FROM: leaf-typed members only, no heritage
 *  of its own, no nested refs.
 *
 *  Heritage lives on a 0-2 decl budget, and multi-parent / diamond need THREE
 *  declarations, so left alone they never appear. Seeding a base here adds a
 *  decl only on the heritage path (a few percent of draws) instead of raising
 *  the global count, which perturbs every lane's shape distribution — the
 *  security lane measurably loses its injection-marker coverage that way. **/
function seedBaseDecl(ctx: Ctx, kind: 'interface' | 'class'): Extract<Decl, {props: PropShape[]}> {
  const name = freshName(ctx, kind === 'class' ? 'C' : 'N');
  ctx.refs.push({name, kind});
  const props: PropShape[] = [];
  const count = 1 + int(2);
  for (let i = 0; i < count; i++) {
    props.push({name: `p${i}`, optional: chance(0.3), readonly: chance(0.2), method: false, shape: genLeaf(ctx)});
  }
  const decl: Extract<Decl, {props: PropShape[]}> =
    kind === 'class' ? {kind: 'class', name, props} : {kind: 'interface', name, props, calls: undefined};
  ctx.decls.push(decl);
  return decl;
}

function genDecl(ctx: Ctx): void {
  const withClasses = ctx.opts.classes ?? ctx.opts.nonDataTypes;
  const choice = pickDeclKind(ctx, withClasses);
  // Give an interface a second parent to reach for, so multi-parent and the
  // diamond (two parents sharing an ancestor) are reachable at all.
  if (ctx.opts.heritage && choice === 'interface' && chance(0.25)) {
    const base = seedBaseDecl(ctx, 'interface');
    if (chance(0.5)) {
      // A middle link: the derived decl below can then extend BOTH this and
      // its base, which is the diamond.
      const own = genMembers(ctx, 1, undefined, false, undefined, base.props.length);
      const middle = freshName(ctx, 'N');
      ctx.refs.push({name: middle, kind: 'interface'});
      const {props, ownProps} = deriveProps([base], own);
      ctx.decls.push({kind: 'interface', name: middle, props, ownProps, calls: undefined, extends: [base.name]});
    }
  }
  if (choice === 'enum') {
    const name = freshName(ctx, 'E');
    const count = 1 + int(4);
    const stringValued = chance(0.5);
    const members: EnumMember[] = [];
    // Either all string-valued, or all auto-numbered (member i === i) — keeps
    // the runtime value of each member trivially computable for value-gen.
    for (let i = 0; i < count; i++) {
      members.push(stringValued ? {name: `M${i}`, value: `e${i}`} : {name: `M${i}`});
    }
    ctx.decls.push({kind: 'enum', name, members});
    ctx.refs.push({name, kind: 'enum'});
    return;
  }
  if (choice === 'class') {
    const name = freshName(ctx, 'C');
    // Register before generating members so a member can reference the class.
    ctx.refs.push({name, kind: 'class'});
    // ES6 single inheritance: at most one base.
    const bases = pickBases(ctx, 'class', 1);
    const own = genMembers(ctx, 1, name, true, undefined, inheritedProps(bases).length);
    if (bases.length === 0) {
      ctx.decls.push({kind: 'class', name, props: own});
      return;
    }
    const {props, ownProps} = deriveProps(bases, own);
    ctx.decls.push({kind: 'class', name, props, ownProps, extends: bases.map((base) => base.name)});
    return;
  }
  // interface — register the name first so props can self-reference (recursive).
  const name = freshName(ctx, 'N');
  ctx.refs.push({name, kind: 'interface'});
  // An interface may extend several parents; two is enough to reach the
  // multi-parent and diamond shapes (two parents sharing an ancestor).
  const bases = pickBases(ctx, 'interface', 2);
  const own = genMembers(ctx, 1, name, ctx.opts.nonDataTypes, undefined, inheritedProps(bases).length);
  const derived = bases.length ? deriveProps(bases, own) : null;
  const props = derived ? derived.props : own;
  // Callable-interface GENERATION stays disabled. The F2 product inconsistency is
  // fixed (validate and the serializers now agree: a callable interface is
  // function-like everywhere — typeof-function at the root, dropped at a
  // property; pinned by callable_interface_dataonly_test.go). Re-enabling
  // generation, however, surfaces a SEPARATE emit-pipeline bug: a complex
  // callable interface (a call signature whose params/returns pull in `any` /
  // methods / non-serializable intersections) wires its now-alwaysThrow factory
  // with an UNCONTROLLED error (`reading 'fn'`) and leaves a site
  // unresolved. That dependency-linking bug is tracked as a follow-up; the
  // `calls` plumbing stays so it can be re-enabled once it lands.
  ctx.decls.push({
    kind: 'interface',
    name,
    props,
    calls: undefined,
    ...(derived ? {ownProps: derived.ownProps, extends: bases.map((base) => base.name)} : {}),
  });
  // Mutual declaration cycle: occasionally tie a knot with an EARLIER
  // interface. Both legs sit in inhabitable positions (an optional prop, an
  // array element) so values stay finite, exactly like self-recursion;
  // isRecursive() reports the knot, so the value-tier oracles keep skipping
  // recursive draws while the resolver/emit/convert oracles cover them.
  const partners = ctx.decls.filter(
    (decl): decl is Extract<Decl, {kind: 'interface'}> => decl.kind === 'interface' && decl.name !== name
  );
  if (partners.length && chance(0.25)) {
    const partner = pick(partners);
    const self = ctx.decls[ctx.decls.length - 1];
    addOwnProp(self, {
      name: `knot${props.length}`,
      optional: true,
      readonly: false,
      method: false,
      shape: {kind: 'ref', name: partner.name},
    });
    addOwnProp(partner, {
      name: `knot${partner.props.length}`,
      optional: false,
      readonly: false,
      method: false,
      shape: {kind: 'array', elem: {kind: 'ref', name}},
    });
  }
}

/** Add a member the declaration itself spells. On a DERIVED decl it has to
 *  land in both lists: `props` is the flattened view every consumer reads, and
 *  `ownProps` is what gets rendered — a member in only one of them is a model
 *  that disagrees with its own source. **/
function addOwnProp(decl: Decl, prop: PropShape): void {
  if (decl.kind !== 'interface' && decl.kind !== 'class') return;
  decl.props.push(prop);
  if (decl.ownProps) decl.ownProps.push(prop);
}

// Generate object/interface/class members. `selfName`, when set, is in scope as
// a recursive ref target — but ONLY ever placed in inhabitable positions
// (optional props or array elements) so values stay finite.
function genMembers(
  ctx: Ctx,
  depth: number,
  selfName: string | undefined,
  allowMethods: boolean,
  forcedShape?: TypeShape,
  /** First index for the generated `pN` names. A DERIVED declaration passes
   *  its inherited member count, so its own members cannot collide with an
   *  inherited `pK` (every inherited index is below that count) — without it
   *  every own member collides and the subclass renders empty. **/
  nameOffset = 0
): PropShape[] {
  const count = 1 + int(ctx.opts.maxBreadth);
  const props: PropShape[] = [];
  const used = new Set<string>();
  for (let i = 0; i < count; i++) {
    let name = `p${nameOffset + i}`;
    if (ctx.opts.weirdKeys && chance(0.12)) {
      const weird = pick(WEIRD_KEYS);
      if (!used.has(weird)) name = weird;
    }
    if (used.has(name)) continue;
    used.add(name);
    // An optional member gains `undefined`, which the forced index value type must admit (TS2411).
    // Draw first so the forced branch keeps the random stream aligned.
    const optional = chance(0.35) && (!forcedShape || admitsUndefined(forcedShape));
    const method = !forcedShape && allowMethods && ctx.opts.nonDataTypes && chance(0.15);
    let shape: TypeShape;
    if (forcedShape) {
      // The enclosing object has a `string`-keyed index, so every named prop
      // must be assignable to the index value type — reuse it verbatim so the
      // object stays valid TypeScript.
      shape = forcedShape;
    } else if (method) {
      shape = {kind: 'function', params: genParams(ctx, depth), ret: genShape(ctx, depth + 1)};
    } else if (selfName && optional && chance(0.5)) {
      // recursive self-reference through an optional prop (always inhabitable)
      shape = chance(0.5) ? {kind: 'ref', name: selfName} : {kind: 'array', elem: {kind: 'ref', name: selfName}};
    } else {
      shape = genShape(ctx, depth + 1);
    }
    props.push({name, optional, readonly: chance(0.2), method, shape});
  }
  // bias toward at least one recursive array prop for declared self-types (only
  // when props are unconstrained — a string-keyed index would reject it)
  if (selfName && !forcedShape && chance(0.4)) {
    props.push({
      name: `kids${props.length}`,
      optional: false,
      readonly: false,
      method: false,
      shape: {kind: 'array', elem: {kind: 'ref', name: selfName}},
    });
  }
  return props;
}

/** A ref reads false: unresolved, so its member stays required. **/
export function admitsUndefined(shape: TypeShape): boolean {
  switch (shape.kind) {
    case 'union':
      return shape.members.some(admitsUndefined);
    case 'undefined':
    case 'any':
    case 'unknown':
    case 'void':
      return true;
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'null':
    case 'date':
    case 'url':
    case 'regexp':
    case 'literal':
    case 'never':
    case 'symbol':
    case 'array':
    case 'tuple':
    case 'object':
    case 'record':
    case 'intersection':
    case 'map':
    case 'set':
    case 'promise':
    case 'function':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
    case 'format':
    case 'ref':
      return false;
    default: {
      shape satisfies never;
      return false;
    }
  }
}

function genParams(ctx: Ctx, depth: number): TypeShape[] {
  const count = int(3);
  const params: TypeShape[] = [];
  for (let i = 0; i < count; i++) params.push(genShape(ctx, depth + 1));
  return params;
}

/** Generate a shape at `depth`, branching into compounds until maxDepth. **/
export function genShape(ctx: Ctx, depth: number): TypeShape {
  if (depth >= ctx.opts.maxDepth || chance(0.4)) return genLeaf(ctx);
  const bounded = ctx.opts.boundedSizes === true;
  const builders: Array<() => TypeShape> = [
    () => withArrayStructural(ctx, {kind: 'array', elem: genShape(ctx, depth + 1)}),
    () => genTuple(ctx, depth),
    () => genObject(ctx, depth),
    () => genUnion(ctx, depth),
  ];
  // an index signature has no key bound, so a record never has a JSON maximum
  if (!bounded) builders.push(() => withRecordStructural(ctx, {kind: 'record', value: genShape(ctx, depth + 1)}));
  if (!bounded && ctx.opts.keyFormats) {
    builders.push(() => ({kind: 'record', key: pick(KEY_FORMATS), value: genShape(ctx, depth + 1)}));
    builders.push(() => ({
      kind: 'union',
      members: (['email', 'uuid'] as const).map((key) => ({kind: 'record', key, value: genShape(ctx, depth + 1)})),
    }));
  }
  // Intersections + Map/Set round-trip, so every preset can emit them (the
  // primitive-brand arm inside genIntersection stays gated on `wild`). A Map
  // key is a plain string or number; the bounded lane keys by number, or by a
  // bounded string leaf, so the key has a maximum too.
  const mapKey = (): TypeShape =>
    bounded
      ? pick<TypeShape>([{kind: 'number'}, {kind: 'format', name: 'maxLen8'}])
      : pick<TypeShape>([{kind: 'string'}, {kind: 'number'}]);
  builders.push(
    () => genIntersection(ctx, depth),
    () => withMapStructural(ctx, {kind: 'map', key: mapKey(), value: genShape(ctx, depth + 1)}),
    () => withSetStructural(ctx, {kind: 'set', elem: genShape(ctx, depth + 1)})
  );
  // Promise + function + RegExp are DataOnly-stripped — gated on nonDataTypes.
  if (ctx.opts.nonDataTypes) {
    builders.push(
      () => ({kind: 'regexp'}),
      () => ({kind: 'promise', value: genShape(ctx, depth + 1)}),
      () => ({kind: 'function', params: genParams(ctx, depth), ret: genShape(ctx, depth + 1)})
    );
  }
  // sometimes reference a declared type instead of generating inline (class refs
  // only exist when nonDataTypes generated a `declare class`).
  const usableRefs = ctx.refs.filter((r) => ((ctx.opts.classes ?? ctx.opts.nonDataTypes) ? true : r.kind !== 'class'));
  if (usableRefs.length && chance(0.3)) {
    const ref = pick(usableRefs);
    return {kind: 'ref', name: ref.name};
  }
  return pick(builders)();
}

function genLeaf(ctx: Ctx): TypeShape {
  const bounded = ctx.opts.boundedSizes === true;
  // a plain string and a bigint have no JSON maximum: the bounded lane draws
  // the bounded format leaves instead (its formatLeafPool). Every other lane
  // keeps the exact list order below: the draw is by index, so a reordering
  // would move every seed-pinned type.
  const serial: Array<() => TypeShape> = [
    () => ({kind: 'number'}),
    ...(bounded ? [] : [(): TypeShape => ({kind: 'string'})]),
    () => ({kind: 'boolean'}),
    () => ({kind: 'null'}),
    ...(bounded ? [] : [(): TypeShape => ({kind: 'bigint'})]),
    () => ({kind: 'date'}),
    () => ({kind: 'undefined'}),
    () => genLiteral(),
    // Format brands — serialisable (JSON codecs see the base kind) and
    // validate-relevant.
    () => ({kind: 'format', name: pick(ctx.opts.formatLeafPool ?? FORMAT_LEAF_NAMES)}),
    // Appended so the leaves above keep their draw index; a URL's href has no maximum, so the bounded lane skips it.
    ...(bounded ? [] : [(): TypeShape => ({kind: 'url'})]),
  ];
  // Broad / edge kinds — adversarial but not "non-data" per se (any/unknown are
  // passthrough; never/void have their own arms). Gated on `wild`.
  const broad: Array<() => TypeShape> = [
    () => ({kind: 'any'}),
    () => ({kind: 'unknown'}),
    () => ({kind: 'never'}),
    () => ({kind: 'void'}),
  ];
  // DataOnly-stripped leaves — symbol + the non-serialisable natives. Gated on
  // nonDataTypes.
  const nonData: Array<() => TypeShape> = [
    () => ({kind: 'symbol'}),
    () => ({kind: 'arraybuffer'}),
    () => ({kind: 'sharedarraybuffer'}),
    () => ({kind: 'dataview'}),
    () => ({kind: 'typedarray', name: pick(TYPED_ARRAY_NAMES)}),
  ];
  // refs to enums/classes are leaf-ish (class refs only when nonDataTypes).
  const refLeaves = ctx.refs
    .filter((r) => r.kind === 'enum' || ((ctx.opts.classes ?? ctx.opts.nonDataTypes) && r.kind === 'class'))
    .map((r) => () => ({kind: 'ref', name: r.name}) as TypeShape);
  const pool = [...serial, ...(ctx.opts.wild ? broad : []), ...(ctx.opts.nonDataTypes ? nonData : []), ...refLeaves];
  return pick(pool)();
}

function genLiteral(): TypeShape {
  const flavour = int(3);
  // A few literals shaped to break an emitted string literal (the generated-code
  // scan's marker included); JSON and the codecs carry them like any string.
  if (flavour === 0)
    return {
      kind: 'literal',
      value: pick(['on', 'off', 'red', 'green', 'A', 'B', "it's", 'back\\slash', "'); rt_injected_marker(); ('"]),
    };
  if (flavour === 1) return {kind: 'literal', value: pick([0, 1, 7, 42, -3])};
  return {kind: 'literal', value: chance(0.5)};
}

/** No minimum over a named part: past the recursion limit nothing is left to fill it with. **/
function holdsNamed(shapes: TypeShape[]): boolean {
  return shapes.some((shape) => shape.kind === 'ref' || holdsNamed(childShapes(shape)));
}
function withCountRules(shape: TypeShape & {kind: 'array' | 'set' | 'map'}): TypeShape {
  if (!chance(0.4)) return shape;
  const structural: CollectionStructural = {};
  if (chance(0.5)) structural.uniqueItems = true;
  // A type may have only one distinct value.
  if (chance(0.5) && !holdsNamed(childShapes(shape)))
    structural.minItems = shape.kind === 'array' && !structural.uniqueItems ? 1 + int(3) : 1;
  if (chance(0.4)) withContains(shape, structural);
  if (chance(0.6) || Object.keys(structural).length === 0) structural.maxItems = 3 + int(3);
  return {...shape, structural};
}
const CONTAINED_KINDS = new Set<TypeShape['kind']>([
  'string',
  'number',
  'boolean',
  'bigint',
  'literal',
  'date',
  'format',
  'object',
]);
function withContains(shape: TypeShape & {kind: 'array' | 'set' | 'map'}, structural: CollectionStructural): void {
  const own = !takesNumber(shape.kind === 'map' ? shape.value : shape.elem) || chance(0.3);
  // The build refuses a rule type that is not data.
  if (own && !childShapes(shape).every((child) => CONTAINED_KINDS.has(child.kind) && !holdsNamed([child]))) return;
  // Items that must differ may have one value only.
  const min = structural.uniqueItems || shape.kind !== 'array' ? 1 : 1 + int(2);
  structural.contains = {min, ...(own ? {own} : chance(0.4) ? {max: 3 + int(3)} : {})};
}
function takesNumber(shape: TypeShape): boolean {
  return shape.kind === 'number' || (shape.kind === 'union' && shape.members.some(takesNumber));
}
function withKeyCounts(shape: TypeShape & {kind: 'record'}): TypeShape {
  if (!chance(0.4)) return shape;
  const structural: ObjectStructural = {};
  if (chance(0.5) && !holdsNamed(childShapes(shape))) structural.minProperties = 1 + int(3);
  if (takesNumber(shape.value) && chance(0.4)) structural.patternProps = true;
  else if (chance(0.3)) structural.propNames = true;
  if (chance(0.6) || Object.keys(structural).length === 0) structural.maxProperties = 3 + int(3);
  return {...shape, structural};
}

/** Sometimes decorate an array / record with structural params
 *  (structuralFormats lanes only). Small bounds; the convergence oracle
 *  never draws values. **/
function withArrayStructural(ctx: Ctx, shape: TypeShape & {kind: 'array'}): TypeShape {
  // the bounded lane draws values, so only the bound the product mock honours
  if (ctx.opts.boundedSizes) return {...shape, structural: {maxItems: 1 + int(4)}};
  if (ctx.opts.countRules) return withCountRules(shape);
  if (!ctx.opts.structuralFormats || !chance(0.3)) return shape;
  const structural: CollectionStructural = {};
  if (chance(0.6)) structural.uniqueItems = true;
  if (chance(0.6)) structural.maxItems = 1 + int(4);
  // Child-schema slot: the id fold is satisfiability-blind, so contains may
  // stack with any elem / bound combination (this lane never draws values).
  if (chance(0.4)) structural.contains = {min: 1 + int(2), ...(chance(0.4) ? {max: 4 + int(3)} : {})};
  if (structural.uniqueItems === undefined && structural.maxItems === undefined && structural.contains === undefined) {
    structural.uniqueItems = true;
  }
  return {...shape, structural};
}
/** A Set and a Map draw the same bag an array does: the shipped
 *  `FormattedSet` / `FormattedMap` both take `FormattedCollectionParams`
 *  verbatim. **/
function withSetStructural(ctx: Ctx, shape: TypeShape & {kind: 'set'}): TypeShape {
  // the bounded lane draws values, so only the bound the product mock honours
  if (ctx.opts.boundedSizes) return {...shape, structural: {maxItems: 1 + int(4)}};
  if (ctx.opts.countRules) return withCountRules(shape);
  if (!ctx.opts.structuralFormats || !chance(0.3)) return shape;
  const structural: CollectionStructural = {};
  if (chance(0.5)) structural.uniqueItems = true;
  if (chance(0.6)) structural.maxItems = 1 + int(4);
  if (chance(0.4)) structural.contains = {min: 1 + int(2), ...(chance(0.4) ? {max: 4 + int(3)} : {})};
  if (structural.uniqueItems === undefined && structural.maxItems === undefined && structural.contains === undefined) {
    structural.maxItems = 3;
  }
  return {...shape, structural};
}
function withMapStructural(ctx: Ctx, shape: TypeShape & {kind: 'map'}): TypeShape {
  // the bounded lane draws values, so only the bound the product mock honours
  if (ctx.opts.boundedSizes) return {...shape, structural: {maxItems: 1 + int(4)}};
  if (ctx.opts.countRules) return withCountRules(shape);
  if (!ctx.opts.structuralFormats || !chance(0.3)) return shape;
  const structural: CollectionStructural = {};
  if (chance(0.4)) structural.uniqueItems = true;
  if (chance(0.5)) structural.minItems = int(3);
  if (chance(0.7)) structural.maxItems = 3 + int(4);
  if (chance(0.4)) structural.contains = {min: 1 + int(2), ...(chance(0.4) ? {max: 4 + int(3)} : {})};
  if (Object.keys(structural).length === 0) structural.maxItems = 3;
  return {...shape, structural};
}
function withRecordStructural(ctx: Ctx, shape: TypeShape & {kind: 'record'}): TypeShape {
  if (ctx.opts.countRules) return withKeyCounts(shape);
  if (!ctx.opts.structuralFormats || !chance(0.3)) return shape;
  const structural: ObjectStructural = {};
  if (chance(0.6)) structural.minProperties = int(3);
  if (chance(0.6)) structural.maxProperties = 3 + int(4);
  // Key-constraint sentinels, one at a time (fixed vocabularies).
  if (chance(0.35)) structural.patternProps = true;
  else if (chance(0.35)) structural.propNames = true;
  if (Object.keys(structural).length === 0) structural.minProperties = 1;
  return {...shape, structural};
}

function genTuple(ctx: Ctx, depth: number): TypeShape {
  const length = 1 + int(ctx.opts.maxBreadth);
  const elems: TypeShape[] = [];
  for (let i = 0; i < length; i++) elems.push(genShape(ctx, depth + 1));
  const tuple: TypeShape & {kind: 'tuple'} = {kind: 'tuple', elems};
  if (ctx.opts.tupleOptionalRest) {
    // optional items trail the required ones (TS grammar); a rest trails them all
    if (chance(0.3)) tuple.optionalFrom = int(length + 1);
    if (!ctx.opts.boundedSizes && chance(0.25)) tuple.rest = genShape(ctx, depth + 1);
  }
  // Labeled tuples label EVERY slot (TS grammar); labels are id data, so the
  // pipeline must keep same-shape labeled/unlabeled tuples distinct.
  if (ctx.opts.tupleLabels && chance(1 / 3)) {
    tuple.labels = tupleChildren(tuple).map((_, i) => `k${i}`);
  }
  return tuple;
}

/** The tuple's item shapes, the rest's element last. **/
export function tupleChildren(shape: TypeShape & {kind: 'tuple'}): TypeShape[] {
  return shape.rest ? [...shape.elems, shape.rest] : shape.elems;
}

function genObject(ctx: Ctx, depth: number): TypeShape {
  // Generate the index signature FIRST, with lower probability than a regular
  // prop. A key set containing `string` constrains EVERY named (string-keyed)
  // property to the index value type (TS2411); when one is present the named
  // props reuse the index value shape so the object stays valid, otherwise
  // string-named props are unconstrained and get free types. Any residual
  // invalid combo (e.g. a numeric weird-key prop under a number-only key) is
  // dropped by each runner's TS-validity gate (`isValidTypeScript`).
  let index: TypeShape | undefined;
  let indexKey: IndexKeyKind[] | undefined;
  if (chance(0.15)) {
    indexKey = randomIndexKey();
    index = genShape(ctx, depth + 1);
  }
  const forcedPropShape = indexKey?.includes('string') ? index : undefined;
  const props = genMembers(ctx, depth, undefined, ctx.opts.wild, forcedPropShape);
  return {kind: 'object', props, index, indexKey};
}

// Unions are kept value-level DISJOINT so the strong oracles stay sound on the
// serialisable subset: distinct literals, distinct primitive kinds, or tagged
// objects with a distinct discriminant literal.
function genUnion(ctx: Ctx, depth: number): TypeShape {
  // a plain string and a bigint have no JSON maximum, so the bounded lane draws no colliding union
  const colliding = ctx.opts.collidingUnions === true && ctx.opts.boundedSizes !== true;
  const flavour = pick(
    colliding ? (['literals', 'primitives', 'tagged', 'colliding'] as const) : (['literals', 'primitives', 'tagged'] as const)
  );
  const count = 2 + int(Math.max(1, ctx.opts.maxBreadth - 1));
  if (flavour === 'colliding') return {kind: 'union', members: genCollidingMembers(count)};
  if (flavour === 'literals') return {kind: 'union', members: genDistinctLiterals(count)};
  if (flavour === 'primitives') return {kind: 'union', members: genDistinctPrimitives(count)};
  return {kind: 'union', members: genTaggedObjects(ctx, count, depth)};
}

function genDistinctLiterals(count: number): TypeShape[] {
  const pool = ['la', 'lb', 'lc', 'ld', 'le', 'lf'];
  const members: TypeShape[] = [];
  for (let i = 0; i < Math.min(count, pool.length); i++) members.push({kind: 'literal', value: pool[i]});
  return members.length >= 2
    ? members
    : [
        {kind: 'literal', value: 'la'},
        {kind: 'literal', value: 'lb'},
      ];
}

function genDistinctPrimitives(count: number): TypeShape[] {
  const kinds: TypeShape[] = [{kind: 'string'}, {kind: 'number'}, {kind: 'boolean'}, {kind: 'bigint'}];
  const shuffled = [...kinds];
  for (let i = shuffled.length - 1; i > 0; i--) {
    const j = int(i + 1);
    [shuffled[i], shuffled[j]] = [shuffled[j], shuffled[i]];
  }
  return shuffled.slice(0, Math.max(2, Math.min(count, shuffled.length)));
}

/** A Date beside at least one other member writing a string, then other kinds: still value-level disjoint, as a
 *  Date, a string, a bigint and a URL are different JS values. **/
function genCollidingMembers(count: number): TypeShape[] {
  const strings: TypeShape[] = [{kind: 'string'}, {kind: 'bigint'}, {kind: 'url'}];
  const others: TypeShape[] = [{kind: 'number'}, {kind: 'boolean'}, {kind: 'null'}, {kind: 'array', elem: {kind: 'string'}}];
  const members: TypeShape[] = [{kind: 'date'}, strings.splice(int(strings.length), 1)[0]!];
  const pool = [...strings, ...others];
  while (members.length < Math.min(count, 5) && pool.length) members.push(pool.splice(int(pool.length), 1)[0]!);
  return members;
}

function genTaggedObjects(ctx: Ctx, count: number, depth: number): TypeShape[] {
  const members: TypeShape[] = [];
  const n = Math.min(count, 4);
  for (let i = 0; i < n; i++) {
    const props: PropShape[] = [
      {name: 'kind', optional: false, readonly: false, method: false, shape: {kind: 'literal', value: `t${i}`}},
    ];
    const extra = int(ctx.opts.maxBreadth);
    for (let k = 0; k < extra; k++) {
      props.push({name: `f${k}`, optional: chance(0.3), readonly: false, method: false, shape: genShape(ctx, depth + 2)});
    }
    members.push({kind: 'object', props});
  }
  return members;
}

function brand(): TypeShape {
  const shape: TypeShape = {kind: 'literal', value: pick(['a', 7, true])};
  return {
    kind: 'object',
    props: [{name: pick(['__brand', 'unit']), optional: chance(0.3), readonly: true, method: false, shape}],
  };
}

// DISJOINT property names per member: a conflict is `never`, which sends the checker into a pathological state.
function genIntersection(ctx: Ctx, depth: number): TypeShape {
  const count = 2 + int(2);
  const members: TypeShape[] = [];
  for (let i = 0; i < count; i++) {
    const props: PropShape[] = [];
    const fields = 1 + int(ctx.opts.maxBreadth);
    for (let k = 0; k < fields; k++) {
      props.push({
        name: `m${i}_${k}`,
        optional: chance(0.3),
        readonly: chance(0.2),
        method: false,
        shape: genShape(ctx, depth + 2),
      });
    }
    members.push({kind: 'object', props});
  }
  // Only a brand joins a primitive: any other object there is a build error.
  if (ctx.opts.wild && chance(0.25))
    return {kind: 'intersection', members: [pick<TypeShape>([{kind: 'string'}, {kind: 'number'}]), brand()]};
  return {kind: 'intersection', members};
}

// =============================================================================
// Rendering — TypeShape / Decl → TS source.
// =============================================================================

function isIdent(name: string): boolean {
  return /^[A-Za-z_$][A-Za-z0-9_$]*$/.test(name);
}
function renderKey(name: string): string {
  return isIdent(name) ? name : JSON.stringify(name);
}

// Structural decorations render through the SHIPPED FormattedArray /
// FormattedObject wrappers (imported via FUZZ_FORMAT_PREAMBLE) — the params
// bag below is the keyword vocabulary under test, not a restated encoding;
// the wrappers own the sentinel lowering, so it can never drift from the
// door's. Key order is fixed so a seed replays byte-identically.
function collectionStructuralParams(structural: CollectionStructural, ownChild: string, containsChild = 'number'): string {
  const parts: string[] = [];
  if (structural.uniqueItems) parts.push('uniqueItems: true');
  if (structural.minItems !== undefined) parts.push(`minItems: ${structural.minItems}`);
  if (structural.maxItems !== undefined) parts.push(`maxItems: ${structural.maxItems}`);
  if (structural.contains) {
    // The pinned child (a plain number, or the `[unknown, number]` pair a Map
    // entry is); min 1 spells NO minContains (the Contains default on both
    // sides).
    parts.push(`contains: ${structural.contains.own ? ownChild : containsChild}`);
    if (structural.contains.min > 1) parts.push(`minContains: ${structural.contains.min}`);
    if (structural.contains.max !== undefined) parts.push(`maxContains: ${structural.contains.max}`);
  }
  return `{${parts.join('; ')}}`;
}
function recordStructuralParams(structural: ObjectStructural): string {
  const parts: string[] = [];
  if (structural.minProperties !== undefined) parts.push(`minProperties: ${structural.minProperties}`);
  if (structural.maxProperties !== undefined) parts.push(`maxProperties: ${structural.maxProperties}`);
  // Fixed vocabularies matching the renderSchema twins ('^n_' → number keys;
  // maxLength-3 key names).
  if (structural.patternProps) parts.push(`patternProperties: {'^n_': number}`);
  if (structural.propNames) parts.push('propertyNames: TF.String<{maxLength: 3}>');
  return `{${parts.join('; ')}}`;
}

export function renderType(shape: TypeShape): string {
  switch (shape.kind) {
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'symbol':
    case 'any':
    case 'unknown':
    case 'never':
    case 'void':
      return shape.kind;
    case 'null':
      return 'null';
    case 'undefined':
      return 'undefined';
    case 'date':
      return 'Date';
    case 'url':
      return 'URL';
    case 'regexp':
      return 'RegExp';
    case 'literal':
      return typeof shape.value === 'string' ? JSON.stringify(shape.value) : String(shape.value);
    case 'array': {
      const text = `Array<${renderType(shape.elem)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedArray<${text}, ${collectionStructuralParams(shape.structural, renderType(shape.elem))}>`;
    }
    case 'tuple': {
      const optionalFrom = shape.optionalFrom ?? shape.elems.length;
      const slots = shape.elems.map((elem, i) => {
        const mark = i >= optionalFrom ? '?' : '';
        return shape.labels ? `${shape.labels[i]}${mark}: ${renderType(elem)}` : `${renderType(elem)}${mark}`;
      });
      if (shape.rest) {
        const rest = `Array<${renderType(shape.rest)}>`;
        slots.push(shape.labels ? `...${shape.labels[shape.elems.length]}: ${rest}` : `...${rest}`);
      }
      return `[${slots.join(', ')}]`;
    }
    case 'record': {
      const text = `Record<${shape.key ? FORMAT_LEAVES[shape.key].tsText : 'string'}, ${renderType(shape.value)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedObject<${text}, ${recordStructuralParams(shape.structural)}>`;
    }
    case 'map': {
      const text = `Map<${renderType(shape.key)}, ${renderType(shape.value)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedMap<${text}, ${collectionStructuralParams(shape.structural, `[${renderType(shape.key)}, ${renderType(shape.value)}]`, '[unknown, number]')}>`;
    }
    case 'set': {
      const text = `Set<${renderType(shape.elem)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedSet<${text}, ${collectionStructuralParams(shape.structural, renderType(shape.elem))}>`;
    }
    case 'promise':
      return `Promise<${renderType(shape.value)}>`;
    case 'function':
      return `((${shape.params.map((p, i) => `a${i}: ${renderType(p)}`).join(', ')}) => ${renderType(shape.ret)})`;
    case 'arraybuffer':
      return 'ArrayBuffer';
    case 'sharedarraybuffer':
      return 'SharedArrayBuffer';
    case 'dataview':
      return 'DataView';
    case 'typedarray':
      return shape.name;
    case 'format':
      return FORMAT_LEAVES[shape.name].tsText;
    case 'ref':
      return shape.name;
    case 'union':
      return `(${shape.members.map(renderType).join(' | ')})`;
    case 'intersection':
      return `(${shape.members.map(renderType).join(' & ')})`;
    case 'object': {
      const parts = shape.props.map(renderProp);
      if (shape.index) {
        // The key kind set comes from the generator (string / number / symbol or
        // any union). genObject keeps it valid: a `string` key forces the named
        // props to the index value type. The tsValidate gate drops any residual
        // invalid combo. Legacy fixtures without `indexKey` default to `string`.
        const kinds = shape.indexKey ?? ['string'];
        parts.push(`[k: ${kinds.join(' | ')}]: ${renderType(shape.index)}`);
      }
      return parts.length ? `{${parts.join('; ')}}` : '{}';
    }
  }
}

function renderProp(prop: PropShape): string {
  const ro = prop.readonly ? 'readonly ' : '';
  const opt = prop.optional ? '?' : '';
  if (prop.method && prop.shape.kind === 'function') {
    const fn = prop.shape;
    return `${ro}${renderKey(prop.name)}${opt}(${fn.params.map((p, i) => `a${i}: ${renderType(p)}`).join(', ')}): ${renderType(fn.ret)}`;
  }
  return `${ro}${renderKey(prop.name)}${opt}: ${renderType(prop.shape)}`;
}

/** ` extends A` / ` extends B, C`, or nothing. **/
function heritageClause(decl: Decl): string {
  if (decl.kind !== 'interface' && decl.kind !== 'class') return '';
  return decl.extends?.length ? ` extends ${decl.extends.join(', ')}` : '';
}

export function renderDecl(decl: Decl): string {
  switch (decl.kind) {
    case 'interface': {
      const callSigs = (decl.calls ?? []).map(
        (sig) => `(${sig.params.map((p, i) => `a${i}: ${renderType(p)}`).join(', ')}): ${renderType(sig.ret)}`
      );
      const parts = [...callSigs, ...(decl.ownProps ?? decl.props).map(renderProp)];
      return `interface ${decl.name}${heritageClause(decl)} {${parts.join('; ')}}`;
    }
    case 'type':
      return `type ${decl.name} = ${renderType(decl.shape)};`;
    case 'class':
      // `declare class` — type-only, no method bodies needed for the scan.
      return `declare class ${decl.name}${heritageClause(decl)} {${(decl.ownProps ?? decl.props).map(renderProp).join('; ')}}`;
    case 'enum':
      return `enum ${decl.name} {${decl.members
        .map((m) =>
          m.value === undefined ? m.name : `${m.name} = ${typeof m.value === 'string' ? JSON.stringify(m.value) : m.value}`
        )
        .join(', ')}}`;
  }
}

/** Decls lead with the brand import preamble when formats are used, so every lane's `${decls}` needs no wiring. **/
export function renderGenerated(gen: GeneratedType): {decls: string; rootExpr: string} {
  const decls = gen.decls.map(renderDecl).join('\n');
  const withPreamble = usesFormatLeaves(gen) ? `${FUZZ_FORMAT_PREAMBLE}\n${decls}` : decls;
  return {decls: withPreamble, rootExpr: renderType(gen.root)};
}

/** Short human-readable summary for titles / logs. **/
export function describeType(gen: GeneratedType): string {
  const d = gen.decls.length ? `[${gen.decls.length}d] ` : '';
  return d + describeShape(gen.root);
}

export function describeShape(shape: TypeShape, depth = 0): string {
  if (depth > 2) return '…';
  switch (shape.kind) {
    case 'array':
      return `${describeShape(shape.elem, depth + 1)}[]`;
    case 'tuple': {
      const optionalFrom = shape.optionalFrom ?? shape.elems.length;
      const slots = shape.elems.map((s, i) => `${describeShape(s, depth + 1)}${i >= optionalFrom ? '?' : ''}`);
      if (shape.rest) slots.push(`...${describeShape(shape.rest, depth + 1)}[]`);
      return `[${shape.labels ? 'lbl:' : ''}${slots.join(',')}]`;
    }
    case 'object':
      return `{${shape.props.length}${shape.index ? '+idx' : ''}}`;
    case 'record':
      return `Rec<${describeShape(shape.value, depth + 1)}>`;
    case 'map':
      return `Map<${describeShape(shape.key, depth + 1)},${describeShape(shape.value, depth + 1)}>${shape.structural?.maxItems === undefined ? '' : `≤${shape.structural.maxItems}`}`;
    case 'set':
      return `Set<${describeShape(shape.elem, depth + 1)}>${shape.structural?.maxItems === undefined ? '' : `≤${shape.structural.maxItems}`}`;
    case 'promise':
      return `Promise<${describeShape(shape.value, depth + 1)}>`;
    case 'function':
      return `fn(${shape.params.length})`;
    case 'union':
      return `(${shape.members.map((s) => describeShape(s, depth + 1)).join('|')})`;
    case 'intersection':
      return `(${shape.members.map((s) => describeShape(s, depth + 1)).join('&')})`;
    case 'literal':
      return typeof shape.value === 'string' ? `'${shape.value}'` : String(shape.value);
    case 'format':
      return `F:${shape.name}`;
    case 'ref':
      return shape.name;
    case 'number':
    case 'string':
    case 'boolean':
    case 'bigint':
    case 'null':
    case 'undefined':
    case 'date':
    case 'url':
    case 'regexp':
    case 'any':
    case 'unknown':
    case 'never':
    case 'void':
    case 'symbol':
    case 'arraybuffer':
    case 'sharedarraybuffer':
    case 'dataview':
    case 'typedarray':
      return shape.kind;
    default: {
      shape satisfies never;
      return (shape as TypeShape).kind;
    }
  }
}

// --- ref-graph analysis (recursion detection) ---

function collectRefs(shape: TypeShape, out: Set<string>): void {
  if (shape.kind === 'ref') out.add(shape.name);
  else childShapes(shape).forEach((child) => collectRefs(child, out));
}

function declRefs(decl: Decl): Set<string> {
  const out = new Set<string>();
  // Without this edge pruneUnreachableDecls drops a base reached only through `extends`, leaving it undeclared.
  if (decl.kind === 'interface' || decl.kind === 'class') decl.extends?.forEach((base) => out.add(base));
  declShapes(decl).forEach((shape) => collectRefs(shape, out));
  return out;
}

/** A drawn value of a type with a reference cycle may not conform, so runners keep it from the value oracles. **/
export function isRecursive(gen: GeneratedType): boolean {
  const byName = new Map(gen.decls.map((d) => [d.name, d] as const));
  const reachesSelf = (start: string): boolean => {
    const seen = new Set<string>();
    const stack = [...declRefs(byName.get(start)!)];
    while (stack.length) {
      const name = stack.pop()!;
      if (name === start) return true;
      if (seen.has(name) || !byName.has(name)) continue;
      seen.add(name);
      for (const ref of declRefs(byName.get(name)!)) stack.push(ref);
    }
    return false;
  };
  return gen.decls.some((d) => (d.kind === 'interface' || d.kind === 'class' || d.kind === 'type') && reachesSelf(d.name));
}

/** Total node count across decls + root — used by tests to bound size. **/
export function countNodes(gen: GeneratedType): number {
  let total = 0;
  const walk = (shape: TypeShape): void => {
    total++;
    childShapes(shape).forEach(walk);
  };

  for (const decl of gen.decls) {
    if (decl.kind === 'enum') total++;
    declShapes(decl).forEach(walk);
  }
  walk(gen.root);
  return total;
}
