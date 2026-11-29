# Review notes tool

Opt-in tool for reviewing the site, added only by `--notes` (`MION_WEBSITE_NOTES=1`) on `pnpm miondevx website`
`dev`, `build`, `preview`, `container-build`.

- Pick an element or draw a box, write a note. Saved in the browser (IndexedDB) with a screenshot. No server needed.
- Download gives one zip: `notes.md` + `notes.json` + `images/`.
- Off by default: never ship a build made with it.
