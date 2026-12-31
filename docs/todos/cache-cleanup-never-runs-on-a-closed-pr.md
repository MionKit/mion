---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-27
---

# The CI cache cleanup never runs when a pull request closes

## Size

`small`: one workflow file. Finding the cause is most of the work.

## Intent

The `cache cleanup` workflow deletes the CI caches of a pull request when it closes, so the 10 GB the repository may use
hold only caches a later run can read. It has never done that.

## Context

Counted on 2026-12-27:

| trigger                                       | runs | result                |
| --------------------------------------------- | ---- | --------------------- |
| a pull request closes (`pull_request_target`) | 99   | all `startup_failure` |
| the weekly schedule                           | 1    | success               |

- `startup_failure` means GitHub refused to start the run: no job, no log. The failure shows on no pull request, so nobody
  saw it.
- The same file starts on the schedule, so its syntax is fine. What differs is the trigger. It is the only workflow here
  that uses `pull_request_target`.
- Counted again on 2026-12-30: 197 of 197 runs on closed pull requests are `startup_failure`.
- The cause is not known. First things to check, in the repository or organization settings, which need the owner:
  whether Actions rules refuse `pull_request_target`, and whether they refuse `actions: write` for it.
- The effect: caches of closed pull requests stay until GitHub removes them for age or space, and newer useful caches can
  be pushed out first. The weekly run trims only the caches of `main`.
- No prior discussion.

## Direction

1. Open one failed run on GitHub: the page shows the reason, which the API does not give.
2. A setting is the cause → the owner changes it, or the workflow stops using that trigger.
3. Without the trigger: let the weekly run (or a daily one) also delete the caches of every closed pull request. Simple,
   needs no special trigger, and a day of delay costs little. **Recommended when step 1 shows a refusal by policy.**

`pull_request_target` has write access and is a known risk when it runs code from the pull request. This workflow runs
only code from `main`. Keep that.

## Limits

GitHub's own limits stay: 10 GB per repository, a cache not read for 7 days is removed.

## Docs

Docs: none, because the workflow is internal.

## Done when

- After a pull request closes (or after the next daily run), a list of the caches shows none for it.
- No run of this workflow ends in `startup_failure`.
- The simplify-docs pass ran on every touched page and the simplify-comments pass on every touched source file, each
  committed on its own.
