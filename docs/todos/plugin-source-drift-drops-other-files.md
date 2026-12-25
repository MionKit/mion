---
type: fix
spec: full-plan
size: complex
status: ready
created: 2026-12-25
---

# A drifted source drops every other file from the build

## Size

`complex`: it crosses the Go resolver and the build plugin, and adds one field to the request they share.

## Problem

Another build plugin may edit a file before the mion plugin sees it. The text then differs from the copy the
resolver read from disk: the file has **drifted**. The mion plugin notices, uploads the new text and asks again.

That upload replaces the resolver's whole program with the one uploaded file. The drifted file is rewritten fine,
then the build stops on the next file that has a marker call.

Failing repro. `tsconfig.json` includes `src`, and an earlier plugin adds a comment line to `account.ts`:

```ts
// src/models.ts
export interface Account {id: number; label: string}
export interface Invoice {id: number; total: number}
// src/account.ts
export const a = getRunTypeId<Account>();
// src/invoice.ts
const invoice: Invoice = {id: 1, total: 2};
export const b = getRunTypeId(invoice);
```

```text
src/account.ts -> rewritten
src/invoice.ts -> THROW transform [src/invoice.ts]: source file not in program: <root>/src/invoice.ts
```

Expected: both files are rewritten.

Users with any earlier plugin that edits TypeScript hit this. The docs only ask them to put mion first.

## Context

No prior discussion. The bug was found while working on something else, then reproduced on `main`.

- The resolver starts from the tsconfig: its program is every file the config includes.
- `setSources` REPLACES the in-memory files and builds a new program from exactly those. The lint worker and the
  inline tests rely on that: a lint request must not load the whole project.
- An edit during a dev session has the same need. The plugin solves it by reading every source file under the
  project folder into memory once and sending all of them on each edit.
- That workaround does not follow the tsconfig. In the repro, a `test/` file outside `include` joined the program on
  the first edit, and its run type and pure function were written to the generated folder.
- It also outlives the build. In watch mode each rebuild starts a new resolver from disk, but the plugin keeps the
  old texts and sends them again on the next upload.

## Blockers

- **Reusing the edit workaround for drift would leak files.** A production build with one drifted file would then
  generate for tests, and a published package would ship their pure functions. Solution: the resolver, which knows
  the tsconfig, keeps the project itself. Rejected: sending the whole folder on drift.
- **The resolver may be stopped when idle and started again from disk.** Uploaded texts are lost then. Solution: the
  plugin keeps only the texts it has uploaded and sends all of them each time, so an upload never depends on
  resolver state. Rejected: the resolver adding each upload to its current program.
- **A Vue script exists only in memory.** It must stay in the program after a later upload. The same solution covers it.
- **Deleted files.** The tsconfig's file list is read once, so it can name a file deleted since. Such a file must be
  skipped, not fail the upload.

## Design

End state: `setSources` takes an optional `keepProject` flag.

- Flag off (default): as today, the program is exactly the uploaded files.
- Flag on: the program is the tsconfig's files plus the uploaded ones. An uploaded text wins over the disk.
- The build plugin always sets it, for drift and for edits. It keeps one map of uploaded texts, emptied each time a
  new resolver starts. The folder walk goes away.

The drift check also moves ahead of what depends on the text. Today the plugin first reports errors from the old text
and stops when the old text has no marker call. So an error the earlier plugin fixed still fails the build, and a
marker call it added is never rewritten. After the change both decisions use the text the bundler handed over.

Stages: 1. the resolver supports the flag. 2. drift and edits use it, the walk is removed. 3. the drift check moves
first.

## Tests

- Plugin, both `getRunTypeId` shapes, paired: with one file drifted, every other marker file is still rewritten, the
  generated modules stay, and both shapes give the same id.
- Two files drifted at the same time both keep their text.
- After a drift and after an edit, a file outside the tsconfig's `include` generates nothing.
- A new build after a drift reads fresh text from disk.
- A marker call added by the earlier plugin is rewritten. An error it fixed does not fail the build.
- Go: the flag keeps the tsconfig's files, an uploaded text wins, a deleted file is skipped, and without the flag the
  program is still only the uploaded files.

## Docs

None, because the documented advice (put mion first) stays right and no option changes. The agent notes for the Next
adapter describe the old workaround and need updating.

## Fuzzing

Not a candidate: a fix to which files a program holds, with a fixed set of cases.

## Out of scope

- `transformMode: 'go'`: it rewrites the resolver's copy and warns on drift, as designed.
- Making the rebuild itself faster.

## Limits

- Each drifted file rebuilds the program, so many drifted files make a slower build. The warning already says to put
  mion first.
- An edited file outside the tsconfig's `include` still joins the program, because a new file is not in the list yet.

## Done when

- The repro passes, and every test above is in place and green.
- `behaviour-compare` reports SAME.
- No code or agent note describes the folder walk.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
