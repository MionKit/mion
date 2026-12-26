# pkg/cli extension points

How a binary built on mion adds rows to the resolver. Read before adding an extension table or row.

## Extension points

- A binary built on mion calls `cli.Main(args, cli.Extension{…})`; `cmd/mion` passes none.
- One table per kind: verbs (`cli.Command`), tsconfig plugin keys, go-daemon/compile flags (`cli.SessionFlags`), ops
  (`resolver.Op`), scan checks, genDir entries, diagnostic codes, areas and families (`diagnostics.Register*`).
- mion's own rows sit in the SAME tables: one code path. A registered name panics unless the row sets `Replace`;
  `Replace` on an absent name panics too, so the bump that deletes a built-in forces a plain row.
- The `capabilities` op lists the extension rows only (`Owner != ""`); the public binary answers it empty.
- ⚠️ An extension never feeds a typeID, fnHash or disk fingerprint (`Options.Ext` included): no public answer moves.
