---
type: fix
spec: guidelines
size: small
status: ready
created: 2026-12-19
---

# Built docs site shows each code sample's source path as a first line

## Size

small: one wrong switch in the site's content pipeline, plus a check that pins it.

## Intent

Every code sample on the built site now opens with a comment naming the example file it came from:

```ts
// packages/private-examples/src/router/full-example.routes.ts
const mion = createMionRouter({
```

That line is meant for dev mode only, so a writer sees which file to edit. Readers of mion.io should never see it.
The live site deployed from a build on 2026-11-14 does not show it. A static build of the current tree does.

## Context

- The site's content hook expands every `<code-import>` tag into a code fence before Nuxt Content parses the page.
  A dev switch adds the file path as the fence's first line. The switch is read from `NODE_ENV` when the shared
  layer's `nuxt.config.ts` loads (anything but `production` counts as dev).
- The static build (`pnpm miondevx website build`) runs `nuxt prepare` then `nuxt generate` in the website container
  with `NODE_ENV=production` set, yet the built HTML has the comment. On `/rpc/server/routes` there are 8 of them.
- Found while upgrading the site's dependencies. Confirmed NOT caused by that upgrade: the published website image
  from before it (old docus, nuxt, shiki) with the pre-upgrade site code gives the same 8 comments.
- Not yet known: whether the dev switch really reads `development` during the build (a step in the build setting
  `NODE_ENV` itself, or the switch read before the env applies), or whether parsed content comes from a cache filled
  by an earlier dev run (the build keeps a persistent named volume a `nuxt dev` also writes to).
- The type-hover endpoint has its own path line for its code lookups: check whether it leaks the same way.

## Direction

- Build the site, confirm the comment, then find which run of the content hook sees dev mode and why.
- Decide dev vs build from something the build cannot get wrong (the Nuxt dev flag of the running instance, not a
  value read at config load), or clear the stale cache, whichever the cause turns out to be.
- Add a check that fails a built site whose code samples carry the dev path line (the post-build static check is the
  natural place). The implementer plans the details.

## Done when

- A fresh static build has no example path comment in any code sample; dev mode still shows it.
- A check fails the build if the comment comes back.
- Both simplification passes (simplify-comments, simplify-docs on any touched page) are done.
