# Generated output comparison

When and how to compare what the base and head generator write. Read before running it or pasting its result.

- `pnpm miondevx core output-compare` ([output-compare.mjs](../../scripts/core/output-compare.mjs)): same inputs
  (the working tree), two generators: `mion` built from the merge-base with `origin/main` (`--base <ref>`) vs
  `mion-bin/mion`. Compares every generated module, rewritten file, log and exit code, byte for byte.
- The base links this checkout's tsgolint tree, patches applied: a base with another tsgolint pin or other
  `ts-go-runtypes/patches` is refused. A PR that changes either passes `--base` its own first commit that has them.
- Corpus: run-types in every emit mode, `scriptc` and the option variants, rpc-router, rpc-client, the Go fixtures.
  `--list` prints it. Inline TypeScript inside Go tests is not covered.
- A warm pass re-runs run-types `code` + `ts` and rpc-client `ts` on the disk cache the head run filled: warm must
  equal cold. Every run sets `MION_CACHE_DIR`, which forces the disk cache on, same on both sides.
- Verdict: `SAME: N runs` (exit 0), `SAME (partial …)` for a narrowed run, `DIFFERENT` (exit 1) with the first
  changed bytes per file and `node_modules/.cache/mion-compare/report.diff`, or `TOOL ERROR` (exit 2: build failure,
  killed run, a run under its file-count floor, lock held).
- Every run also parses the head's generated `.ts`: a parameter is named `_x` exactly when nothing in its function reads
  it. A wrong one is `WRONG` (exit 1), also when the bytes are the same.
- Edit loop: `--quick` (run-types `code` + `ts`). A PR that must keep output byte for byte the same runs the full
  comparison after its final rebase and pastes the summary in the PR description. A partial run does not count.
- One run per checkout (a lock). Full run: about 5 to 6 minutes on 4 cores, heavy runs need about 7 GB each;
  `--jobs` lowers it. First base build: about 3 minutes, cached by base after.
