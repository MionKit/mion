// Phase 2 — the THIRD giant switch: a seeded, recursive generator of random
// TypeScript types, deliberately spanning the WIDEST shape space we can throw at
// the pipeline. Where Phase 1 fuzzes VALUES against fixed types, this fuzzes the
// TYPES themselves: each generated type becomes a real declaration with one
// createX<T>() / getRunTypeId<T>() call site per family, and the whole Go
// resolver → plugin → runtime pipeline must handle it without crashing.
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
  // `optional` makes the last N `elems` optional slots, `rest` adds a `...rest[]` slot; only `mixedUnions` draws them.
  | {kind: 'tuple'; elems: TypeShape[]; labels?: string[]; optional?: number; rest?: TypeShape}
  | {kind: 'object'; props: PropShape[]; index?: TypeShape; indexKey?: IndexKeyKind[]}
  | {kind: 'record'; value: TypeShape; structural?: ObjectStructural}
  // `noParseForm` is set by the `mixedUnions` flavour when it builds a union that has no JSON parse form;
  // `staticOverlap` when a static build cannot tell its object members apart though the union reads back as written.
  | {kind: 'union'; members: TypeShape[]; noParseForm?: 'overlap'; staticOverlap?: true}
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
  | 'jsonContent';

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
   *  __rtContains sentinel. **/
  contains?: {min: number; max?: number};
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
  family: 'string' | 'number';
  tsText: string;
  schema: Record<string, unknown>;
  valid: readonly (string | number)[];
  counter: readonly (string | number)[];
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
};
export const FORMAT_LEAF_NAMES = Object.keys(FORMAT_LEAVES) as readonly FormatLeafName[];

/** Fixture preamble every resolver-lane renderer prepends when a generated
 *  type carries format / structural shapes: the SHIPPED brands, imported for
 *  real. Nothing is restated, so nothing can drift — the
 *  harnesses put the actual `src/` tree in the resolver's virtual filesystem
 *  (SRC_OVERLAY in typeFuzzHarness.ts) and tsValidate anchors its virtual
 *  file at the package
 *  root, so both resolve these relative imports to the same shipped
 *  sources. **/
/** The format leaves whose values have a JSON maximum: every number leaf (a
 *  number always spells at most 24 bytes) and the one bounded string leaf. The
 *  json-size lane's `formatLeafPool`. **/
export const BOUNDED_FORMAT_LEAVES: readonly FormatLeafName[] = (Object.keys(FORMAT_LEAVES) as FormatLeafName[]).filter(
  (name) => FORMAT_LEAVES[name].family === 'number' || name === 'maxLen8'
);

export const FUZZ_FORMAT_PREAMBLE = "import type * as TF from './src/formats/index.ts';";

/** The PACKAGE-import twin, for lanes whose fixtures live in a real on-disk
 *  project with the shipped dist installed (the convert roundtrip lane) — the
 *  same shipped types, resolved the way a consumer install resolves them. **/
export const FUZZ_FORMAT_PREAMBLE_PACKAGE = "import type * as TF from '@mionjs/run-types/formats';";

/** Does this shape carry a structural params bag? The kinds that CAN are the
 *  four the generator decorates, and this is the ONE place that list lives.
 *  A copy of it drifted once (the elision lane's E3 gate listed only array and
 *  record), which silently let bounded Sets and Maps into an oracle whose value
 *  generator does not model the constraints, so a conforming-by-construction
 *  value could be honestly invalid. Every reader goes through here. **/
export function hasStructuralParams(shape: TypeShape): boolean {
  switch (shape.kind) {
    case 'array':
    case 'record':
    case 'set':
    case 'map':
      return shape.structural !== undefined;
    default:
      return false;
  }
}

// Walk every shape a generated type reaches (declaration members and the root),
// stopping at the first hit. Shared by the two whole-type predicates below.
export function anyShape(gen: GeneratedType, predicate: (shape: TypeShape) => boolean): boolean {
  let found = false;
  const walk = (shape: TypeShape): void => {
    if (found) return;
    if (predicate(shape)) {
      found = true;
      return;
    }
    childShapes(shape).forEach(walk);
  };
  for (const decl of gen.decls) {
    if (decl.kind === 'interface' || decl.kind === 'class') decl.props.forEach((p) => walk(p.shape));
    else if (decl.kind === 'type') walk(decl.shape);
  }
  walk(gen.root);
  return found;
}

/** Diagnostic code per refusal. Overlap stays last: the encoder reports it, and a refused member stops it first. **/
export const STATIC_REFUSAL_CODES = {
  classInstance: 'static-data-class-instance',
  untyped: 'static-data-untyped',
  tupleLayout: 'static-data-tuple-layout',
  mixedKeys: 'static-data-mixed-keys',
  overlap: 'static-data-union-overlap',
} as const;

export type StaticRefusal = keyof typeof STATIC_REFUSAL_CODES;

/** Member kinds a data projection drops, so they never count as a named data key. **/
const NOT_DATA_KINDS: ReadonlySet<string> = new Set(['function', 'promise', 'symbol', 'never']);

/** The wire keeps an index signature unless its value is not data or only symbols key it. **/
const keepsIndex = (shape: {index?: TypeShape; indexKey?: IndexKeyKind[]}): boolean =>
  !!shape.index && !NOT_DATA_KINDS.has(shape.index.kind) && !shape.indexKey?.every((key) => key === 'symbol');

/** The type holds a member the wire reads untyped: `any`, `unknown`, or an object with no data member (`{}`). **/
export function writesUntyped(gen: GeneratedType): boolean {
  const noData = (props: PropShape[]) => props.every((prop) => NOT_DATA_KINDS.has(prop.shape.kind));
  const decls = new Map(gen.decls.map((decl) => [decl.name, decl]));
  return anyShape(gen, (shape) => {
    if (shape.kind === 'any' || shape.kind === 'unknown') return true;
    if (shape.kind === 'object') return noData(shape.props) && !keepsIndex(shape);
    // A declaration counts where a position reaches it; a call signature makes it a function, not `{}`.
    const decl = shape.kind === 'ref' ? decls.get(shape.name) : undefined;
    return (
      (decl?.kind === 'interface' || decl?.kind === 'class') && !('calls' in decl && decl.calls?.length) && noData(decl.props)
    );
  });
}

/** Every reason a static build refuses a data type (the marked preset), walked from the root, in the order a mark
 *  picks them: a user class first, since a class beside another object is also an overlap. Empty when the static build
 *  holds the type. A union holding `any` / `unknown` is that word to TypeScript, so its other members never count. **/
export function staticRefusals(gen: GeneratedType): StaticRefusal[] {
  const decls = new Map(gen.decls.map((decl) => [decl.name, decl] as const));
  const found = new Set<StaticRefusal>();
  const visited = new Set<string>();
  const untyped = (shape: TypeShape) => shape.kind === 'any' || shape.kind === 'unknown';
  const sameType = (shapes: TypeShape[]) => shapes.every((shape) => JSON.stringify(shape) === JSON.stringify(shapes[0]));
  // Members `Array.isArray` passes; a tuple with an optional or rest slot is several lengths already.
  const arrayShapes = (shape: TypeShape): number =>
    shape.kind === 'array' ? 1 : shape.kind === 'tuple' ? ((shape.optional ?? 0) > 0 || shape.rest ? 2 : 1) : 0;
  // Two object members sharing a key of different types need a wrapper per member on that key, which static refuses.
  // A literal key is a tag, which tells the members apart instead.
  const sharedKeyClash = (members: TypeShape[]): boolean => {
    const byKey = new Map<string, string>();
    for (const member of members) {
      if (member.kind !== 'object') continue;
      for (const prop of member.props) {
        if (prop.shape.kind === 'literal') continue;
        const text = JSON.stringify(prop.shape);
        if (byKey.has(prop.name) && byKey.get(prop.name) !== text) return true;
        byKey.set(prop.name, text);
      }
    }
    return false;
  };
  const visit = (shape: TypeShape): void => {
    if (untyped(shape) || (shape.kind === 'union' && shape.members.some(untyped))) {
      found.add('untyped');
      return;
    }
    if (shape.kind === 'ref') {
      const decl = decls.get(shape.name);
      if (!decl || visited.has(decl.name)) return;
      visited.add(decl.name);
      if (decl.kind === 'class') found.add('classInstance');
      if (decl.kind === 'interface' || decl.kind === 'class') decl.props.forEach((prop) => visit(prop.shape));
      else if (decl.kind === 'type') visit(decl.shape);
      return;
    }
    // A rest tuple whose slots all hold one type is an array on the wire.
    if (shape.kind === 'tuple' && ((shape.optional ?? 0) > 0 || (!!shape.rest && !sameType([...shape.elems, shape.rest]))))
      found.add('tupleLayout');
    if (
      shape.kind === 'union' &&
      (shape.noParseForm === 'overlap' ||
        shape.staticOverlap ||
        shape.members.reduce((n, m) => n + arrayShapes(m), 0) > 1 ||
        sharedKeyClash(shape.members))
    )
      found.add('overlap');
    // An index signature beside named data keys has no typed key listing.
    if (shape.kind === 'object' && keepsIndex(shape) && shape.props.some((prop) => !NOT_DATA_KINDS.has(prop.shape.kind)))
      found.add('mixedKeys');
    childShapes(shape).forEach(visit);
  };
  visit(gen.root);
  return (Object.keys(STATIC_REFUSAL_CODES) as StaticRefusal[]).filter((reason) => found.has(reason));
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
      return shape.rest ? [...shape.elems, shape.rest] : shape.elems;
    case 'union':
    case 'intersection':
      return shape.members;
    case 'function':
      return [...shape.params, shape.ret];
    case 'object':
      return [...shape.props.map((p) => p.shape), ...(shape.index ? [shape.index] : [])];
    default:
      return [];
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
  /** Set under `GenOptions.markNoParseForm` when two object shapes in one union payload leave no parse form (`WP_<id>`). **/
  noParseForm?: 'overlap';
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
  /** Add a fourth union flavour that reaches the JSON envelope (`mixedPool`). Members may share a value (an empty
   *  array), so only the typed-emit lane, whose rules hold for any member the encoder picks, sets it. **/
  mixedUnions?: boolean;
  /** Mark each type that has no JSON parse form (`GeneratedType.noParseForm`). The mark only models what a data
   *  preset writes, so `wild` and `nonDataTypes` must be off; tagged union arms then get their own field names. **/
  markNoParseForm?: boolean;
  /** Make the root a union, a mixed one under `mixedUnions`. **/
  unionRoot?: boolean;
  /** The hard case a mixed root union starts from, an index into `MIXED_CASES`; random when absent. **/
  mixedCase?: number;
}

export const WILD_GEN_OPTIONS: GenOptions = {
  maxDepth: 4,
  maxBreadth: 4,
  wild: true,
  nonDataTypes: true,
  weirdKeys: true,
  named: true,
  tupleLabels: true,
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
  if (opts.markNoParseForm && (opts.wild || opts.nonDataTypes))
    throw new Error('markNoParseForm needs wild and nonDataTypes off');
  const ctx: Ctx = {opts, decls: [], refs: [], nameSeq: 0};
  if (opts.named) {
    const declCount = int(3); // 0–2 named decls
    for (let i = 0; i < declCount; i++) genDecl(ctx);
  }
  const root = !opts.unionRoot ? genShape(ctx, 0) : opts.mixedUnions ? genMixedUnion(ctx, opts.mixedCase) : genUnion(ctx, 0);
  flattenHeritage(ctx.decls);
  const gen = pruneUnreachableDecls({decls: ctx.decls, root});
  if (!opts.markNoParseForm) return gen;
  let mark: 'overlap' | undefined;
  anyShape(gen, (shape) => {
    mark = shape.kind === 'union' ? shape.noParseForm : undefined;
    return mark !== undefined;
  });
  return mark ? {...gen, noParseForm: mark} : gen;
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
  if (shape.kind === 'union') return shape.members.some(admitsUndefined);
  return shape.kind === 'undefined' || shape.kind === 'any' || shape.kind === 'unknown' || shape.kind === 'void';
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

/** Sometimes decorate an array / record with structural params
 *  (structuralFormats lanes only). Small bounds; the convergence oracle
 *  never draws values. **/
function withArrayStructural(ctx: Ctx, shape: TypeShape & {kind: 'array'}): TypeShape {
  // the bounded lane draws values, so only the bound the product mock honours
  if (ctx.opts.boundedSizes) return {...shape, structural: {maxItems: 1 + int(4)}};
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
  // Labeled tuples label EVERY slot (TS grammar); labels are id data, so the
  // pipeline must keep same-shape labeled/unlabeled tuples distinct.
  if (ctx.opts.tupleLabels && chance(1 / 3)) {
    return {kind: 'tuple', elems, labels: elems.map((_, i) => `k${i}`)};
  }
  return {kind: 'tuple', elems};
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
  // The mixed flavour is appended so the other lanes keep their draw by index.
  if (ctx.opts.mixedUnions && chance(0.5)) return genMixedUnion(ctx);
  const flavour = pick(['literals', 'primitives', 'tagged'] as const);
  const count = 2 + int(Math.max(1, ctx.opts.maxBreadth - 1));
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

function genTaggedObjects(ctx: Ctx, count: number, depth: number): TypeShape[] {
  const members: TypeShape[] = [];
  const n = Math.min(count, 4);
  for (let i = 0; i < n; i++) {
    const props: PropShape[] = [
      {name: 'kind', optional: false, readonly: false, method: false, shape: {kind: 'literal', value: `t${i}`}},
    ];
    const extra = int(ctx.opts.maxBreadth);
    // A field two arms share merges both arms' values in the parse form, which the no-parse-form mark does not model.
    const prefix = ctx.opts.markNoParseForm ? `f${i}_` : 'f';
    for (let k = 0; k < extra; k++) {
      props.push({name: `${prefix}${k}`, optional: chance(0.3), readonly: false, method: false, shape: genShape(ctx, depth + 2)});
    }
    members.push({kind: 'object', props});
  }
  return members;
}

// `group` is what the parse form merge sees: object literals merge into one shape, a class or a record is its own.
type MixedMember<K extends string = MixedKey> = {
  key: K;
  group: 'leaf' | 'array' | 'merged' | 'class' | 'record' | 'unknown' | 'mixed-keys';
  shape: TypeShape;
};

const prop = (name: string, shape: TypeShape): PropShape => ({name, optional: false, readonly: false, method: false, shape});

function mixedPool(ctx: Ctx) {
  const leaf = <K extends string>(key: K, shape: TypeShape): MixedMember<K> => ({key, group: 'leaf', shape});
  const array = <K extends string>(key: K, shape: TypeShape): MixedMember<K> => ({key, group: 'array', shape});
  const tagged = <T extends string>(tag: T, at: TypeShape): MixedMember<`tagged-${T}`> => ({
    key: `tagged-${tag}`,
    group: 'merged',
    shape: {kind: 'object', props: [prop('kind', {kind: 'literal', value: tag}), prop('at', at)]},
  });
  return [
    leaf('date', {kind: 'date'}),
    leaf('url', {kind: 'url'}),
    leaf('bigint', {kind: 'bigint'}),
    leaf('undefined', {kind: 'undefined'}),
    leaf('null', {kind: 'null'}),
    array('numbers', {kind: 'array', elem: {kind: 'number'}}),
    array('strings', {kind: 'array', elem: {kind: 'string'}}),
    array('dates', {kind: 'array', elem: {kind: 'date'}}),
    array('pair', {kind: 'tuple', elems: [{kind: 'boolean'}, {kind: 'number'}]}),
    array('optional', {kind: 'tuple', elems: [{kind: 'boolean'}, {kind: 'date'}, {kind: 'number'}], optional: 1 + int(2)}),
    array('rest', {
      kind: 'tuple',
      elems: [{kind: 'boolean'}, {kind: 'date'}],
      ...(chance(0.5) ? {optional: 1} : {}),
      rest: pick<TypeShape>([{kind: 'bigint'}, {kind: 'number'}]),
    }),
    array('map', {kind: 'map', key: {kind: 'string'}, value: {kind: 'date'}}),
    array('set', {kind: 'set', elem: {kind: 'string'}}),
    {key: 'record' as const, group: 'record' as const, shape: {kind: 'record', value: {kind: 'number'}} as TypeShape},
    // Two object literals sharing a key with different types: the encoder wraps that key per member.
    tagged('m0', {kind: 'date'}),
    tagged('m1', {kind: 'bigint'}),
    {key: 'class' as const, group: 'class' as const, shape: {kind: 'ref', name: mixedClass(ctx)} as TypeShape},
    {key: 'unknown' as const, group: 'unknown' as const, shape: {kind: 'unknown'} as TypeShape},
    // Named keys beside an index signature: a static build cannot list the other keys from the type.
    {
      key: 'mixed-keys' as const,
      group: 'mixed-keys' as const,
      shape: {kind: 'object', props: [prop('id', {kind: 'number'})], index: {kind: 'number'}, indexKey: ['string']} as TypeShape,
    },
  ];
}

type MixedKey = ReturnType<typeof mixedPool>[number]['key'];

/** Members the encoder writes as plain JSON: a union of only these is not wrapped per member. **/
const RAW_MIXED_KEYS: ReadonlySet<MixedKey> = new Set(['null', 'numbers', 'strings', 'pair', 'record', 'mixed-keys']);

/** A `declare class` with a literal tag, so no other member's value fits it; one per type, made on first use. **/
function mixedClass(ctx: Ctx): string {
  const existing = ctx.decls.find((decl) => decl.kind === 'class' && decl.name.startsWith('W'));
  if (existing) return existing.name;
  const name = freshName(ctx, 'W');
  ctx.decls.push({kind: 'class', name, props: [prop('cls', {kind: 'literal', value: name}), prop('n', {kind: 'number'})]});
  return name;
}

// The hard cases each mixed union may start from, then filled up to 2-5 members from the whole pool. The first six
// are the ones the typed emit lane counts, so a short run reaches them first.
export const MIXED_CASES: readonly (readonly MixedKey[])[] = [
  ['unknown'],
  ['class', 'tagged-m0'],
  ['optional'],
  ['mixed-keys'],
  ['rest'],
  ['strings', 'numbers'],
  ['map', 'set'],
  ['date', 'url'],
  ['class', 'record'],
  ['tagged-m0', 'tagged-m1'],
  [],
];

// The members are value level disjoint except where two arrays share the empty array or two tuples a short value:
// whichever arm the encoder picks, the document still fits the wire, decodes and re-encodes the same.
function genMixedUnion(ctx: Ctx, mixedCase?: number): TypeShape {
  const pool = mixedPool(ctx);
  const byKey = new Map(pool.map((member) => [member.key, member] as const));
  const start = mixedCase === undefined ? pick(MIXED_CASES) : MIXED_CASES[mixedCase % MIXED_CASES.length];
  const chosen: MixedMember[] = start.map((key) => byKey.get(key)!);
  const target = 2 + int(4);
  // `unknown` swallows the union and a mixed keys object refuses it, so each is only kept when the seed asked for it.
  const rest = pool.filter((member) => member.group !== 'unknown' && member.group !== 'mixed-keys' && !chosen.includes(member));
  while (chosen.length < target && rest.length) chosen.push(rest.splice(int(rest.length), 1)[0]);
  // A class decl made for a pool that did not keep it would be an orphan the prune drops; nothing else to undo.
  // An indexed object stays its own arm, like a record; object literals merge into one.
  const groups = chosen.filter((member) => ['class', 'record', 'mixed-keys'].includes(member.group)).length;
  const objectShapes = groups + (chosen.some((member) => member.group === 'merged') ? 1 : 0);
  const union: TypeShape = {kind: 'union', members: chosen.map((member) => member.shape)};
  if (!ctx.opts.markNoParseForm) return union;
  // `unknown` swallows the union, which the parse form reads as `unknown`
  if (chosen.some((member) => member.group === 'unknown')) return union;
  if (objectShapes < 2) return union;
  // A union of plain JSON members is read back as written, so only a wrapped one has no parse form.
  return chosen.every((member) => RAW_MIXED_KEYS.has(member.key))
    ? {...union, staticOverlap: true}
    : {...union, noParseForm: 'overlap'};
}

// Intersections of OBJECTS with DISJOINT property names per member, so the merge
// is a clean structural union (always inhabitable, and no conflicting-property
// `never`s — those send the checker into a pathological state). Mixing in a
// primitive (wild only) is a cheap `string & {…}` brand, not a conflict.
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
  if (ctx.opts.wild && chance(0.25)) members.push(pick<TypeShape>([{kind: 'string'}, {kind: 'number'}]));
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
function collectionStructuralParams(structural: CollectionStructural, containsChild = 'number'): string {
  const parts: string[] = [];
  if (structural.uniqueItems) parts.push('uniqueItems: true');
  if (structural.minItems !== undefined) parts.push(`minItems: ${structural.minItems}`);
  if (structural.maxItems !== undefined) parts.push(`maxItems: ${structural.maxItems}`);
  if (structural.contains) {
    // The pinned child (a plain number, or the `[unknown, number]` pair a Map
    // entry is); min 1 spells NO minContains (the Contains default on both
    // sides).
    parts.push(`contains: ${containsChild}`);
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
      return `TF.FormattedArray<${text}, ${collectionStructuralParams(shape.structural)}>`;
    }
    case 'tuple': {
      const required = shape.elems.length - (shape.optional ?? 0);
      const mark = (i: number) => (i >= required ? '?' : '');
      const slots = shape.labels
        ? shape.elems.map((elem, i) => `${shape.labels?.[i]}${mark(i)}: ${renderType(elem)}`)
        : shape.elems.map((elem, i) => `${renderType(elem)}${mark(i)}`);
      if (shape.rest) slots.push(`...${shape.labels ? 'rest: ' : ''}${renderType(shape.rest)}[]`);
      return `[${slots.join(', ')}]`;
    }
    case 'record': {
      const text = `Record<string, ${renderType(shape.value)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedObject<${text}, ${recordStructuralParams(shape.structural)}>`;
    }
    case 'map': {
      const text = `Map<${renderType(shape.key)}, ${renderType(shape.value)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedMap<${text}, ${collectionStructuralParams(shape.structural, '[unknown, number]')}>`;
    }
    case 'set': {
      const text = `Set<${renderType(shape.elem)}>`;
      if (!shape.structural) return text;
      return `TF.FormattedSet<${text}, ${collectionStructuralParams(shape.structural)}>`;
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
export function renderGenerated(gen: GeneratedType, preamble: string = FUZZ_FORMAT_PREAMBLE): {decls: string; rootExpr: string} {
  const decls = gen.decls.map(renderDecl).join('\n');
  const withPreamble = usesFormatLeaves(gen) ? `${preamble}\n${decls}` : decls;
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
      const slots = shape.elems.map((slot) => describeShape(slot, depth + 1));
      if (shape.optional) slots.push(`${shape.optional}?`);
      if (shape.rest) slots.push(`...${describeShape(shape.rest, depth + 1)}`);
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
    default:
      return shape.kind;
  }
}

// --- ref-graph analysis (recursion detection) ---

function collectRefs(shape: TypeShape, out: Set<string>): void {
  switch (shape.kind) {
    case 'ref':
      out.add(shape.name);
      return;
    case 'array':
    case 'set':
      return collectRefs(shape.elem, out);
    case 'record':
    case 'promise':
      return collectRefs(shape.value, out);
    case 'map':
      collectRefs(shape.key, out);
      collectRefs(shape.value, out);
      return;
    case 'tuple':
      shape.elems.forEach((s) => collectRefs(s, out));
      if (shape.rest) collectRefs(shape.rest, out);
      return;
    case 'union':
    case 'intersection':
      shape.members.forEach((s) => collectRefs(s, out));
      return;
    case 'function':
      shape.params.forEach((s) => collectRefs(s, out));
      collectRefs(shape.ret, out);
      return;
    case 'object':
      shape.props.forEach((p) => collectRefs(p.shape, out));
      if (shape.index) collectRefs(shape.index, out);
      return;
  }
}

function declRefs(decl: Decl): Set<string> {
  const out = new Set<string>();
  if (decl.kind === 'interface' || decl.kind === 'class') {
    // A base is a real dependency: without this edge pruneUnreachableDecls
    // drops a base reached ONLY through `extends`, and the rendered source
    // names a type that was never declared.
    decl.extends?.forEach((base) => out.add(base));
    decl.props.forEach((p) => collectRefs(p.shape, out));
    if (decl.kind === 'interface' && decl.calls) {
      for (const sig of decl.calls) {
        sig.params.forEach((p) => collectRefs(p, out));
        collectRefs(sig.ret, out);
      }
    }
  } else if (decl.kind === 'type') collectRefs(decl.shape, out);
  return out;
}

/** True when the type's declarations contain a reference cycle (a recursive /
 *  circular type). The in-process harness linker can't faithfully execute a
 *  cyclic function graph (the real pipeline's CircularRefs suite covers that),
 *  so the runner restricts recursive types to the resolver/emit oracles. **/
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
    switch (shape.kind) {
      case 'array':
      case 'set':
        walk(shape.kind === 'array' ? shape.elem : shape.elem);
        break;
      case 'record':
      case 'promise':
        walk(shape.value);
        break;
      case 'map':
        walk(shape.key);
        walk(shape.value);
        break;
      case 'tuple':
        shape.elems.forEach(walk);
        if (shape.rest) walk(shape.rest);
        break;
      case 'union':
      case 'intersection':
        shape.members.forEach(walk);
        break;
      case 'function':
        shape.params.forEach(walk);
        walk(shape.ret);
        break;
      case 'object':
        shape.props.forEach((p) => walk(p.shape));
        if (shape.index) walk(shape.index);
        break;
    }
  };
  for (const decl of gen.decls) {
    if (decl.kind === 'interface' || decl.kind === 'class') {
      decl.props.forEach((p) => walk(p.shape));
      if (decl.kind === 'interface' && decl.calls)
        for (const sig of decl.calls) {
          sig.params.forEach(walk);
          walk(sig.ret);
        }
    } else if (decl.kind === 'type') walk(decl.shape);
    else total++;
  }
  walk(gen.root);
  return total;
}
