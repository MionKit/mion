---
type: fix
spec: guidelines
status: ready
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
