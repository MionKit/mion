import {createJsonParseFn, createParseFn} from '@mionjs/run-types';

type Event = {id: number; at: Date};

// start-parse-options
// reject undeclared properties
const parseStrict = createJsonParseFn<Event>(undefined, {checkUnknowns: true});

// convert in place and keep undeclared properties
const parseInPlace = createParseFn<Event>(undefined, {strategy: 'mutate'});

// read compact encoder arrays
const parseCompact = createJsonParseFn<Event>(undefined, {strategy: 'compact'});
// end-parse-options

export {parseStrict, parseInPlace, parseCompact};
