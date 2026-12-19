# Step 4 - Investigate to the matching depth

Depth is the difference between the two paths. Match what the user chose.

## Guidelines: superficial, just enough to be correct

Goal: an accurate, actionable direction, not a solution. Verify the premise so the todo is not built on a false one:

- Problem is real (or feature makes sense).
- The parts you will describe exist and work the way you say (a couple of quick greps).
- Nothing obvious makes the idea a dead end.
- User-visible → name the docs page + existing section (which) or new, via *Where a change goes* list in
  [container/website/AGENTS.md](../../../container/website/AGENTS.md). A grep of the content tree, not design work.

Then stop. Never design the solution, enumerate edge cases, or write a test plan:
the implementer re-derives current state anyway, so over-investigating wastes the work twice.

## Full plan: deep, with an independent planning agent

Do the thinking now, so `implement-todo` only maps the design to code. Read as much code as it takes,
then write what you learned as ideas ([write.md](write.md)) rather than pointers or edit lists.

- **Understand today**: enough to explain the involved model in plain words: the pieces, their jobs, the flow.
- **Hunt blockers**, each confirmed in code, tests or history rather than guessed: other callers that rely on today's
  behavior, wire / API / generated output changes, breaking changes, size or speed budgets, rules in agent docs
  that conflict, order with other open work, known upstream bugs, earlier fixes in `docs/done/` that did not hold.
  Each one gets a solution and the options rejected. One only the owner can settle → ask, with a recommendation.
- **Design the end state**: the pieces, what each owns, what is reused, what is new and why. Weigh alternatives,
  keep the rejected ones with why. Order the stages so each one leaves the tree working.
- **Source code read or written** by the design → the AST, never a regex or text search
  ([code-style.md](../../docs/code-style.md)).
- **Tests**: the behaviors to pin, the layer, both `getRunTypeId` shapes if the marker API is involved
  ([AGENTS.md](../../../AGENTS.md)).
- **Docs** impact. Feature → fuzzing candidate? Cheap oracle: round-trip, determinism, or compare-to-a-trusted-source.
- Draw **Out of scope** explicitly + a concrete **Done when**.
- Large surface → spawn an independent research or planning agent (tool mapping). Brief it with
  [write.md](write.md): it reports ideas and blockers, not file lists.
