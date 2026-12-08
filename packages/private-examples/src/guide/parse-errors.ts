import {
  createGetValidationErrorsFn,
  createJsonParseFn,
  createRestoreFromJsonFn,
  isParseValidationError,
} from '@mionjs/run-types';

type User = {id: number; email: string};

// start-parse-errors
const parseUser = createJsonParseFn<User>();
const restoreUser = createRestoreFromJsonFn<User>();
const userErrors = createGetValidationErrorsFn<User>();

function readUser(json: string): User | null {
  try {
    return parseUser(json);
  } catch (err) {
    // collect per-field errors only when validation fails
    if (isParseValidationError(err)) {
      const details = userErrors(restoreUser(JSON.parse(json)));
      console.error(details);
      return null;
    }
    throw err;
  }
}
// end-parse-errors

export {readUser};
