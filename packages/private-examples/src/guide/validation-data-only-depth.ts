import {createValidateFn} from '@mionjs/run-types';

interface Report {
  title: string;
  sections: {heading: string; body: string}[];
}

// start-depth
// type-first: TypeScript cannot read the depth from the option, so name it here too
const isReport = createValidateFn<Report, 16>(undefined, {dataOnlyDepth: 16}); // a mismatch is a type error

// value-first: the option alone is enough
const draft: Report = {title: 'Q3', sections: []};
const isReportB = createValidateFn(draft, {dataOnlyDepth: 16});
// end-depth

export {isReport, isReportB};
