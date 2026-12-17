---
name: implement-feature
description: Run a feature umbrella to done: children write each part's full-plan todo, then build parts in order.
---

# implement-feature

Use [the tool mapping](../TOOLS.md) for assistant-specific calls and fallbacks.

You supervise one `feature` ([sizes.md](../create-todo/sizes.md#feature)): `docs/todos/feature-<slug>/feature.md`.
Children plan and build every part, one todo and one PR each. You plan no part and write no product code.
Child sessions, checks, plan approval, PR checks and merges belong to the orchestrate skills: reference them, never
copy them. This skill adds only what a feature needs: planning the parts, checking them as a set, their order.
Done = every part merged and `feature.md` in `docs/done/feature-<slug>/`.

## 1. Pick + read

- User named one, or pick (question tool) among `docs/todos/feature-*/` and flat todos with `size: feature`.
- Flat one → the docs PR (step 2) first moves it to `docs/todos/feature-<slug>/feature.md` and writes its
  `## Parts` from its plan, one line per part.
- Read the umbrella whole and every part todo that exists. Summarize back: parts, order, status, blockers.
- One question call: how parts build (children via [claude-orchestrate](../claude-orchestrate/) or
  [gemini-orchestrate](../gemini-orchestrate/), the default; or here, one part at a time), model and effort.

## 2. Part todos: children plan, you check the set

- Each `## Parts` line with no todo file → one fresh planning child (independent agent with write tools), one part
  each, all in parallel. Never two parts in one child, never a part planned by you.
- Child prompt:
  - the umbrella path, its own part line, one line each for the parts before and after (to plan the seams);
  - write the todo with [create-todo](../create-todo/) ([investigate.md](../create-todo/investigate.md),
    [write.md](../create-todo/write.md), [how-to-write.md](../create-todo/how-to-write.md)) as `spec: full-plan`,
    `part-<n>-<topic>.md` in the feature folder;
  - size it on its own: `complex` at most. Bigger → report the split, write nothing;
  - write ideas, not code: the model, every blocker with its solution, the final design. No paths, line numbers,
    private names or edit lists: the build child maps the design to code against `main` as it is then;
  - write every proof it gathered as a fact with how to re-check it (a count, a tiny wrong-output example), and
    each rejected option with why. The build session starts cold: what is not in the todo is lost;
  - edit no other file; return the path, the size and any question only the owner can answer.
- Check the set, not the code:
  - every umbrella line has exactly one todo, and the todos cover all the umbrella promises;
  - no two parts do the same work; a part's preconditions name only earlier parts;
  - `Out of scope` hands work to a later part by number, never to "later".
- Gap or overlap → send it back to the child that owns the part. A reported split → split the umbrella line
  (4 → 4a, 4b), one new child per piece.
- Owner questions from all children → one question call, each with a recommendation. Pass answers back.
- A follow-up todo the owner asks for while planning (outside the feature) → a flat todo, listed under the
  umbrella's `## Follow-ups` with the part it waits for. Its slot in the build order: after that part and after any
  later part that edits the same files. Step 3 builds it in that slot, like a part.
- Update `## Parts`: size, status, file per line. Present the table (part, size, waits for, file) for approval.
- Approved → one docs PR with the umbrella and the part todos only, CI green, merged into `main`.

## 3. Build in order

- Umbrella order, one part at a time. Two parts at once only when the umbrella says they are independent and
  they touch different files.
- Hand the part todos to the orchestrate skill picked in step 1, from its set-up step on: they are its picked
  todos, the umbrella fixes its order (its own questions and order table are already answered here).
  Its children run [implement-todo](../implement-todo/) on one part todo each; plan-review gets the umbrella too.
- No session tools → run implement-todo yourself, part by part, each PR merged before the next starts.
- A part's PR moves its todo to `docs/done/feature-<slug>/` and ticks its line `done (#PR)`.
  The last part's PR also moves `feature.md` there.
- Each build child checks its part todo against `main` before planning
  ([part-check.md](../implement-todo/part-check.md)), in its own session, so the check and the build share one
  context. Same scope → its PR's first commit updates the todo.
- The check stops on a change of scope, size, part order or an owner decision → a planning child rewrites that
  todo (as in step 2), in a docs PR merged first: children clone `main`. Questions go to the owner as in step 2.
- A `blocked` part → stop there and report what it waits on. Never build past it.

## Stop

All parts merged → the orchestrate skill's Stop report, per part, plus the planning phase: children, splits,
gaps sent back, owner questions.

## Never

- Plan or build a part in this session, except the no-session-tools build above.
- Hand `feature.md` to implement-todo, or build the umbrella itself.
- Start a build before the docs PR with every part todo is merged.
- Change the part order, or build past a blocked part.
