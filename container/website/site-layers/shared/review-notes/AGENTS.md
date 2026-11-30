# Review notes tool

Opt-in tool for reviewing the site, added only by `--notes` (`MION_WEBSITE_NOTES=1`) on `pnpm miondevx website`
`dev`, `build`, `preview`, `container-build`.

- Pick an element or draw a box, write a note. Saved in the browser (IndexedDB) with a screenshot. No server needed.
- Click a listed note to edit its text. Add images with the button or by pasting into the text; they go in the zip.
- Screenshot = only the region around the element or box. Nothing outside it is cloned (`insideOnly`, `box.ts`), and the
  clone yields to the browser every few ms, so the page never freezes. The spinner paints before the capture starts.
- Download gives one zip: `notes.md` + `notes.json` + `images/`.
- Off by default: never ship a build made with it.
