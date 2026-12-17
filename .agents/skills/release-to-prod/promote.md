# Promote to prod

Phase 2 + Phase 3: frozen release PR into `prod`, gate green, merge or hand over, then publish.

## Phase 2: release PR

`release/vX.Y.Z` → `prod`. Bump on `main` → cut a frozen release branch at that commit, open the PR from it:

Before the cut, check the homepage numbers at `origin/main` (the gate fails on either):

```bash
pnpm miondevx website test-counts --check
pnpm miondevx website client-size --check    # needs: pnpm --filter @mionjs/core --filter @mionjs/client run build
```

Stale → refresh PR into `main` first (`website test-counts` / `website client-size`, commit), then cut:

```bash
git fetch origin main
git branch release/vX.Y.Z origin/main        # cut at the bump commit (main's tip)
git push -u origin release/vX.Y.Z
gh pr create --base prod --head release/vX.Y.Z --title "release: vX.Y.Z" --body-file <body>
```

- Head = `release/vX.Y.Z`, **not `main`**: frozen snapshot, release scope fixed at the cut point.
- Nothing merged to `main` afterward joins unless you re-cut the branch to include it.
- Why: freezes scope, stops the ~35-minute gate restarting on every unrelated `main` push, keeps changelog accurate.
- Body: changelog prose intro, notable changes, and **always** this reminder for the developer, at the top:

> ⚠️ **Merge this PR with "Create a merge commit"**: never Rebase, never Squash.
> `prod` must advance only by true merge commits of `main`; `publish.yml` fails fast
> otherwise.

### Gate checks

[pre-publish.yml](../../../.github/workflows/pre-publish.yml) runs on the PR:

- the full release gate;
- `version-fresh`: red if version.json is already live on npm, or CHANGELOG.md has no `## [X.Y.Z]` section
  = Phase 1 not landed. Finish it, then re-cut the branch.
- `main-ancestor`: red unless the head is an ancestor of `origin/main` (the frozen-prefix guard).

### Red job → fix forward on main

- Watch: `gh pr checks <n> --watch --fail-fast` (never plain `--watch` without `--fail-fast`).
- Red job → read logs (`gh run view --job <id> --log`), diagnose.
- **Fix forward on `main`**: normal PR (branch off main → fix → review → rebase-merge).
- That PR also refreshes the homepage numbers it moves, before the re-cut: `website test-counts` always,
  `website client-size` if it changed the client. Both `--check` green on the PR branch.
- Never a commit on the release branch, never a branch off `prod`, never a direct push.
- Fix landed on `main` → **re-cut the release branch forward** to the `main` commit that contains it:

```bash
git fetch origin main
git branch -f release/vX.Y.Z origin/main     # or a specific main SHA that has the fix
git push --force-with-lease origin release/vX.Y.Z
```

- PR updates, gate reruns.
- **No cherry-picking onto the branch**: a copied commit lands clean but puts a non-`main` SHA into prod's ancestry.
  Re-cutting keeps the branch a literal prefix of `main` (and `main-ancestor` green).

### Website dry run

- Gate green → rehearse the site deploy before merging:
  `gh workflow run website-deploy.yml --ref main -f dry_run=true`.
- Builds + checks the whole site and tests the Cloudflare credentials, ships nothing.
- Red counts like a red gate job: fix forward on `main`, re-cut.

### Merge or hand over

Apply the clean/red rule from [Roles](SKILL.md#when-you-merge-and-when-you-ask):

- **No fix needed anywhere in the cycle** → merge yourself: `gh pr merge <n> --merge`.
  Then confirm prod's new HEAD has two parents.
- **Anything went red** → leave it mergeable, hand over the report: each failure, its cause, the fix PR that
  landed, current check state. Developer merges.
- `prod` ruleset permits only `merge`, so neither of you can pick the wrong method. Still pass `--merge` explicitly.

## Phase 3: publish, approve, deploy

- Merge push fires publish.yml: `merge-shape` guard → full gate rerun → stage-publish (`NPM_TOKEN`, unattended)
  → `vX.Y.Z` tag on prod → published GitHub Release, body = curated `## [X.Y.Z]` CHANGELOG.md section.
- Watch: `gh run list --workflow=publish.yml --limit 1`, then `gh run watch <id>`.
- `vX.Y.Z` tag exists → frozen branch is done, delete it: `git push origin --delete release/vX.Y.Z`.
- Then clear the shipped specs: `docs/done/` holds only specs since the last release, and the tag keeps the rest.
  PR into `main` (`chore(docs): clear the specs shipped in vX.Y.Z`, rebase-merge) deleting exactly what the tag has:
  `git ls-tree -r --name-only vX.Y.Z docs/done | grep -v '\.gitkeep$' | xargs git rm -q --ignore-unmatch`.
- Success → hand the developer the finishing steps, in order:
  1. `pnpm miondevx release stage-approve` from an up-to-date `main` (it refuses a checkout whose
     `version.json` differs from prod's): asks the 2FA OTP once (reused while its ~30s window lasts,
     re-prompted on expiry), approves leaves-first, waits for npm to serve the new version,
     then **auto-dispatches the website deploy** (`--no-deploy` skips; `--deploy-only` re-fires a skipped/failed one).
     Phase 2 website dry run green → add `--reuse-benchmarks`: the deploy ships its numbers, skips the hour of
     benchmarks, fails unless the dry run measured the same tree. The deploy attaches them to the GitHub Release.
  2. After the approvals, the agent dispatches `post-publish.yml` (manual only, nothing else starts it):
     `gh workflow run post-publish.yml --ref prod -f version=X.Y.Z`, and watches it and the deploy to green.
  3. Only if step 1 reported `DEPLOY NOT TRIGGERED`: **Actions → "prod · deploy website" → Run workflow**
     on the **prod** ref (its `verify-live` guard aborts until the packages are live).
