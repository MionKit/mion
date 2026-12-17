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
| `feature`    | Needs several PRs in order. An umbrella, never built itself: each part is its own todo.       |

## Pick the size

- Judge the work, not the doc: a short guidelines todo can be `complex`.
- Between two sizes → the larger one.
- Breaking change, new abstraction / layer / intermediate model, new flag or diagnostic level → at least `complex`.

## must-split

- Pieces independent of each other → one todo per piece, each sized on its own. No `must-split` todo is ever
  written to disk: only its pieces, as `<slug>-<n>-<topic>.md` (one shared prefix, numbered from 1). The numbers
  group them, they set no order: each piece merges on its own.
- Pieces that must land in order → it is a `feature`.

## feature

A todo is the self-contained document of ONE PR. A `feature` needs several, so it is an umbrella, never built itself.

- A feature lives in its own folder, `docs/todos/feature-<slug>/`. The umbrella is `feature.md`: intent, order
  and `## Parts`, one line per part (intent, size `complex` at most, status `open` / `in progress` /
  `done (#PR)`, then the part's file once it exists). Never a part's detailed plan: that lives in the part's todo.
- Filing a feature writes `feature.md` only. Work on it = [implement-feature](../implement-feature/): children
  write the part todos, one per part, each planned on its own (`part-<n>-<topic>.md` in the same folder,
  `spec: full-plan`, sized on its own), then build them in order. implement-todo never takes a `feature`.
- A part's todo moves to `docs/done/feature-<slug>/` with its PR, which ticks the umbrella's line.
  `feature.md` moves there with the last part.

## final-size

On the move to `docs/done/`, add `final-size:` under `size:` and one line under `## Size`: what made it differ, or
"as sized". Initial vs final sizes show where sizing goes wrong.
