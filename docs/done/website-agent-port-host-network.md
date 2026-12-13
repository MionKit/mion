---
type: fix
spec: guidelines
status: done
created: 2026-12-13
---

# `website dev --agent` ignores its port under host networking

## Intent

Behind a proxy (cloud sessions) the site image only builds with `MION_WEBSITE_BUILD_NETWORK=host`,
`MION_WEBSITE_RUN_NETWORK=host` and `MION_WEBSITE_CA_CERT=<proxy CA bundle>`. With `RUN_NETWORK=host`, podman drops
`-p 3100:3000` ("Port mappings have been discarded"), Nuxt listens on 3000 (the human's port), and `site.mjs` still
prints `http://localhost:3100`. Agent and human dev servers then collide.

## Direction

- `scripts/website/site.mjs` agent run: under host network, make the in-container server listen on the agent port
  (env `PORT` / `NUXT_PORT`), so the printed URL is true. Same check for any other `-p` the site or bench commands
  pass with `runNetwork`.
- Document the three env vars for proxied hosts in `container/AGENTS.md` or the website-browser skill.

## Done when

- `MION_WEBSITE_RUN_NETWORK=host pnpm miondevx website dev --agent` serves on 3100, never 3000.

## Plan (approved 2026-12-13)

- `scripts/website/site.mjs`: one helper picks how the server is reached. Host network → no `-p`, nuxt listens on
  the host port itself. Other networks → `-p <host>:3000`, nuxt on 3000. Used by `dev`, `dev --agent`, `smoke`,
  `verify-docs` (their in-container probe follows the listen port) and `shell` (drops `-p`).
- `scripts/container/image.mjs` `startRegistry`: verdaccio's port 4873 is baked into the e2e image. Decision: under
  host network a requested port other than 4873 exits with a clear message. The image stays unchanged.
- Bench and drizzle commands pass no `-p`: nothing to change.
- Tests: Vitest in `packages/devtools/test/` over the run argv, both networks.
- Docs: the three proxy env vars in the website-browser skill and `container/AGENTS.md`, plus the
  `MION_WEBSITE_RUN_NETWORK` description in `scripts/lib/env.mjs`.

## What shipped

- As planned, plus one finding fixed here: behind the proxy the site's own fetches (icons, Google fonts) failed,
  because Node's `fetch` ignores the `HTTPS_PROXY` podman forwards. Under host network `envArgs` now passes
  `NODE_USE_ENV_PROXY=1` (off it, a loopback proxy is unreachable from the container).
- Under host network nuxt silently moves to the next free port when its own is busy, so `dev`, `dev --agent`,
  `smoke` and `verify-docs` now refuse a busy port before starting.
- Checked live behind the cloud proxy: `dev --agent` answers on 3100, nothing on 3000, icons render;
  `website check` and `website check --docs` pass with `MION_WEBSITE_RUN_NETWORK=host`.
