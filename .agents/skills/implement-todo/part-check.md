# Part todo check: before step 3

Only for a part todo (`docs/todos/feature-<slug>/part-*.md`). It was planned before earlier parts merged, so
`main` may have moved under it. Check it, write what you found, never guess.

## Checks, in order

1. **Commits since the plan.** `git log --oneline <todo's last commit>..origin/main -- <the areas it covers>`
   (`git log -1 --format=%h -- <todo>` gives the commit). List each one that touches those areas.
2. **Every assumption.** Each behavior, piece and public name the todo relies on: still works that way on `main`?
   - Changed → write how it works now and what that changes in the design.
   - An older todo citing `file:line` → open each; moved or renamed → write what it is now.
3. **Earlier parts.** Read each merged part todo in `docs/done/feature-<slug>/`:
   - work its `Out of scope` hands to this part by number → in this plan;
   - work this todo plans that an earlier part already did → dropped, with the PR number.
4. **Owner decisions.** Re-read the umbrella's `### Owner decisions`. A step that contradicts one follows the
   decision.
5. **Proof.** Re-check each fact the todo states: counts, wrong-output examples, lists of cases.
   Each one matches `main`, or gets the new value.

## Result

- Write a `Todo check` section in the step 6 plan: each finding and what it changes. None → "no change", with
  the commit range checked.
- Same scope, size and decisions → after approval, the PR's first commit updates the todo file:
  `docs(todos): check part <n> against main`.
- A finding changes the scope, the size, the part order or an owner decision → stop. Report it to the supervisor
  (the implement-feature session) or the user. Build nothing.
