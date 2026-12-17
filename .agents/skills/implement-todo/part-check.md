# Part todo check: before step 3

Only for a part todo (`docs/todos/feature-<slug>/part-*.md`). It was planned before earlier parts merged, so
`main` may have moved under it. Check it, write what you found, never guess.

## Checks, in order

1. **Commits since the plan.** `git log --oneline <todo's last commit>..origin/main -- <every path it names>`
   (`git log -1 --format=%h -- <todo>` gives the commit). List each one that touches a named file.
2. **Every pointer.** Each `file:line` and each function, type or test the todo names: open it on `main`.
   - Moved → write the new line.
   - Renamed or gone → write what replaced it, with its `file:line`.
3. **Earlier parts.** Read each merged part todo in `docs/done/feature-<slug>/`:
   - work its `Out of scope` hands to this part by number → in this plan;
   - work this todo plans that an earlier part already did → dropped, with the PR number.
4. **Owner decisions.** Re-read the umbrella's `### Owner decisions`. A step that contradicts one follows the
   decision.
5. **Proof.** Re-run what the todo measured: repro tests, call-site counts, the kind list per `default`.
   Each number matches `main`, or gets the new number.

## Result

- Write a `Todo check` section in the step 6 plan: each finding and what it changes. None → "no change", with
  the commit range checked.
- Same scope, size and decisions → after approval, the PR's first commit updates the todo file:
  `docs(todos): check part <n> against main`.
- A finding changes the scope, the size, the part order or an owner decision → stop. Report it to the supervisor
  (the implement-feature session) or the user. Build nothing.
