import {parseCases} from './parseCases.ts';
import {runParseCompetitor, writeParseResult} from '../../shared/harness/parseRunner.ts';

const result = runParseCompetitor({name: 'typebox', slug: 'typebox', cases: parseCases});
writeParseResult(result);
process.exit(result.summary.errored ? 1 : 0);
