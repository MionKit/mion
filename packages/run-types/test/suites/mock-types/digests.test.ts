import {describe, expect, it} from 'vitest';
import {mockDigest} from '../../util/mockCaseNativeAsserts.ts';
import {MOCK_DIGESTS} from '../../util/mockDigests.ts';
import {MOCK_TYPE_CASES} from './index.ts';

// Only the groups with a native suite.
describe('mocks: a seed gives the value it always gave', () => {
  it('the digests a native build is checked against', async () => {
    const lines: string[] = [];
    for (const group of Object.keys(MOCK_DIGESTS)) {
      lines.push(`  ${group}: {`);
      for (const [name, testCase] of Object.entries(MOCK_TYPE_CASES[group]!)) {
        const [ofType, ofValue] = [testCase.static(), testCase.value()].map((shape) => mockDigest(testCase, shape));
        lines.push(`    ${name}: '${ofType}',`);
        // A type read from a value can lose its `undefined`, which makes it another type.
        if (ofValue !== ofType) lines.push(`    ${name}_value: '${ofValue}',`);
      }
      lines.push('  },');
    }
    const header =
      '// Written by digests.test.ts with `vitest -u`, never by hand.\n\nexport const MOCK_DIGESTS: Record<string, Record<string, string>> = {\n';
    await expect(`${header}${lines.join('\n')}\n};\n`).toMatchFileSnapshot('../../util/mockDigests.ts');
  });
});
