---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-24
---

# One HTTP 503 while downloading the uWebSockets.js binary turns a whole CI job red

## Size

`small`: one download function and its test.

## Intent

A short hiccup of GitHub's file server must not fail a job that has nothing to do with it.

## Context

No prior discussion. Seen on 2026-12-24 in the job `scriptc suites (1)`, while its three sibling jobs passed the same step:

```
Error: Download of https://raw.githubusercontent.com/uNetworking/uWebSockets.js/v20.69.0/uws_linux_x64_147.node failed with HTTP 503.
* core build: uWebSockets.js binary fetch failed.
```

- The build downloads the binary when it is not in the cache, tries once, and stops the build on any answer that is not OK.
- The file is checked against a pinned hash, so trying again cannot let a wrong file in.

## Direction

Try a few times with a short, growing wait when the server answers 5xx or 429, or when the connection breaks. A 404 stays
an error at once: the tag or the file name is wrong. The last error keeps today's text, with the number of tries.

## Limits

A real outage longer than the waits still fails.

## Docs

None: nothing a user sees changes.

Before opening the PR, run the simplify-docs pass (the `docs-simplifier` subagent) over every page and example
this change touched, review its report against the code, and commit it as its own commit.

## Done when

- A test with a local server that answers 503 and then the file passes, and one that answers 404 fails after one request.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
