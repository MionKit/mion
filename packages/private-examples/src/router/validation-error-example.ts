import {
  ParseError,
  RpcError,
  RunTypeError,
  ValidationError,
} from '@mionjs/core';

// Default server error (parseFailFast: true)
const parseError: ParseError = new RpcError({
  statusCode: 422,
  type: 'parse-error',
  publicMessage: "Invalid params in 'createUser', validation failed.",
});

// Full error list (parseFailFast: false on the server, or always on the mion client)
const validationError: ValidationError = new RpcError({
  statusCode: 422,
  type: 'validation-error',
  publicMessage: "Invalid params in 'createUser', validation failed.",
  errorData: {
    typeErrors: [
      {path: ['email'], expected: 'string'},
      {path: ['age'], expected: 'number'},
    ] as RunTypeError[],
  },
});

export {parseError, validationError};
