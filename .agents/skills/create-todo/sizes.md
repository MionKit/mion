# Todo sizes

One word in the header (`size:`), one line in the body saying why. Set by create-todo, re-checked by the
implementer's plan and the plan review, written again as `final-size:` when the todo moves to `docs/done/`.

| Size         | Meaning                                                                                       |
| ------------ | --------------------------------------------------------------------------------------------- |
| `trivial`    | Config, test-only or one-line fix. No design.                                                 |
| `small`      | One concern, one area, follows an existing pattern. Nothing new beyond tests.                 |
| `medium`     | One PR, several files in one area. May add a helper, no new abstraction.                      |
| `complex`    | One PR that crosses areas (Go + TS, generator + runtime) or adds an abstraction, layer, flag, |
|              | diagnostic or breaking change. Each of those is a decision the owner sees in the plan.        |
| `must-split` | Holds pieces that can merge on their own. Never built as is: split first (below).             |
| `feature`    | Needs several PRs in order, with progress tracked. Built part by part (below).                |

## Pick the size

- Judge the work, not the doc: a short guidelines todo can be `complex`.
- Between two sizes → the larger one.
- Breaking change, new abstraction / layer / intermediate model, new flag or diagnostic level → at least `complex`.

## must-split

- Pieces independent of each other → one todo per piece, each sized on its own. No `must-split` todo is filed.
- Pieces that must land in order → it is a `feature`.

## feature

- One todo doc. `## Parts` lists every part in order: one line of intent, its size (`complex` at most) and a status
  (`open`, `in progress`, `done (#PR)`).
- Each part is its own PR, planned by its own agent when its turn comes. The plan covers that part only.
- A part's PR ticks its status. The doc moves to `docs/done/` with the last part.

## final-size

On the move to `docs/done/`, add `final-size:` under `size:` and one line under `## Size`: what made it differ, or
"as sized". Initial vs final sizes show where sizing goes wrong.
