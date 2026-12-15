import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {performance} from 'node:perf_hooks';
import {build} from 'vite';
import runtypes from '../packages/devtools/dist/runtypes/vite.js';

const REPO = process.cwd();
const TMP = fs.mkdtempSync(path.join(os.tmpdir(), 'mion-json-parse-bench-'));
const OUT_DIR = path.join(TMP, 'dist');
const CASES_FILE = path.join(TMP, 'jsonParseCases.ts');
const TSCONFIG_FILE = path.join(TMP, 'tsconfig.json');

fs.writeFileSync(
  CASES_FILE,
  `import {createJsonParseFn, createRestoreFromJsonFn, createValidateFn} from '@mionjs/run-types';
import type * as TF from '@mionjs/run-types/formats';
import type {
  ParseBlogPost,
  ParseEventPayload,
  ParseOrder,
  ParseProductPage,
  ParseToBeChecked,
  ParseUser,
  ParseUserWithDates,
} from '${path.join(REPO, 'container/benchmarks/shared/parse-cases/Realworld.ts')}';
import type {NestedObject, OptionalObject, SimpleObject} from '${path.join(REPO, 'container/benchmarks/shared/parse-cases/Objects.ts')}';
import type {DiscriminatedDateEvent, DiscriminatedJsonUnion} from '${path.join(REPO, 'container/benchmarks/shared/parse-cases/Unions.ts')}';

interface AccountSignup {
  id: TF.UUIDv4;
  email: TF.Email;
  username: TF.String<{minLength: 3; maxLength: 32}>;
  age: TF.Number<{min: 18; max: 120; integer: true}>;
}

interface BoundedNumbers {
  score: TF.Number<{min: 0; max: 100}>;
  ratio: TF.Number<{min: 0; max: 1}>;
  count: TF.Number<{min: 1; integer: true}>;
}

function twoPass(restore: (v: unknown) => unknown, validate: (v: unknown) => boolean) {
  return (s: string) => {
    const restored = restore(JSON.parse(s));
    if (!validate(restored)) throw new Error('validation failed');
    return restored;
  };
}

export const jsonParseClone = {
  'REALWORLD.user': () => createJsonParseFn<ParseUser>(),
  'REALWORLD.order': () => createJsonParseFn<ParseOrder>(),
  'REALWORLD.blog_post': () => createJsonParseFn<ParseBlogPost>(),
  'REALWORLD.product_page': () => createJsonParseFn<ParseProductPage>(),
  'REALWORLD.to_be_checked': () => createJsonParseFn<ParseToBeChecked>(),
  'REALWORLD.user_with_dates': () => createJsonParseFn<ParseUserWithDates>(),
  'REALWORLD.event_payload': () => createJsonParseFn<ParseEventPayload>(),
  'OBJECTS.simple': () => createJsonParseFn<SimpleObject>(),
  'OBJECTS.extra_keys': () => createJsonParseFn<SimpleObject>(),
  'OBJECTS.nested': () => createJsonParseFn<NestedObject>(),
  'OBJECTS.optional_fields': () => createJsonParseFn<OptionalObject>(),
  'OBJECTS.record_numbers': () => createJsonParseFn<Record<string, number>>(),
  'UNIONS.primitive_union': () => createJsonParseFn<string | number | boolean>(),
  'UNIONS.discriminated_json': () => createJsonParseFn<DiscriminatedJsonUnion>(),
  'UNIONS.discriminated_with_date': () => createJsonParseFn<DiscriminatedDateEvent>(),
  'UNIONS.nullable_object': () => createJsonParseFn<{id: number; name: string} | null>(),
  'WIRE_TYPES.date': () => createJsonParseFn<Date>(),
  'WIRE_TYPES.bigint': () => createJsonParseFn<bigint>(),
  'WIRE_TYPES.url': () => createJsonParseFn<URL>(),
  'WIRE_TYPES.set_strings': () => createJsonParseFn<Set<string>>(),
  'WIRE_TYPES.map_string_number': () => createJsonParseFn<Map<string, number>>(),
  'WIRE_TYPES.temporal_instant': () => createJsonParseFn<Temporal.Instant>(),
  'FORMATS.account_signup': () => createJsonParseFn<AccountSignup>(),
  'FORMATS.bounded_numbers': () => createJsonParseFn<BoundedNumbers>(),
};

export const jsonParseMutate = {
  'REALWORLD.user': () => createJsonParseFn<ParseUser>(undefined, {strategy: 'mutate'}),
  'REALWORLD.order': () => createJsonParseFn<ParseOrder>(undefined, {strategy: 'mutate'}),
  'REALWORLD.blog_post': () => createJsonParseFn<ParseBlogPost>(undefined, {strategy: 'mutate'}),
  'REALWORLD.product_page': () => createJsonParseFn<ParseProductPage>(undefined, {strategy: 'mutate'}),
  'REALWORLD.to_be_checked': () => createJsonParseFn<ParseToBeChecked>(undefined, {strategy: 'mutate'}),
  'REALWORLD.user_with_dates': () => createJsonParseFn<ParseUserWithDates>(undefined, {strategy: 'mutate'}),
  'REALWORLD.event_payload': () => createJsonParseFn<ParseEventPayload>(undefined, {strategy: 'mutate'}),
  'OBJECTS.simple': () => createJsonParseFn<SimpleObject>(undefined, {strategy: 'mutate'}),
  'OBJECTS.extra_keys': () => createJsonParseFn<SimpleObject>(undefined, {strategy: 'mutate'}),
  'OBJECTS.nested': () => createJsonParseFn<NestedObject>(undefined, {strategy: 'mutate'}),
  'OBJECTS.optional_fields': () => createJsonParseFn<OptionalObject>(undefined, {strategy: 'mutate'}),
  'OBJECTS.record_numbers': () => createJsonParseFn<Record<string, number>>(undefined, {strategy: 'mutate'}),
  'UNIONS.primitive_union': () => createJsonParseFn<string | number | boolean>(undefined, {strategy: 'mutate'}),
  'UNIONS.discriminated_json': () => createJsonParseFn<DiscriminatedJsonUnion>(undefined, {strategy: 'mutate'}),
  'UNIONS.discriminated_with_date': () => createJsonParseFn<DiscriminatedDateEvent>(undefined, {strategy: 'mutate'}),
  'UNIONS.nullable_object': () => createJsonParseFn<{id: number; name: string} | null>(undefined, {strategy: 'mutate'}),
  'WIRE_TYPES.date': () => createJsonParseFn<Date>(undefined, {strategy: 'mutate'}),
  'WIRE_TYPES.bigint': () => createJsonParseFn<bigint>(undefined, {strategy: 'mutate'}),
  'WIRE_TYPES.url': () => createJsonParseFn<URL>(undefined, {strategy: 'mutate'}),
  'WIRE_TYPES.set_strings': () => createJsonParseFn<Set<string>>(undefined, {strategy: 'mutate'}),
  'WIRE_TYPES.map_string_number': () => createJsonParseFn<Map<string, number>>(undefined, {strategy: 'mutate'}),
  'WIRE_TYPES.temporal_instant': () => createJsonParseFn<Temporal.Instant>(undefined, {strategy: 'mutate'}),
  'FORMATS.account_signup': () => createJsonParseFn<AccountSignup>(undefined, {strategy: 'mutate'}),
  'FORMATS.bounded_numbers': () => createJsonParseFn<BoundedNumbers>(undefined, {strategy: 'mutate'}),
};

export const rvClone = {
  'REALWORLD.user': () => twoPass(createRestoreFromJsonFn<ParseUser>(), createValidateFn<ParseUser>()),
  'REALWORLD.order': () => twoPass(createRestoreFromJsonFn<ParseOrder>(), createValidateFn<ParseOrder>()),
  'REALWORLD.blog_post': () => twoPass(createRestoreFromJsonFn<ParseBlogPost>(), createValidateFn<ParseBlogPost>()),
  'REALWORLD.product_page': () => twoPass(createRestoreFromJsonFn<ParseProductPage>(), createValidateFn<ParseProductPage>()),
  'REALWORLD.to_be_checked': () => twoPass(createRestoreFromJsonFn<ParseToBeChecked>(), createValidateFn<ParseToBeChecked>()),
  'REALWORLD.user_with_dates': () => twoPass(createRestoreFromJsonFn<ParseUserWithDates>(), createValidateFn<ParseUserWithDates>()),
  'REALWORLD.event_payload': () => twoPass(createRestoreFromJsonFn<ParseEventPayload>(), createValidateFn<ParseEventPayload>()),
  'OBJECTS.simple': () => twoPass(createRestoreFromJsonFn<SimpleObject>(), createValidateFn<SimpleObject>()),
  'OBJECTS.extra_keys': () => twoPass(createRestoreFromJsonFn<SimpleObject>(), createValidateFn<SimpleObject>()),
  'OBJECTS.nested': () => twoPass(createRestoreFromJsonFn<NestedObject>(), createValidateFn<NestedObject>()),
  'OBJECTS.optional_fields': () => twoPass(createRestoreFromJsonFn<OptionalObject>(), createValidateFn<OptionalObject>()),
  'OBJECTS.record_numbers': () => twoPass(createRestoreFromJsonFn<Record<string, number>>(), createValidateFn<Record<string, number>>()),
  'UNIONS.primitive_union': () => twoPass(createRestoreFromJsonFn<string | number | boolean>(), createValidateFn<string | number | boolean>()),
  'UNIONS.discriminated_json': () => twoPass(createRestoreFromJsonFn<DiscriminatedJsonUnion>(), createValidateFn<DiscriminatedJsonUnion>()),
  'UNIONS.discriminated_with_date': () => twoPass(createRestoreFromJsonFn<DiscriminatedDateEvent>(), createValidateFn<DiscriminatedDateEvent>()),
  'UNIONS.nullable_object': () => twoPass(createRestoreFromJsonFn<{id: number; name: string} | null>(), createValidateFn<{id: number; name: string} | null>()),
  'WIRE_TYPES.date': () => twoPass(createRestoreFromJsonFn<Date>(), createValidateFn<Date>()),
  'WIRE_TYPES.bigint': () => twoPass(createRestoreFromJsonFn<bigint>(), createValidateFn<bigint>()),
  'WIRE_TYPES.url': () => twoPass(createRestoreFromJsonFn<URL>(), createValidateFn<URL>()),
  'WIRE_TYPES.set_strings': () => twoPass(createRestoreFromJsonFn<Set<string>>(), createValidateFn<Set<string>>()),
  'WIRE_TYPES.map_string_number': () => twoPass(createRestoreFromJsonFn<Map<string, number>>(), createValidateFn<Map<string, number>>()),
  'WIRE_TYPES.temporal_instant': () => twoPass(createRestoreFromJsonFn<Temporal.Instant>(), createValidateFn<Temporal.Instant>()),
  'FORMATS.account_signup': () => twoPass(createRestoreFromJsonFn<AccountSignup>(), createValidateFn<AccountSignup>()),
  'FORMATS.bounded_numbers': () => twoPass(createRestoreFromJsonFn<BoundedNumbers>(), createValidateFn<BoundedNumbers>()),
};

export const rvMutate = {
  'REALWORLD.user': () => twoPass(createRestoreFromJsonFn<ParseUser>(undefined, {strategy: 'mutate'}), createValidateFn<ParseUser>()),
  'REALWORLD.order': () => twoPass(createRestoreFromJsonFn<ParseOrder>(undefined, {strategy: 'mutate'}), createValidateFn<ParseOrder>()),
  'REALWORLD.blog_post': () => twoPass(createRestoreFromJsonFn<ParseBlogPost>(undefined, {strategy: 'mutate'}), createValidateFn<ParseBlogPost>()),
  'REALWORLD.product_page': () => twoPass(createRestoreFromJsonFn<ParseProductPage>(undefined, {strategy: 'mutate'}), createValidateFn<ParseProductPage>()),
  'REALWORLD.to_be_checked': () => twoPass(createRestoreFromJsonFn<ParseToBeChecked>(undefined, {strategy: 'mutate'}), createValidateFn<ParseToBeChecked>()),
  'REALWORLD.user_with_dates': () => twoPass(createRestoreFromJsonFn<ParseUserWithDates>(undefined, {strategy: 'mutate'}), createValidateFn<ParseUserWithDates>()),
  'REALWORLD.event_payload': () => twoPass(createRestoreFromJsonFn<ParseEventPayload>(undefined, {strategy: 'mutate'}), createValidateFn<ParseEventPayload>()),
  'OBJECTS.simple': () => twoPass(createRestoreFromJsonFn<SimpleObject>(undefined, {strategy: 'mutate'}), createValidateFn<SimpleObject>()),
  'OBJECTS.extra_keys': () => twoPass(createRestoreFromJsonFn<SimpleObject>(undefined, {strategy: 'mutate'}), createValidateFn<SimpleObject>()),
  'OBJECTS.nested': () => twoPass(createRestoreFromJsonFn<NestedObject>(undefined, {strategy: 'mutate'}), createValidateFn<NestedObject>()),
  'OBJECTS.optional_fields': () => twoPass(createRestoreFromJsonFn<OptionalObject>(undefined, {strategy: 'mutate'}), createValidateFn<OptionalObject>()),
  'OBJECTS.record_numbers': () => twoPass(createRestoreFromJsonFn<Record<string, number>>(undefined, {strategy: 'mutate'}), createValidateFn<Record<string, number>>()),
  'UNIONS.primitive_union': () => twoPass(createRestoreFromJsonFn<string | number | boolean>(undefined, {strategy: 'mutate'}), createValidateFn<string | number | boolean>()),
  'UNIONS.discriminated_json': () => twoPass(createRestoreFromJsonFn<DiscriminatedJsonUnion>(undefined, {strategy: 'mutate'}), createValidateFn<DiscriminatedJsonUnion>()),
  'UNIONS.discriminated_with_date': () => twoPass(createRestoreFromJsonFn<DiscriminatedDateEvent>(undefined, {strategy: 'mutate'}), createValidateFn<DiscriminatedDateEvent>()),
  'UNIONS.nullable_object': () => twoPass(createRestoreFromJsonFn<{id: number; name: string} | null>(undefined, {strategy: 'mutate'}), createValidateFn<{id: number; name: string} | null>()),
  'WIRE_TYPES.date': () => twoPass(createRestoreFromJsonFn<Date>(undefined, {strategy: 'mutate'}), createValidateFn<Date>()),
  'WIRE_TYPES.bigint': () => twoPass(createRestoreFromJsonFn<bigint>(undefined, {strategy: 'mutate'}), createValidateFn<bigint>()),
  'WIRE_TYPES.url': () => twoPass(createRestoreFromJsonFn<URL>(undefined, {strategy: 'mutate'}), createValidateFn<URL>()),
  'WIRE_TYPES.set_strings': () => twoPass(createRestoreFromJsonFn<Set<string>>(undefined, {strategy: 'mutate'}), createValidateFn<Set<string>>()),
  'WIRE_TYPES.map_string_number': () => twoPass(createRestoreFromJsonFn<Map<string, number>>(undefined, {strategy: 'mutate'}), createValidateFn<Map<string, number>>()),
  'WIRE_TYPES.temporal_instant': () => twoPass(createRestoreFromJsonFn<Temporal.Instant>(undefined, {strategy: 'mutate'}), createValidateFn<Temporal.Instant>()),
  'FORMATS.account_signup': () => twoPass(createRestoreFromJsonFn<AccountSignup>(undefined, {strategy: 'mutate'}), createValidateFn<AccountSignup>()),
  'FORMATS.bounded_numbers': () => twoPass(createRestoreFromJsonFn<BoundedNumbers>(undefined, {strategy: 'mutate'}), createValidateFn<BoundedNumbers>()),
};
`
);

fs.writeFileSync(
  TSCONFIG_FILE,
  JSON.stringify({
    compilerOptions: {
      target: 'ESNext',
      lib: ['ESNext', 'DOM'],
      module: 'ESNext',
      moduleResolution: 'Bundler',
      strict: true,
      noEmit: true,
      skipLibCheck: true,
      allowImportingTsExtensions: true,
      paths: {
        '@mionjs/run-types': [path.join(REPO, 'packages/run-types/src/index.ts')],
        '@mionjs/run-types/formats': [path.join(REPO, 'packages/run-types/src/formats/index.ts')],
      },
    },
    include: [CASES_FILE, path.join(REPO, 'container/benchmarks/shared/**/*.ts')],
  })
);

await build({
  logLevel: 'silent',
  plugins: [runtypes({binary: path.join(REPO, 'mion-bin/mion'), cwd: TMP, tsconfig: TSCONFIG_FILE})],
  resolve: {
    alias: {
      '@mionjs/run-types/formats': path.join(REPO, 'packages/run-types/src/formats/index.ts'),
      '@mionjs/run-types': path.join(REPO, 'packages/run-types/src/index.ts'),
    },
  },
  build: {
    ssr: true,
    outDir: OUT_DIR,
    target: 'node22',
    minify: false,
    emptyOutDir: true,
    rollupOptions: {
      input: {
        cases: CASES_FILE,
        shared: path.join(REPO, 'container/benchmarks/shared/parse-cases/index.ts'),
      },
      output: {entryFileNames: '[name].mjs', format: 'esm'},
    },
  },
});

const {jsonParseClone, jsonParseMutate, rvClone, rvMutate} = await import(path.join(OUT_DIR, 'cases.mjs'));
const {iterateParseCases} = await import(path.join(OUT_DIR, 'shared.mjs'));

const sink = {last: undefined};
let loopId = 0;

function benchStrings(fn, jsonStrings, timeMs = 100) {
  const run = new Function(
    'performance',
    'sink',
    `return function bench(fn, arr, timeMs) {
      let last;
      for (let w = 0; w < 500; w++) for (let i = 0; i < arr.length; i++) last = fn(arr[i]);
      let calls = 0;
      const start = performance.now();
      while (performance.now() - start < timeMs) {
        for (let r = 0; r < 200; r++) for (let i = 0; i < arr.length; i++) last = fn(arr[i]);
        calls += 200 * arr.length;
      }
      const elapsed = performance.now() - start;
      sink.last = last;
      return calls / (Math.max(elapsed, 1e-6) / 1000);
    }; // jp-${loopId++}`
  )(performance, sink);
  return run(fn, jsonStrings, timeMs);
}

const fmt = (ops) =>
  ops >= 1e6 ? `${(ops / 1e6).toFixed(2)}M/s` : ops >= 1e3 ? `${Math.round(ops / 1e3)}k/s` : `${Math.round(ops)}/s`;

console.log('══════ JSON STRING PARSE · valid input (Blacksmith ARM64, Node ' + process.version + ') ══════');
console.log(
  'case'.padEnd(32) +
    'JSON.parse'.padStart(12) +
    'jp-clone'.padStart(12) +
    'jp-mutate'.padStart(12) +
    'rv-clone'.padStart(12) +
    'rv-mutate'.padStart(12) +
    'jpM/rvM'.padStart(10) +
    'jpC/rvC'.padStart(10)
);
console.log('-'.repeat(112));

for (const it of iterateParseCases()) {
  const strings = it.case.getSamples().valid.map((v) => JSON.stringify(v));
  const raw = benchStrings((s) => JSON.parse(s), strings, 80);
  const jpC = benchStrings(jsonParseClone[it.key](), strings, 80);
  const jpM = benchStrings(jsonParseMutate[it.key](), strings, 80);
  const rvC = benchStrings(rvClone[it.key](), strings, 80);
  const rvM = benchStrings(rvMutate[it.key](), strings, 80);
  console.log(
    it.key.padEnd(32) +
      fmt(raw).padStart(12) +
      fmt(jpC).padStart(12) +
      fmt(jpM).padStart(12) +
      fmt(rvC).padStart(12) +
      fmt(rvM).padStart(12) +
      `${(jpM / rvM).toFixed(2)}x`.padStart(10) +
      `${(jpC / rvC).toFixed(2)}x`.padStart(10)
  );
}

fs.rmSync(TMP, {recursive: true, force: true});
