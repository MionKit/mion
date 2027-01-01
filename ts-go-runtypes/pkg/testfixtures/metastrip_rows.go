package testfixtures

// MetadataStripRow is a type the metadata strip reduces, the text it writes instead, and a value of that type.
type MetadataStripRow struct {
	Type, Stripped, Value string
}

// MetadataStripRows feed both the strip test (it writes Stripped) and the resolver agreement test (both collapse
// passes reduce Type to a node of Stripped's kind, or scriptc would type a value the validator reads as another shape).
var MetadataStripRows = []MetadataStripRow{
	{"number & {unit?: ['kg']}", "number", "1"},
	{"{unit?: ['kg']} & number", "number", "1"},
	{"'a' & {x?: 1}", "'a'", "'a'"},
	{"bigint & {x?: 1}", "bigint", "1n"},
	{"TF.Email", "string", "'a@b.co'"},
	{"TF.String<{maxLength: 9}, 'UserId'>", "string", "'id'"},
	{"TF.Date<{min: '2020-01-01T00:00:00Z'}>", "Date", "new Date()"},
	{"TF.Url", "URL", "new URL('https://a.co')"},
	{"TF.FormattedArray<string[], {minItems: 1}>", "string[]", "['a']"},
	{"TF.FormattedSet<Set<string>, {maxItems: 3}>", "Set<string>", "new Set(['a'])"},
	{"TF.FormattedMap<Map<string, number>, {minItems: 1}>", "Map<string, number>", "new Map([['a', 1]])"},
	{"TF.FormattedSet<ReadonlySet<string>, {maxItems: 3}>", "ReadonlySet<string>", "new Set(['a'])"},
	{"TF.FormattedMap<ReadonlyMap<string, number>, {minItems: 1}>", "ReadonlyMap<string, number>", "new Map([['a', 1]])"},
	{"Date & {unit?: ['kg']}", "Date", "new Date()"},
	{"string[] & {x?: 1}", "string[]", "['a']"},
	{"URL & {unit?: ['kg']}", "URL", "new URL('https://a.co')"},
	{"Map<string, number> & {__b?: 1}", "Map<string, number>", "new Map([['a', 1]])"},
	{"Set<string> & {__b?: 1}", "Set<string>", "new Set(['a'])"},
	{"[string, number] & {__b?: 1}", "[string, number]", "['a', 1]"},
	{"{n: number; b: Uint8Array & {__b?: 1}}", "{n: number; b: Uint8Array}", "{n: 1, b: new Uint8Array(1)}"},
	// A mapped type mixes data and sentinels in one object: id stays, the brand-only member drops.
	{"Readonly<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Readonly<{id: string}>", "{id: 'a'}"},
	{"Partial<{id: string} & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Partial<{id: string}>", "{id: 'a'}"},
	{"Partial<Record<string, string> & TF.StructuralBrand<'row', {}>> & TF.StructuralBrand<'row', {}>", "Partial<Record<string, string>>", "{id: 'a'}"},
}
