import './setup.ts';
import '@mionjs/run-types/formats';
import {parseCloneCases, parseMutateCases, restoreValidateCloneCases, restoreValidateMutateCases} from './parseCases.ts';
import {runParseCompetitor, writeParseResult} from '../../shared/harness/parseRunner.ts';

const variants = [
  {name: 'mion (parse · clone)', slug: 'mion-parse-clone', cases: parseCloneCases},
  {name: 'mion (parse · mutate)', slug: 'mion-parse-mutate', cases: parseMutateCases},
  {name: 'mion (restore + validate · clone)', slug: 'mion-restore-validate-clone', cases: restoreValidateCloneCases},
  {name: 'mion (restore + validate · mutate)', slug: 'mion-restore-validate-mutate', cases: restoreValidateMutateCases},
];

let errored = 0;
for (const variant of variants) {
  const result = runParseCompetitor(variant);
  writeParseResult(result);
  errored += result.summary.errored;
}
process.exit(errored ? 1 : 0);
