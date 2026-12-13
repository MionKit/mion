import {createValidateFn} from '@mionjs/run-types';

interface Report {
  title: string;
  sections: {heading: string; body: string}[];
}

// start-depth
// Type-first: name the depth as the second type argument, and in the option if you like.
const isReport = createValidateFn<Report, 16>(undefined, {dataOnlyDepth: 16});

// Value-first: the option alone is enough.
const draft: Report = {title: 'Q3', sections: []};
const isReportB = createValidateFn(draft, {dataOnlyDepth: 16});
// end-depth

export {isReport, isReportB};
