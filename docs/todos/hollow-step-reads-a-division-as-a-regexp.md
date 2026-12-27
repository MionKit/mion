---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# The build step that empties pure functions takes a division for a regular expression

## Size

`small`: one function in one build script, with a test file next to it.

## Intent

A post-build step replaces the body of each built-in pure function with `null`, about 11 KB less in every bundle. It
finds the end of each function with a small reader of JavaScript. A division after a name that ends in `n` or `f` breaks
that reader, and the build stops.

## Context

Reproduced on `main`, 2026-12-27, by giving the step a function that returns `(shown / unit) + ")"`:

```
unbalanced registerPureFnFactory( at offset 0
```

`(shown) / unit` works.

- A `/` starts a regular expression after an operator or a word such as `return`, and is a division after a value. The
  step looks at one character only. It lists `n` for `return` and `f` for `typeof`, so any name ending in them counts too.
- It stops loudly when the count of parentheses is off. When the text after `/` happens to be balanced, it can also
  read too far without a message.
- Met while building the date formats. The workaround there was to write the expression another way.

## Direction

Keep the last whole word, not the last character. A `/` after `return`, `typeof`, `case`, `in`, `of`, `delete`, `void`,
`throw`, `new`, `do`, `else`, `instanceof`, `yield` or `await` starts a regular expression. After any other word it is a
division.

Another option is to use a real JavaScript parser already in the repository. Take it if one is a dependency of the build
scripts today, and do not add one for this.

## Limits

A `/` after `)` or `}` stays a guess, as in every reader without a full parser.

## Docs

Docs: none, because the step is internal.

## Done when

- Tests cover a division after names ending in `n` and `f`, and a regular expression after `return` and `typeof`.
- The built files are the same as before, byte for byte.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
