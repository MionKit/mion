// Package diskcache persists per-(typeID, fnTag) artifacts under
// node_modules/.cache/mion/<optsFingerprint>/<typeID>/<fnTag>.json, so later builds skip the walker for unchanged types.
// The directory name is the short hash (runType.ID) consumers see in the emitted JS and the basename is the cache-module Tag
// (constants.CacheModules[…].Tag). The filename never encodes the version: that is folded into the typeID hash itself
// (pkg/cachegen/runtype.Cache.uniqueDict), and <optsFingerprint> isolates the non-version build options (hashLength,
// emitCreateRTFn) for the same reason. Every entry's header records its own structural id plus the (structural id, hash) of every
// child in the cached body; the reader re-resolves them against the live runtype.Cache and treats any mismatch as a miss.
package diskcache

import "encoding/json"

// FormatVersion identifies the on-disk JSON layout. Bump it whenever an older binary's files must be read as misses, which is on
// two counts: a payload this reader would misread, and a payload that still registers but emits DIFFERENT bytes than a cold walk
// (emitted bytes must never depend on cache temperature). The history below is one line per bump, with the reason it forced one.
//
// v2 adds CrossFamilyRefs, so a hit reconstructs the entry's cross-family union edges instead of serving empty crossFamilyDeps.
// v3 is the hashed-naming flip: every Line and CrossFamilyRef.Prefix embeds an opaque fnHash instead of the readable family tag.
// v4 redefines the `clone` JSON encoder around prepareForJsonClone (shape-derived strip), so a v3 `jeCL` body preserves extras.
// v5 is the per-entry virtual-module migration: the payload is the tuple ARGUMENT TEXT, not an `init(…);` statement, deps fully quoted.
// v6 trims default-valued tails off fn-entry ArgsText (typefns.trimArgsTail).
// v7 hoists statement blocks into `const ctxFn<N> = function(…){…}` prologue lines instead of per-call IIFEs (Walker.createFnInContext).
// v8 binds JSON-composite primitives with a direct `utl.getRT(key).fn` read instead of the guarded resolver IIFE.
// v9 is the noop-elision generation: entries persist an IsNoop bit and JSON composites drop bindings to noop primitives.
// v10 persists an alwaysThrow entry's fully rendered runtime throw message in one tuple slot, replacing the JS-side diag code + site.
// v11 extends noop elision to the entries themselves: fully elided composites and native-JSON stringify roots emit the short form.
// v12 makes the noop verdict predicate-decided (every family's IsNoopType over the type graph), which differs from v11 in corners.
// v13 emits `utl.getClassSerializer('<id>', '<className>')`, so one registration covers every generic instantiation of the class.
// v14 drops constants.Version from the fnHash salt (operations/fnhash.go): a same-version rebuild would otherwise read a v13 key slot
// holding the OLD prefix while the resolver keys the entry by the new one. The disk-cache FINGERPRINT never carried the version, by design.
// v15 adds PureFnRefs: without them a warm entry rebuilds empty SoftDeps and drops its pure-fn imports (`getPureFn(...) === undefined`).
// v16 persists each entry's build-time DIAGNOSTICS, which only the walker emits, so warm builds stopped warning. The SITE is deliberately
// not stored: provenance belongs to the current build's call sites, so a hit re-emits each finding against the live ones.
// v17 renames restoreFromJson / restoreFromJsonStrip to restoreFromJsonMutate / restoreFromJsonClone, moving both families' fnHash while
// their tags (rj / rjs) and cache basenames stay put; the header check is structural-id only, so a v16 payload would hit and feed the
// runtime a key nothing registers.
// v18 stops persisting alwaysThrow entries: their message names a live call site, so a hit replayed the site of the build that wrote it.
// v19 persists an unnamed entry's findings (another family's site may adopt them) and ElidedRefs (noop-gated children).
// v20 stores structural ids as base64 (StructuralText): JSON turned a symbol key's 0xFE into U+FFFD, so those entries missed.
// v21 renames every diagnostic code to its readable name: a v20 entry's stored codes are unknown, and replaying one panics.
// v22 reshapes pure-fn ids (`_rt:<10-char hash>`, comment-free bodies): a v21 entry bakes ids nothing registers.
// v23 changes strict, clone and class accessor mutate code under unmoved ids: a v22 entry rejects a real instance.
// v24 trims a short clone tuple with a hoisted fn under unmoved ids: a v23 entry differs from a cold walk.
// v25 checks a string format's mock `generator`: a v24 entry for a type that spelled one replays without that finding.
// v26 restores a bigint only from its digit string: a v25 decoder still turns a JSON number into a bigint.
// v27 lets a root params slot pass a batch null placeholder and adds the fixedTuples wire: a v26 entry differs from a cold walk.
// v28 lists cross-family lookups in a fn entry's rtDependencies slot and stores the tuple tail unholed (Args).
// v29 skips values holding nested non-data and throws at an all-skipped root: a v28 entry differs from a cold walk.
// v30 makes every strategy write the same data (union @nonEnumerable keys, middle-rest tuples, Object.prototype names,
// compact optionals with no free marker): a v29 entry differs from a cold walk.
// v31 adds NodeRefs: a v30 entry never checks its inlined nodes, so a first-sight TypeName change or a collision
// placeholder replays a stale body.
// v32 adds TypeNames: a v31 entry's module would import none of the types its text names.
// v33 adds run-types types to TypeNames: a v32 entry's module would import none of them.
// v34 moves a large type that repeats out of the body: a v33 entry holds each copy and differs from a cold walk.
// v35 writes some linked unions bare instead of as a pair, or the other way round, and gives a circular union a function of
// its own: a v34 entry differs from a cold walk.
// v36 tests each value once and leaves out loops whose answer is known: a v35 entry differs from a cold walk.
// v37 gives `(a?: T) => void` and `(a: T | undefined) => void` an id each: a v36 entry under the kept id may hold either one.
// v38 checks object rules on classes, arrays and tuples, and refuses rules a type never checks: a v37 entry does neither.
// v39 writes the same checks in fewer bytes: a v38 entry differs from a cold walk.
// v40 changes what a JSON Schema document says: a v39 entry holds the old document.
// v41 gives a partial copy of a cycle its original's id: a v40 entry merging the two refuses every value.
// v42 hoists the functions a check built per call, one line for equal ones: a v41 entry differs from a cold walk.
// v43 keeps the rules of a mapped or empty formatted object, and gives a recursive formatted type the id a formatted copy
// of a plain recursive type had: a v42 entry under that id misses the rules one level down.
// v44 drops the imports, tests and loops no kept code uses: a v43 entry still ships them.
// v45 drops the spaces and `;` no parser needs: a v44 entry differs from a cold walk.
// v46 answers false when a JSON text check throws anything: a v45 entry rethrows a RangeError.
// v47 returns a finished object with no local, types and casts written once: a v46 entry differs from a cold walk.
// v48 gives each hoisted class slot its own `let`: a v47 entry differs from a cold walk.
// v49 restores a missing Object.prototype name as an own `undefined`: a v48 entry leaves the inherited member.
// v50 adds each union's member order to NodeRefs: a v49 entry replays the functions of another order.
// v51 compares a branded enum with its member values under the same id: a v50 entry compares with the member names.
// v52 compares dates and times in the field's layout, keeps years 0 to 99, refuses an empty bound: a v51 entry does not.
// v53 reads every enum member's value from TypeScript under the same id: a v52 entry counts computed members by position.
// v54 writes an infinite number literal as `1e999`: a v53 validator of one throws.
// v55 gives bounded dates, times and Temporal types mock functions: a v54 entry has none.
// v56 names the `values` option in the errors of a mock: a v55 entry throws other texts.
// v57 gives a mock function the user's `values`: a v56 entry ignores them.
// v58 refuses `mockSamples` of the wrong type and a Temporal limit with a part its type drops: a v57 entry builds with no error.
// Mocks have code for every shape, and `mockEnumIndex` picks an enum's member.
// v59 loads the transform a mock calls with the mock entry itself: a v58 entry does not list it.
// v60 leaves non-data out of a mock and reports it: a v59 entry draws it, with no report.
// v61 copies a class member as plain data in a scriptc union a plain value can reach: a v60 entry throws on that value.
// v62 checks the limits of a bigint in a template mock: a v61 entry throws a raw RangeError on a fractional one.
// v63 reports only the refusal of a refused format: a v62 entry replays the other findings under the same id.
// v65 reads an optional tuple slot's `null` back as `undefined` unless its type holds `null`, and checks the format of a
// record's keys: a v64 entry does neither.
// v66 reads case types, joined templates, branded placeholders and mapped brands as their base: a v65 entry keeps old ids.
// v67 reads fractions and offsets of date and time limits as moments: a v66 entry holds the old numbers.
// v68 refuses an object with a required `never` member: a v67 entry reads the object without it.
// v69 refuses two key rules of one object that it reads alike, and reads `patternProperties` before every other record key: a
// v68 entry does neither.
// v70 types a lookup and a Date or bigint method for scriptc 0.6.1: a v69 entry prints the old text.
// v72 reads a branded Date, URL, Map, Set, Temporal type, list or tuple as its base, and an own type with the key names of a
// typed array as data: an older entry holds an object with every method, or drops the value. It
// also casts a template field in typed output: an older entry prints text that TypeScript refuses.
// v75 reads a date text without an offset as UTC: an older entry reads it in the zone of the machine.
// v76 refuses any value but `undefined` where a parse reads one, takes `never[]` as an empty list, and hands a wrong value of
// removeUnknownKeys back as it is: an older entry does none of it.
// v77: schemas, mocks and rewrites follow a template or literal and its joined format, an older entry only one.
// v78 orders union members by their id text: an older entry writes other numbers and tries members in another order.
// v79 asks the narrower value of a record key that fits two rules: an older entry asks the one of the narrower key.
// v82 places the keys of a compact object by name, required ones first: an older entry follows the written order.
// v83 reads an interface over a built-in as the built-in, only a list as a list: an older class entry has another base.
// v84: parse applies the rewrites of a type: an older entry only checks.
// v85 throws for a mocked date or time whose limits leave no value: an older entry returns a wrong one.
// v87 calls a user's override for every option, and `overrideValidate` in parse: an older entry skips it.
// v88 runs a user's override on the key type of a record: an older entry skips it without a `TF` format.
// v89 writes a union value as the narrowest member that declares all its keys: an older entry can drop a key.
// v90 reads a whole copy of a built-in, as `Readonly<Date>`, as the built-in: an older entry reads an object.
// v91 checks a property shared by all members of a union once: an older entry asks it per member.
const FormatVersion = 91

// StructuralText is a structural id stored as base64: a JSON string cannot carry tsgo's raw 0xFE symbol-key byte.
type StructuralText string

func (text StructuralText) MarshalJSON() ([]byte, error) {
	return json.Marshal([]byte(text))
}

func (text *StructuralText) UnmarshalJSON(data []byte) error {
	var raw []byte
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*text = StructuralText(raw)
	return nil
}

// CachedDiagnostic is one build-time finding an entry's walk produced, stored so a cache hit can re-emit it.
// Code + args only: the message text is rendered JS-side from the catalog and the location comes from the CURRENT build.
type CachedDiagnostic struct {
	Code string   `json:"code"`
	Args []string `json:"args,omitempty"`
}

// ChildRef captures one (structuralID, hash) pair referenced inside a cached factory body, so the reader can re-resolve it against
// the live dict and bail to a miss when the hash differs or the structural id is unknown to this build.
type ChildRef struct {
	StructuralID StructuralText `json:"sid"`
	Hash         string         `json:"hash"`
}

// NodeRef is a node the cached walk read: the typed text spells its hash (T_<hash>); its TypeName, absent from the
// structural id, picks inline vs dependency call and fills the typeName slot.
type NodeRef struct {
	ChildRef
	TypeName string `json:"name,omitempty"`
	// Members is a union's member ids in order: a second check, as the structural id already decides the order.
	Members []string `json:"members,omitempty"`
	// Pool hashes a format's params: the structural id leaves out its sample pools. Mock entries only.
	Pool string `json:"pool,omitempty"`
}

// TypeNameRef is a type name the typed text spells: a type module's, its ID among the NodeRefs, or a run-types type.
type TypeNameRef struct {
	// Prefix is constants.TypeRefPrefix or a sibling; empty for a run-types type, whose ID is its whole name.
	Prefix string `json:"prefix"`
	ID     string `json:"id"`
}

// CrossFamilyRef is a cached body's dep with a FOREIGN family prefix, such as `val_<memberHash>` in a `pj` union.
// Stored decomposed so a hit revalidates hash drift and rebuilds the dep; the explicit prefix lets any family round-trip.
type CrossFamilyRef struct {
	// Prefix is the namespaced family prefix: everything up to and including the first `_` (e.g. "val_").
	Prefix string `json:"prefix"`
	// StructuralID is the referenced member's structural id at write time, for detecting hash drift (same rule as ChildRef).
	StructuralID StructuralText `json:"sid"`
	// Hash is the bare member hash, the namespaced dep with Prefix stripped, as baked into the body at write time.
	Hash string `json:"hash"`
}

// RTEntry is the on-disk shape persisted per (typeID, fnTag).
// Trust: the reader checks identity and freshness, never the integrity of Args, and a digest would not change that, since whoever
// can write a cache file can write its digest too. The code it feeds runs through `new Function` at startup, so the cache is only as
// trusted as the node_modules it lives under: keep it out of any location an untrusted process can write.
type RTEntry struct {
	// Format is the layout version; a file disagreeing with the current FormatVersion is a miss.
	Format int `json:"version"`
	// StructuralID is the typeID's structural id at write time; a live cache disagreeing (hash drift, collision extension) is a miss.
	StructuralID StructuralText `json:"structuralID"`
	// Args is the tuple tail from the cache key on, unholed so a slot can be re-rendered.
	// The hashes are baked in, so reusing them requires every ChildRef to still resolve.
	Args []string `json:"args"`
	// IsNoop mirrors the rendered entry's noop verdict; the JSON composite collector keys its primitive-binding elision on it.
	IsNoop bool `json:"isNoop,omitempty"`
	// ChildRefs is one entry per same-family dependency hash baked into Args (walker.RTDependencies); empty for leaf entries.
	// The rtDependencies slot lists these, then the CrossFamilyRefs targets.
	ChildRefs []ChildRef `json:"childRefs"`
	// ElidedRefs are children the noop gate left out (walker.elidedDependencies), rendered only for their findings.
	ElidedRefs []ChildRef `json:"elidedRefs,omitempty"`
	// NodeRefs is every node the walk pushed or resolved, root first; a hit needs each one unchanged in the live build.
	NodeRefs []NodeRef `json:"nodeRefs,omitempty"`
	// TypeNames lets a hit import the types a fresh walk would; empty untyped.
	TypeNames []TypeNameRef `json:"typeNames,omitempty"`
	// CrossFamilyRefs is one entry per cross-family edge the body reaches (walker.CrossFamilyDeps), so a hit rebuilds the crossFamilyDeps
	// a fresh walk would produce; without it the demand-collection pass sees an empty set and misses the val_<member> roots.
	CrossFamilyRefs []CrossFamilyRef `json:"crossFamilyRefs,omitempty"`
	// PureFnRefs is one entry per pure-fn dependency the body reaches (walker.PureFnDependencies), so a hit rebuilds the entry's SoftDeps
	// pure-fn edges, which the demand-driven built-in delivery imports the module off.
	// Drift-checked against purefnids.Has, not a structural id: an id IS the hash of the body, so a no means the baked
	// `utl.getPureFn('<id>')` points at nothing.
	PureFnRefs []string `json:"pureFnRefs,omitempty"`
	// Diagnostics is every build-time finding this entry's walk emitted, re-emitted against the live provenance sites,
	// so a warm build reports the same warnings a cold one does.
	Diagnostics []CachedDiagnostic `json:"diagnostics,omitempty"`
}
