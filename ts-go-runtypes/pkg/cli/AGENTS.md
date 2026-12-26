# pkg/cli extension points

Read before adding an extension table or row.

## Extension points

- A binary built on mion adds its rows through `cli.Main(args, cli.Extension{…})`; `cmd/mion` passes none.
- One table per extension point: verbs (`cli.Command`), tsconfig plugin keys, go-daemon/compile flags
  (`cli.SessionFlags`), ops (`resolver.Op`), scan checks, genDir entries, diagnostic codes, areas and families
  (`diagnostics.Register*`).
- mion's own rows sit in the SAME tables: one code path.
- Adding a taken name panics unless the row sets `Replace`.
- `Replace` on an absent name panics too: a mion bump that deletes a built-in forces the row to drop `Replace`.
- The `capabilities` op lists the extension rows only (`Owner != ""`); the public binary answers it empty.
- ⚠️ An extension never feeds a typeID, fnHash or disk fingerprint (`Options.Ext` included):
  no public answer changes.
