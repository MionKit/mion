import {parseCases} from './parseCases.ts';
import {runParseCompetitor, writeParseResult} from '../../shared/harness/parseRunner.ts';

const result = runParseCompetitor({name: 'typia', slug: 'typia', cases: parseCases});
writeParseResult(result);
process.exit(result.summary.errored ? 1 : 0);
