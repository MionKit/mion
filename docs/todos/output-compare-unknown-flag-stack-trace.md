---
type: fix
spec: guidelines
size: trivial
status: ready
created: 2026-12-21
---

# output-compare prints a stack trace on an unknown flag

## Context

`pnpm miondevx core output-compare --help` (any flag it does not know, a typo included) prints this and exits 2:

```
output-compare: TOOL ERROR: TypeError [ERR_PARSE_ARGS_UNKNOWN_OPTION]: Unknown option '--help'
    at checkOptionUsage (node:internal/util/parse_args/parse_args:102:13)
    ...
    at main (file:///.../scripts/core/output-compare.mjs:233:20)
```

- `main()` in `scripts/core/output-compare.mjs` calls `parseArgs` from `node:util` (strict mode), which throws a
  plain `TypeError` on an unknown option.
- The top-level catch prints `err.message` only for a `CliError` (the file's `ToolError` extends it). Anything else
  is treated as a tool bug and printed with its full stack, under "TOOL ERROR".
- So a user typo reads like a crash of the tool.
- Exit 2 is right: exit 1 means "outputs differ", and a usage mistake must not look like that.

Found while running the comparison for the generated-code part 3g. Unrelated to that work.

## Intent

An unknown flag fails with one short line naming the bad flag and the flags the command takes, no stack trace,
still exit 2. Keep the stack trace for real tool bugs.

## Direction

- Turn `parseArgs`'s unknown-option error into the file's own usage error (a `ToolError` or a plain `CliError`),
  so the existing catch prints only its message.
- Check whether other `miondevx` commands share the same pattern while there, and fix them the same way.
- A test over the command's argument handling that an unknown flag gives the one-line error and exit 2.
