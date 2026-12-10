// The columns every generated benchmark dataset may carry, by dataset slug: ONE list
// the benchmark driver runs (bench.mjs competitorList), the generators refuse to
// emit anything outside of (gen-docs.mjs), and the post-build gate demands in full
// (check-static.mjs). It exists because the generator used to take every
// results/*.json it found: a result file left behind by an older run (a renamed
// competitor, a typecost form) became an extra, empty column on the validation
// pages, twice for a library measured in two files.

/** Container-backed competitors under competitors/, in column order. */
export const COMPETITORS = ['mion', 'zod', 'typebox', 'ajv', 'typia'];

/** Valid `--only` targets for `bench.mjs` and `lanes.mjs`. */
export const BENCH_TARGETS = [...COMPETITORS, 'mion-scriptc'];

export const VALIDATION_COLUMNS = [...COMPETITORS];

export const TYPED_VALIDATION_COLUMNS = [
  'mion (scriptc, typedInput)',
  'mion (scriptc, unknown)',
  'mion (node, typedInput)',
  'mion (node, unknown)',
];

export const PARSE_COLUMNS = [
  'mion (scriptc · parse · clone)',
  'mion (parse · clone)',
  'mion (parse · mutate)',
  'mion (restore + validate · clone)',
  'mion (restore + validate · mutate)',
  'typia',
  'typebox',
  'ajv',
  'zod',
];

export const SCRIPTC_COLUMNS = ['mion (scriptc)', 'mion (node)'];

export const NODE_SERIALIZATION_COLUMNS = ['clone', 'mutate', 'compact', 'native JSON'];

/** The columns of each dataset (index.json `competitors`), in order. */
export const BENCH_COLUMNS = {
  validation: VALIDATION_COLUMNS,
  'validation-formats': VALIDATION_COLUMNS,
  'typed-validation': TYPED_VALIDATION_COLUMNS,
  alignment: COMPETITORS,
  parse: PARSE_COLUMNS,
  'scriptc-parse': SCRIPTC_COLUMNS,
  'scriptc-serialization': SCRIPTC_COLUMNS,
  // authoring forms, not libraries (gen-docs TYPECOST_FORMS labels)
  typecost: ['mion (type)', 'mion (builder)', 'typia', 'typebox', 'zod'],
  // build stages, not libraries (gen-docs compiletime TIERS labels)
  compiletime: ['tsgo compile', 'full runtypes', 'typecheck+full runtypes', 'transform cost'],
  // round-trips, not libraries (gen-serialization ROUNDTRIPS + scriptc clone merge)
  serialization: ['scriptc (clone)', ...NODE_SERIALIZATION_COLUMNS],
};

/** What is wrong with `columns` for `bench`: names outside the list, a name listed
 *  twice, and (when `requireAll`) names from the list that are absent. Empty when
 *  the columns are exactly a subset (or, with requireAll, exactly the list). */
export function columnProblems(bench, columns, {requireAll = false} = {}) {
  const expected = BENCH_COLUMNS[bench];
  if (!expected) return [`no column list for dataset '${bench}' (add it to scripts/website/bench-data/columns.mjs)`];
  const problems = [];
  const seen = new Set();
  for (const column of columns) {
    if (!expected.includes(column)) problems.push(`unknown column '${column}' (allowed: ${expected.join(', ')})`);
    if (seen.has(column)) problems.push(`column '${column}' listed twice`);
    seen.add(column);
  }
  if (requireAll) for (const column of expected) if (!seen.has(column)) problems.push(`missing column '${column}'`);
  return problems;
}
