// Drift guard between docs/json-schema-2020-12-javascript.md and jsonSchemaDialectSpec.test.ts.

import {describe, expect, it} from 'vitest';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const SPEC = path.resolve(HERE, '../../../../docs/json-schema-2020-12-javascript.md');
const SUITE = path.resolve(HERE, 'jsonSchemaDialectSpec.test.ts');

describe('json-schema-2020-12-javascript — spec drift guard', () => {
  it('covers every rule the spec declares', () => {
    const spec = fs.readFileSync(SPEC, 'utf8');
    const declared = new Set(Array.from(spec.matchAll(/`((?:CORE|JS|RT|TS)-[A-Z0-9-]+)`/g), (m) => m[1]!));

    const suite = fs.readFileSync(SUITE, 'utf8');
    const covered = new Set(Array.from(suite.matchAll(/rule\(\s*'((?:CORE|JS|RT|TS)-[A-Z0-9-]+)'/g), (m) => m[1]!));

    const untested = [...declared].filter((id) => !covered.has(id)).sort();
    expect(
      untested,
      `the spec declares rules with no case in jsonSchemaDialectSpec.test.ts:\n  ${untested.join('\n  ')}\n` +
        'Add a case, or remove the rule from the spec. A rule that is not tested does not exist.'
    ).toEqual([]);

    const invented = [...covered].filter((id) => !declared.has(id)).sort();
    expect(invented, `jsonSchemaDialectSpec.test.ts tests rules the spec does not declare:\n  ${invented.join('\n  ')}`).toEqual(
      []
    );

    expect(declared.size).toBeGreaterThan(20);
  });
});
