---
type: fix
spec: guidelines
status: ready
created: 2026-12-10
---

# Antigravity `pr-reviewer` subagent loses shell tools when `enable_write_tools: false`

## Intent

`.agents/skills/TOOLS.md:35` instructs Antigravity sessions to define `pr-reviewer` with `enable_write_tools: false`. On Antigravity devbox hosts, `enable_write_tools: false` also strips `run_command` (the tool schema gates both file edits and command execution behind `enable_write_tools`), leaving `pr-reviewer` unable to run `.agents/skills/review-pr/scope.sh`, `git diff`, or `rg`.

Update `.agents/skills/TOOLS.md` so Antigravity `pr-reviewer` runs with `enable_write_tools: true` while keeping strict read-only prompt rules (and without claiming host-enforced read-only sandboxing, matching the Codex instruction-only fallback wording on lines 33-34).

## Direction

- `.agents/skills/TOOLS.md:35-37`: update the Antigravity bullet to note that `enable_write_tools: true` is required for `pr-reviewer` to run read-only shell commands (`git`, `rg`, `scope.sh`), keep the read-only rules from `.claude/agents/pr-reviewer.md`, and do not claim host-enforced read-only sandboxing.
- Verify no other skill file under `.agents/skills/` repeats `enable_write_tools: false` for `pr-reviewer`.

## Docs

- No website pages affected (internal assistant tool mapping only).

## Done when

- `.agents/skills/TOOLS.md` accurately describes how to define `pr-reviewer` on Antigravity without blocking shell-based diff/scope/grep checks.
- `pnpm run check-format` and `devtools-core` `repo-contracts.test.ts` pass.
