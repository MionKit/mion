// Serializer: projects tsgo's *checker.Type into a reflection.RunType graph. Every resolved
// type gets a structural id, hashed (pkg/cachegen/hashid) into a short wire id, so two
// structurally-equal types share one id and cache keys stay stable across builds. The Cache is
// stateful across calls and NOT safe for concurrent use. Projection is rooted ONLY at types
// passed to AssignID (see the BOUNDED-SCOPE INVARIANT block in pkg/compiler/resolver/scan.go);
// children are walked from those roots, never the file's top-level declarations.
package runtype

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/hashid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/runtype/typeid"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/marker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Options configures the hash length (zero uses the hashid default, longer ids trade source size for fewer collisions)
// and the tuple wire mode, which salts every id.
type Options struct {
	HashLength  int
	FixedTuples bool
}

func (opts Options) hashLength() int {
	if opts.HashLength > 0 {
		return opts.HashLength
	}
	return hashid.DefaultLength
}

// Cache holds the interned type table.
type Cache struct {
	opts Options

	// Same *checker.Type seen twice → same wire id, no re-walk.
	byPtr map[*checker.Type]string

	// The culprit (see depthCulprit) of each type past the depth cap: every site of one must be refused, not only the first.
	tooDeep map[*checker.Type]string

	// Where dedup happens: same structural id, whatever the pointer identity, → same wire id.
	byStructural map[string]string

	// Reverse of byStructural: StructuralForHash lets the disk cache re-resolve a cached body's child refs and spot drift.
	byID map[string]string

	// Type table keyed by wire id. nodes[id] is the canonical entry.
	nodes map[string]*reflection.RunType
	// Filled only after KeepTypes (api-types printing).
	typeByID  map[string]*checker.Type
	keepTypes bool

	// Insertion order, read by Added(); Dump sorts by id instead.
	insertOrder []string

	// Wire ids reached from each scanned file's call sites; the resolver fills it, so the cache stays resolution-agnostic.
	fileTypeIDs map[string]map[string]struct{}

	// Per wire id, the files that DECLARE the type; local per node, transitivity comes from fileTypeIDs. See declfiles.go.
	declFiles map[string][]string

	dict        *hashid.Dict
	typeChecker *checker.Checker
	idComputer  *typeid.Computer
	// Carries the program's (overlay) filesystem so the package-name gate recognises `DataOnly<T>`
	// declared in an in-memory mion package; a nil filesystem falls back to os.ReadFile.
	markerOpts marker.Options

	// One id computer per foreign checker: each pool checker owns a private *checker.Type universe,
	// so the pointer-keyed memos must not mix.
	foreignComputers map[*checker.Checker]*typeid.Computer

	// Wire ids whose projectType is on the stack; a back-edge to one means the node is inside its own subtree, i.e. circular.
	inProgress map[string]bool

	// Ids found circular while projecting; IsCircular goes on the final node, as assignID's placeholder is overwritten.
	circularIDs map[string]bool

	// Unions waiting for finalizeUnion until the outermost type is complete.
	openUnions []*reflection.RunType

	// Latches when the id computer hit typeid.maxWalkDepth; assignID then returns a placeholder
	// instead of a truncated node, and the resolver's per-site commit resets it and raises the depth diagnostic.
	depthExceeded bool
	// The self-instantiating generic's name (→ marker-self-instantiating-generic), or "" (→ marker-type-too-deep).
	depthCulprit string
	// Samples are NOT id-relevant, so two sites differing only in their declared pools share ONE entry.
	// The residue: when both DECLARE and the pools differ, whichever interned first wins, so unrelated
	// edits can change that. Latched here, raised by the resolver, which owns the sites.
	sampleConflicts []SampleConflict

	// Two structural ids on one short id: the resolver raises marker-type-id-collision, other callers see a plain error.
	hashCollision *HashCollision
	// Numbers the placeholder ids minted after a collision so the doomed walk cannot merge the colliding types into one entry.
	collisionSeq int
	// placeholders holds every id uniqueDict minted after a collision, so the disk cache never persists one.
	placeholders map[string]bool

	// `overrideX<T>(pureFn)` table: BASE structural key → family op key → cfn body hash. Threaded into every
	// id computer so structural ids fold the override suffix; SetOverrides MUST run before any AssignID.
	overrides map[string]map[string]string
	// The project's environment files, read by typeid.NotDataBuiltinOf.
	environment typeid.Environment
}

// NewCache constructs an empty Cache bound to the supplied checker.
func NewCache(typeChecker *checker.Checker, opts Options) *Cache {
	return &Cache{
		opts:         opts,
		byPtr:        make(map[*checker.Type]string),
		tooDeep:      make(map[*checker.Type]string),
		byStructural: make(map[string]string),
		byID:         make(map[string]string),
		nodes:        make(map[string]*reflection.RunType),
		typeByID:     make(map[string]*checker.Type),
		fileTypeIDs:  make(map[string]map[string]struct{}),
		declFiles:    make(map[string][]string),
		dict:         hashid.New(),
		typeChecker:  typeChecker,
		idComputer:   typeid.New(typeChecker),
		inProgress:   make(map[string]bool),
		circularIDs:  make(map[string]bool),
	}
}

// SetMarkerOptions records the accepted marker package set plus the program's filesystem for the package-name gate.
// The resolver re-calls it on every program swap so the gate reads package.json from the current overlay.
func (cache *Cache) SetMarkerOptions(markerOpts marker.Options) { cache.markerOpts = markerOpts }

// SetEnvironment must run on every program swap, before any AssignID: which types are not data changes their ids.
func (cache *Cache) SetEnvironment(environment typeid.Environment) {
	cache.environment = environment
	if cache.typeChecker != nil {
		cache.idComputer = cache.newComputer(cache.typeChecker)
	}
	cache.foreignComputers = nil
}

func (cache *Cache) newComputer(typeChecker *checker.Checker) *typeid.Computer {
	return typeid.NewWithOverrides(typeChecker, cache.overrides).SetEnvironment(cache.environment)
}

// Size returns the number of distinct types currently interned.
func (cache *Cache) Size() int { return len(cache.nodes) }

// putNode stamps the derived Family / NotSupported fields once (entries are immutable after intern) and registers the node.
func (cache *Cache) putNode(id string, node *reflection.RunType) {
	reflection.PopulateFamily(node, cache.resolveNode)
	cache.nodes[id] = node
	cache.insertOrder = append(cache.insertOrder, id)
}

// resolveNode follows a ref to its interned node, so PopulateFamily can see an interface's call signature.
func (cache *Cache) resolveNode(ref *reflection.RunType) *reflection.RunType {
	return reflection.ResolveRef(ref, cache.nodes)
}

// NodesView returns the live id→node table for read-only ref resolution (the typefns walkers' RefTable).
// Callers MUST NOT mutate the map or the nodes: the cache keeps ownership and keeps inserting on later scans.
// Family/NotSupported are stamped at intern time, so entries are render-ready with no PopulateFamily pass.
func (cache *Cache) NodesView() map[string]*reflection.RunType { return cache.nodes }

// Clear drops every interned type and resets the hash dictionary. Not safe to call concurrently: the cache is not thread-safe.
func (cache *Cache) Clear() {
	cache.byPtr = make(map[*checker.Type]string)
	cache.tooDeep = make(map[*checker.Type]string)
	cache.byStructural = make(map[string]string)
	cache.byID = make(map[string]string)
	cache.nodes = make(map[string]*reflection.RunType)
	cache.typeByID = make(map[string]*checker.Type)
	cache.insertOrder = cache.insertOrder[:0]
	cache.fileTypeIDs = make(map[string]map[string]struct{})
	cache.declFiles = make(map[string][]string)
	cache.dict = hashid.New()
	// A fresh dict cannot be holding the old one's collision.
	cache.hashCollision = nil
	cache.collisionSeq = 0
	cache.placeholders = nil
	cache.foreignComputers = nil
	cache.inProgress = make(map[string]bool)
	cache.circularIDs = make(map[string]bool)
	cache.openUnions = nil
	cache.overrides = nil
	if cache.typeChecker != nil {
		cache.idComputer = cache.newComputer(cache.typeChecker)
	}
}

// SetOverrides installs the `overrideX<T>(pureFn)` table so structural ids fold the `|cfn:…` suffix and projected
// nodes are stamped with RunType.Overrides. MUST run before any AssignID: it recreates the id computers, whose
// caches must not already hold pre-fold ids. A nil/empty table is a no-op fold.
func (cache *Cache) SetOverrides(overrides map[string]map[string]string) {
	cache.overrides = overrides
	if cache.typeChecker != nil {
		cache.idComputer = cache.newComputer(cache.typeChecker)
	}
	cache.foreignComputers = nil
}

// Rebind points the cache at a new checker after a Program swap. byPtr is cleared, its keys being *checker.Type
// from the old Program; structural dedup survives, same shape meaning same id across Programs.
// Passing nil unbinds, leaving the cache safe to hold but unusable until a later Rebind installs a real checker.
func (cache *Cache) Rebind(typeChecker *checker.Checker) {
	cache.typeChecker = typeChecker
	if typeChecker != nil {
		cache.idComputer = cache.newComputer(typeChecker)
	} else {
		cache.idComputer = nil
	}
	// Dead after a swap: these hold pointers into the previous Program's checker state.
	cache.foreignComputers = nil
	cache.byPtr = make(map[*checker.Type]string)
	cache.tooDeep = make(map[*checker.Type]string)
	cache.typeByID = make(map[string]*checker.Type)
	// Every per-file key belongs to the previous Program's source files, so the next scanFiles starts from empty.
	cache.fileTypeIDs = make(map[string]map[string]struct{})
	cache.declFiles = make(map[string][]string)
}

// Dump returns every interned Type sorted by wire id, so identical inputs give identical bytes across builds.
func (cache *Cache) Dump() []*reflection.RunType {
	ids := make([]string, 0, len(cache.nodes))
	for id := range cache.nodes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]*reflection.RunType, 0, len(ids))
	for _, id := range ids {
		out = append(out, cache.nodes[id])
	}
	return out
}

// Added returns the nodes inserted since `before`, which the resolver streams back to clients as incremental updates.
func (cache *Cache) Added(before int) []*reflection.RunType {
	if before >= len(cache.insertOrder) {
		return nil
	}
	out := make([]*reflection.RunType, 0, len(cache.insertOrder)-before)
	for _, id := range cache.insertOrder[before:] {
		if node, ok := cache.nodes[id]; ok {
			out = append(out, node)
		}
	}
	return out
}

// Serialize projects tsType into the cache and returns a `KindRef` sentinel; the full Type lives in `cache.nodes[id]`.
func (cache *Cache) Serialize(tsType *checker.Type) *reflection.RunType {
	id := cache.assignID(tsType)
	return reflection.NewRef(id)
}

// flagIfOpen flags as circular a type met again while still being projected.
func (cache *Cache) flagIfOpen(id string) {
	if cache.inProgress[id] {
		cache.circularIDs[id] = true
	}
}

// DepthExceeded reports whether the most recent walk hit typeid.maxWalkDepth; the resolver reads it to raise marker-self-instantiating-generic/marker-type-too-deep.
func (cache *Cache) DepthExceeded() bool { return cache.depthExceeded }

// ResetDepthExceeded clears the depth-cap latch and the sample conflicts before a fresh top-level walk.
func (cache *Cache) ResetDepthExceeded() {
	cache.depthExceeded = false
	cache.depthCulprit = ""
	cache.sampleConflicts = nil
}

// DepthCulprit returns the cause for the latched cap: the self-instantiating generic's name, or "" for plain deep nesting.
func (cache *Cache) DepthCulprit() string { return cache.depthCulprit }

// SampleConflict is one cross-site disagreement: an entry two sites share, each
// having DECLARED a different mock-sample pool for it.
type SampleConflict struct {
	// ID is the shared cache entry both sites resolved to.
	ID string
	// Format names the format whose pool disagrees (`stringFormat`, `email`, …).
	Format string
	// Kept is the pool already interned, winner purely by being seen first; Incoming is the second site's.
	Kept     []string
	Incoming []string
}

// SampleConflicts returns the disagreements latched since the last reset.
func (cache *Cache) SampleConflicts() []SampleConflict { return cache.sampleConflicts }

// HashCollision is one type-id collision: two distinct types whose structural
// ids hash to the same short id at the configured length.
type HashCollision struct {
	// Hash is the short id both types want.
	Hash string
	// Structural is the incoming type's structural id; Owner already holds Hash.
	Structural string
	Owner      string
	// Length is the configured hash length the collision happened at.
	Length int
}

// TakeHashCollision returns the latched collision and clears it, so one collision is reported once, not by
// every site that commits after it. A pair still colliding re-latches on the next walk that hits it (the loser
// was never interned), so a watch-mode session recovers when hashLength widens instead of staying red.
func (cache *Cache) TakeHashCollision() *HashCollision {
	collision := cache.hashCollision
	cache.hashCollision = nil
	return collision
}

// AssignID projects tsType into the cache (if new) and returns its hash id, for callers needing no RunType sentinel.
func (cache *Cache) AssignID(tsType *checker.Type) string {
	return cache.assignID(tsType)
}

// AssignIDUnder projects tsType under the checker that materialized it: pool checkers each own a private
// *checker.Type universe and must never mix (upstream contract on Program.GetTypeCheckerForFile).
// Structural ids are checker-independent, so equivalent types under different checkers still dedup via byStructural.
// It swaps the bound checker + id computer for the whole projection, so it is serial-only: the parallel scan
// calls it from its single-goroutine commit phase.
func (cache *Cache) AssignIDUnder(typeChecker *checker.Checker, tsType *checker.Type) string {
	if typeChecker == nil || typeChecker == cache.typeChecker {
		return cache.assignID(tsType)
	}
	previousChecker, previousComputer := cache.typeChecker, cache.idComputer
	cache.typeChecker = typeChecker
	cache.idComputer = cache.computerFor(typeChecker)
	defer func() {
		cache.typeChecker = previousChecker
		cache.idComputer = previousComputer
	}()
	return cache.assignID(tsType)
}

// computerFor returns the memoized structural-id computer for a non-bound
// checker, creating it on first use.
func (cache *Cache) computerFor(typeChecker *checker.Checker) *typeid.Computer {
	if cache.foreignComputers == nil {
		cache.foreignComputers = map[*checker.Checker]*typeid.Computer{}
	}
	computer, ok := cache.foreignComputers[typeChecker]
	if !ok {
		computer = cache.newComputer(typeChecker)
		cache.foreignComputers[typeChecker] = computer
	}
	return computer
}

// SerializeAtomicKind registers (or reuses) a synthetic entry for an atomic ReflectionKind without the type checker.
func (cache *Cache) SerializeAtomicKind(kind reflection.ReflectionKind) string {
	structural := strconv.Itoa(int(kind)) + ":atomic"
	if id, ok := cache.byStructural[structural]; ok {
		return id
	}
	id := cache.uniqueDict(structural, cache.opts.hashLength())
	cache.intern(structural, id)
	cache.putNode(id, &reflection.RunType{ID: id, Kind: kind})
	return id
}

// SerializeTopLevel returns the canonical entry rather than a ref, so the top of a query result shows the full shape.
func (cache *Cache) SerializeTopLevel(tsType *checker.Type) *reflection.RunType {
	id := cache.assignID(tsType)
	return cache.nodes[id]
}

// KeepTypes makes the cache remember the checker type behind each id, for TypeByID.
func (cache *Cache) KeepTypes() { cache.keepTypes = true }

// TypeByID is the checker type the id was first projected from, nil without KeepTypes; valid only with that checker.
func (cache *Cache) TypeByID(id string) *checker.Type {
	return cache.typeByID[id]
}

// NodeByID returns the canonical full Type for id, or nil; the demand-scope walkers follow child KindRef slots with it.
func (cache *Cache) NodeByID(id string) *reflection.RunType {
	return cache.nodes[id]
}

// RecordFileID remembers that file's call sites reached id, so IDsForUnion can scope a scanFiles response to given files.
func (cache *Cache) RecordFileID(file, id string) {
	if file == "" || id == "" {
		return
	}
	bucket, ok := cache.fileTypeIDs[file]
	if !ok {
		bucket = make(map[string]struct{})
		cache.fileTypeIDs[file] = bucket
	}
	bucket[id] = struct{}{}
}

// IDsForUnion returns the deduplicated, sorted wire ids reachable from any of files: the resolver passes the
// request's explicit Files list, so the response covers those files only, NOT every file scanned in the session.
// Ids missing from the type table are dropped silently.
func (cache *Cache) IDsForUnion(files []string) []string {
	if len(files) == 0 {
		return nil
	}
	seen := make(map[string]struct{})
	for _, file := range files {
		for id := range cache.fileTypeIDs[file] {
			if _, ok := cache.nodes[id]; !ok {
				continue
			}
			seen[id] = struct{}{}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// StructuralForHash returns the structural id for an interned wire id, or "" when absent. The disk RT cache records
// (structural id, hash) pairs for a cached body's child refs at write time, and treats drift at read time as a miss.
func (cache *Cache) StructuralForHash(id string) string {
	return cache.byID[id]
}

// HashForStructural returns the wire id for a structural id, or "" if it was not interned in this build.
func (cache *Cache) HashForStructural(structural string) string {
	return cache.byStructural[structural]
}

// IsPlaceholder reports an id minted after a hash collision instead of a real hash.
func (cache *Cache) IsPlaceholder(hash string) bool {
	return cache.placeholders[hash]
}

// intern records the (structural ↔ id) pair both ways; every site minting a wire id MUST use it, or byID
// falls out of lockstep with byStructural and an interned wire id stops being recoverable.
func (cache *Cache) intern(structural, id string) {
	cache.byStructural[structural] = id
	cache.byID[id] = structural
}

// versionSalt prefixes every hash input, so one structural id maps to different short hashes across binary versions
// and tuple wire modes.
// Folded in via UniqueSalted, never retained per id, so the dict stores only the bare structural string.
// Read at call time, not as a package var: version_test.go swaps constants.Version mid-process.
func versionSalt(fixedTuples bool) string {
	if fixedTuples {
		return constants.Version + "|ft|"
	}
	return constants.Version + "|"
}

// uniqueDict assigns a short hash for structural via the dict. On a collision it latches for the resolver (→ marker-type-id-collision)
// and returns a NUMBERED placeholder: an id derived from the shared hash alone would fold the two colliding
// structurals into ONE cache entry. The build fails on the diagnostic, so the placeholder never ships.
func (cache *Cache) uniqueDict(structural string, length int) string {
	hash, err := cache.dict.UniqueSalted(versionSalt(cache.opts.FixedTuples), structural, length)
	if err == nil {
		return hash
	}
	var collision *hashid.Collision
	if errors.As(err, &collision) && cache.hashCollision == nil {
		cache.hashCollision = &HashCollision{
			Hash:       collision.Hash,
			Structural: structural,
			Owner:      collision.Owner,
			Length:     length,
		}
	}
	cache.collisionSeq++
	placeholder := "x_c" + strconv.Itoa(cache.collisionSeq) + "_" + hashid.QuickHash(structural, length)
	if cache.placeholders == nil {
		cache.placeholders = map[string]bool{}
	}
	cache.placeholders[placeholder] = true
	return placeholder
}

// NodesForIDs returns the canonical entries for ids, in the order supplied, skipping ids missing from the table.
func (cache *Cache) NodesForIDs(ids []string) []*reflection.RunType {
	if len(ids) == 0 {
		return nil
	}
	out := make([]*reflection.RunType, 0, len(ids))
	for _, id := range ids {
		if node := cache.nodes[id]; node != nil {
			out = append(out, node)
		}
	}
	return out
}

// assignID computes/looks-up the wire id for tsType, projecting it on first sight.
func (cache *Cache) assignID(tsType *checker.Type) string {
	if tsType == nil {
		return cache.internEmpty(reflection.KindUnknown, "nilType")
	}
	if readable := typeid.Readable(cache.typeChecker, tsType); readable != tsType {
		id := cache.assignID(readable)
		// An edit to the files of the type as written can change what it is read as.
		cache.recordDeclFiles(id, tsType)
		return id
	}
	if id, ok := cache.byPtr[tsType]; ok {
		cache.flagIfOpen(id)
		return id
	}

	if _, ok := cache.tooDeep[tsType]; ok {
		return cache.refuseTooDeep(tsType)
	}

	cache.idComputer.ResetDepthExceeded()
	structural, visited := cache.idComputer.ComputeVisited(tsType)
	if cache.idComputer.DepthExceeded() {
		// Never project a truncated node.
		cache.tooDeep[tsType] = cache.idComputer.DepthCulprit()
		cache.recordVisited(visited)
		return cache.refuseTooDeep(tsType)
	}
	if id, ok := cache.byStructural[structural]; ok {
		cache.byPtr[tsType] = id
		cache.flagIfOpen(id)
		// This path never projects the incoming type, so its sample pool is only looked at here.
		cache.reconcileSamples(id, tsType)
		// Two files declaring one shape share this id, and editing EITHER must invalidate it.
		cache.recordDeclFiles(id, tsType)
		cache.recordNested(visited)
		return id
	}

	id := cache.uniqueDict(structural, cache.opts.hashLength())

	cache.byPtr[tsType] = id
	if cache.keepTypes {
		cache.typeByID[id] = tsType
	}
	cache.intern(structural, id)
	cache.recordDeclFiles(id, tsType)

	// Reserve the slot before projecting so cycles see the id.
	cache.putNode(id, &reflection.RunType{ID: id, Kind: typeid.KindOf(cache.typeChecker, tsType)})

	// A child resolving back to this id flags it circular; the final node takes the flag, as it replaces the placeholder.
	cache.inProgress[id] = true
	node := cache.projectType(tsType, id)
	delete(cache.inProgress, id)
	if cache.circularIDs[id] && node != nil {
		node.IsCircular = true
	}
	if node != nil {
		cache.stampOverrides(node, tsType)
	}
	// Not putNode: insertOrder already holds id.
	reflection.PopulateFamily(node, cache.resolveNode)
	cache.nodes[id] = node
	// A member still being projected has no properties to compare, so the answer would follow the type projected first.
	if len(cache.inProgress) == 0 {
		for _, union := range cache.openUnions {
			cache.finalizeUnion(union)
		}
		cache.openUnions = nil
	}
	cache.recordNested(visited)
	return id
}

// refuseTooDeep latches the refusal; every over-deep type shares one placeholder, as the build fails on the diagnostic.
func (cache *Cache) refuseTooDeep(tsType *checker.Type) string {
	cache.depthExceeded = true
	cache.depthCulprit = cache.tooDeep[tsType]
	return cache.internEmpty(reflection.KindUnknown, "depthExceeded")
}

// stampOverrides copies the `overrideX<T>(pureFn)` families targeting tsType onto the node so the type-fn emitter
// can substitute a cfn redirect. Looked up by the node's BASE structural key; the copy keeps the node from
// sharing the override table's map.
func (cache *Cache) stampOverrides(node *reflection.RunType, tsType *checker.Type) {
	if cache.idComputer == nil || len(cache.overrides) == 0 {
		return
	}
	// A COLD computer, as the fold pass used: a warm one holds root-form spellings of cycle members, so its key differs.
	stamper := cache.newComputer(cache.typeChecker)
	families := stamper.OverridesForBaseKey(stamper.BaseStructuralKey(tsType))
	if len(families) == 0 {
		return
	}
	out := make(map[string]string, len(families))
	for family, hash := range families {
		out[family] = hash
	}
	node.Overrides = out
}

// internEmpty creates a placeholder entry for nil/unknown types so consumers never see a dangling ref.
func (cache *Cache) internEmpty(kind reflection.ReflectionKind, markerName string) string {
	structural := "_empty_" + markerName
	if id, ok := cache.byStructural[structural]; ok {
		return id
	}
	id := cache.uniqueDict(structural, cache.opts.hashLength())
	cache.intern(structural, id)
	cache.putNode(id, &reflection.RunType{ID: id, Kind: kind, Flags: []string{markerName}})
	return id
}

// ---------------------------------------------------------------------------
// projection — the id is already set by assignID, only kind-specific contents are filled here.
// ---------------------------------------------------------------------------

func (cache *Cache) projectType(tsType *checker.Type, id string) *reflection.RunType {
	node := &reflection.RunType{ID: id}
	flags := tsType.Flags()

	// A builders helper alias stays anonymous: its type arguments are raw builder config and would leak the RunType wrapper.
	if alias := checker.Type_alias(tsType); alias != nil && alias.Symbol() != nil && !isBuilderInternalAlias(alias.Symbol(), cache.markerOpts) {
		node.TypeName = alias.Symbol().Name
		if typeArguments := alias.TypeArguments(); len(typeArguments) > 0 {
			node.TypeArguments = make([]*reflection.RunType, 0, len(typeArguments))
			for _, typeArgument := range typeArguments {
				node.TypeArguments = append(node.TypeArguments, cache.Serialize(typeArgument))
			}
		}
	} else if name, ok := dataOnlyTypeName(tsType, cache.markerOpts); ok {
		// DataOnly<T>'s mapped type strips the alias chain, so the alias check above misses it.
		// Without a TypeName, DefaultIsRTInlined would inline the object literal, wrong for a brand-named view.
		node.TypeName = name
	}

	if refused, base := typeid.RefusedText(cache.typeChecker, tsType); refused != nil {
		cache.projectPrimitiveInto(base, node)
		node.FormatAnnotation = refused
		return node
	}

	switch {
	case flags&checker.TypeFlagsAny != 0:
		node.Kind = reflection.KindAny

	case flags&checker.TypeFlagsUnknown != 0:
		node.Kind = reflection.KindUnknown

	case flags&checker.TypeFlagsNever != 0:
		node.Kind = reflection.KindNever

	case flags&checker.TypeFlagsVoid != 0:
		node.Kind = reflection.KindVoid

	case flags&checker.TypeFlagsUndefined != 0:
		node.Kind = reflection.KindUndefined

	case flags&checker.TypeFlagsNull != 0:
		node.Kind = reflection.KindNull

	// Before the literals: a NaN member is a number literal to TypeScript.
	case typeid.IsValuelessMember(tsType), flags&checker.TypeFlagsEnumLiteral != 0 && flags&checker.TypeFlagsUnion != 0:
		cache.projectEnum(tsType, node)

	case flags&checker.TypeFlagsStringLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = tsType.AsLiteralType().Value()

	case flags&checker.TypeFlagsNumberLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = parseNumberLiteral(typeid.LiteralString(tsType, cache.typeChecker))

	case flags&checker.TypeFlagsBooleanLiteral != 0:
		node.Kind = reflection.KindLiteral
		node.Literal = cache.typeChecker.TypeToString(tsType) == "true"

	case flags&checker.TypeFlagsBigIntLiteral != 0:
		node.Kind = reflection.KindLiteral
		// JSON numbers can't carry arbitrary-precision bigint; the flag makes the renderer wrap the string in `BigInt(...)`.
		node.Literal = fmt.Sprintf("%v", tsType.AsLiteralType().Value())
		node.Flags = append(node.Flags, "bigint")

	case flags&checker.TypeFlagsUniqueESSymbol != 0:
		node.Kind = reflection.KindLiteral
		// Validation compares the runtime `.description`, while tsgo's symbol.Name is the binding identifier (`sym`).
		// An unresolvable description falls back to the binding name and fails validation instead of panicking.
		node.Literal = map[string]any{"symbol": uniqueSymbolDescription(cache.typeChecker, tsType)}
		node.Flags = append(node.Flags, "symbol")

	case flags&(checker.TypeFlagsString|checker.TypeFlagsStringMapping) != 0:
		node.Kind = reflection.KindString

	case flags&checker.TypeFlagsNumber != 0:
		node.Kind = reflection.KindNumber

	case flags&checker.TypeFlagsBoolean != 0:
		node.Kind = reflection.KindBoolean

	case flags&checker.TypeFlagsBigInt != 0:
		node.Kind = reflection.KindBigInt

	case flags&checker.TypeFlagsESSymbol != 0:
		node.Kind = reflection.KindSymbol

	case flags&checker.TypeFlagsTemplateLiteral != 0:
		node.Kind = reflection.KindTemplateLiteral
		cache.projectTemplateLiteral(tsType, node)

	case flags&checker.TypeFlagsUnion != 0:
		node.Kind = reflection.KindUnion
		members := tsType.Distributed()
		for _, member := range members {
			node.Children = append(node.Children, cache.Serialize(member))
		}
		cache.sortMembers(node.Children)
		cache.openUnions = append(cache.openUnions, node)

	case flags&checker.TypeFlagsIntersection != 0:
		// Collapsed in Go so consumers never see a raw KindIntersection on the wire.
		cache.collapseIntersection(tsType, node)

	case flags&checker.TypeFlagsNonPrimitive != 0:
		// The bare `object` primitive (`const x: object`).
		node.Kind = reflection.KindObject

	case flags&checker.TypeFlagsObject != 0:
		cache.projectObjectType(tsType, node)
		cache.liftOwnRules(tsType, node)

	default:
		node.Kind = reflection.KindUnknown
		node.TypeName = cache.typeChecker.TypeToString(tsType)
	}

	return node
}

// projectTemplateLiteral serializes a template literal type onto Literal as
// `{templateLiteral: {texts, placeholders}}`, so the RT emit can build an anchored regex.
// `texts` is always one element longer than `placeholders`, per tsgo's TemplateLiteralType.
func (cache *Cache) projectTemplateLiteral(tsType *checker.Type, node *reflection.RunType) {
	tplType := tsType.AsTemplateLiteralType()
	if tplType == nil {
		return
	}
	texts := tplType.Texts()
	types := tplType.Types()
	// []any, not []map[string]any: the read side asserts `inner["placeholders"].([]any)`, and Go checks the
	// slice's concrete type, so the more specific element type would silently fail to match.
	placeholders := make([]any, 0, len(types))
	for _, spanType := range types {
		placeholders = append(placeholders, templateSpanWireShape(cache, spanType))
	}
	node.Literal = map[string]any{
		"templateLiteral": map[string]any{
			"texts":        toAnySlice(texts),
			"placeholders": placeholders,
		},
	}
}

// templateSpanWireShape converts a placeholder type to its wire form for the templateLiteral.placeholders array.
// It handles literal, string, number, bigint, any and unknown spans; anything else falls back to a string span.
func templateSpanWireShape(cache *Cache, spanType *checker.Type) map[string]any {
	if spanType == nil {
		return map[string]any{"kind": int(reflection.KindAny)}
	}
	spanFlags := spanType.Flags()
	switch {
	case spanFlags&checker.TypeFlagsStringLiteral != 0:
		return map[string]any{
			"kind":    int(reflection.KindLiteral),
			"literal": spanType.AsLiteralType().Value(),
		}
	case spanFlags&checker.TypeFlagsNumberLiteral != 0:
		return map[string]any{
			"kind":    int(reflection.KindLiteral),
			"literal": parseNumberLiteral(cache.typeChecker.TypeToString(spanType)),
		}
	case spanFlags&checker.TypeFlagsBooleanLiteral != 0:
		return map[string]any{
			"kind":    int(reflection.KindLiteral),
			"literal": cache.typeChecker.TypeToString(spanType) == "true",
		}
	case spanFlags&checker.TypeFlagsString != 0:
		return map[string]any{"kind": int(reflection.KindString)}
	case spanFlags&checker.TypeFlagsNumber != 0:
		return map[string]any{"kind": int(reflection.KindNumber)}
	case spanFlags&checker.TypeFlagsBigInt != 0:
		return map[string]any{"kind": int(reflection.KindBigInt)}
	case spanFlags&checker.TypeFlagsAny != 0:
		return map[string]any{"kind": int(reflection.KindAny)}
	case spanFlags&checker.TypeFlagsUnknown != 0:
		return map[string]any{"kind": int(reflection.KindUnknown)}
	}
	// A `string`-shaped fallback keeps the validator open-ended rather than rejecting every input.
	return map[string]any{"kind": int(reflection.KindString)}
}

func toAnySlice(strs []string) []any {
	out := make([]any, len(strs))
	for i, s := range strs {
		out[i] = s
	}
	return out
}

// ---------------------------------------------------------------------------
// object-flavoured types: array / tuple / promise / function / class /
// objectLiteral / regexp / Date
// ---------------------------------------------------------------------------

func (cache *Cache) projectObjectType(tsType *checker.Type, node *reflection.RunType) {
	if checker.IsTupleType(tsType) {
		cache.projectTuple(tsType, node, nil)
		return
	}

	// GetTypeArguments works only on TypeReference targets: an array-LIKE mapped hybrid passes IsArrayLikeType
	// with no reference target and would segfault the checker, hence the Reference gate (id twin: typeid.objectID).
	if cache.typeChecker.IsArrayLikeType(tsType) && tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		typeArguments := cache.typeChecker.GetTypeArguments(tsType)
		if len(typeArguments) > 0 {
			node.Kind = reflection.KindArray
			node.Readonly = typeid.IsReadonlyCollection(cache.typeChecker, tsType)
			node.Child = cache.Serialize(typeArguments[0])
			return
		}
	}

	// Temporal builtins promote to KindClass like Date/Map/Set; checked first because they are namespace-qualified.
	if _, ok := typeid.TemporalInfoForType(cache.typeChecker, tsType); ok {
		cache.projectClass(tsType, node)
		return
	}
	// Before NotDataBuiltinOf below, which takes the lib.dom URL whole as non-data.
	if typeid.IsNativeUrl(cache.typeChecker, tsType) {
		cache.projectClass(tsType, node)
		return
	}

	if symbol := tsType.Symbol(); symbol != nil {
		if typeid.IsNativePromise(cache.typeChecker, tsType) {
			typeArguments := cache.typeChecker.GetTypeArguments(tsType)
			if len(typeArguments) > 0 {
				node.Kind = reflection.KindPromise
				node.Child = cache.Serialize(typeArguments[0])
				return
			}
		}
		className, _ := typeid.NativeClassName(cache.typeChecker, tsType)
		switch className {
		case "RegExp":
			node.Kind = reflection.KindRegexp
			node.ClassRef = &reflection.ClassRef{Builtin: "RegExp"}
			return
		case "Date", "Map", "Set":
			// tsgo declares these as lib.d.ts interfaces (no ObjectFlagsClass); promoting them to KindClass with
			// the builtin marker is what makes the footer wire up `t.classType = globalThis.<Name>`.
			cache.projectClass(tsType, node)
			return
		}
		// Natives are dispatched above, so a binary or platform type here is not data: taken whole, members never walked.
		if _, ok := typeid.NotDataBuiltinOf(cache.typeChecker, cache.environment, tsType); ok {
			cache.projectClass(tsType, node)
			return
		}
	}

	if isClass(tsType) {
		cache.projectClass(tsType, node)
		return
	}

	cache.projectObjectLiteral(tsType, node)
}

// projectTuple's labelOverride (the lifted `__rtLabels`, one per element) matches the labeled tuple sharing the id.
func (cache *Cache) projectTuple(tsType *checker.Type, node *reflection.RunType, labelOverride []string) {
	node.Kind = reflection.KindTuple
	node.Readonly = typeid.IsReadonlyCollection(cache.typeChecker, tsType)
	tupleType := tsType.TargetTupleType()
	elementInfos := tupleType.ElementInfos()
	typeArguments := cache.typeChecker.GetTypeArguments(tsType)
	for i, info := range elementInfos {
		var elementType *checker.Type
		if i < len(typeArguments) {
			elementType = typeArguments[i]
		}
		elementFlags := info.TupleElementFlags()
		// tsgo types an optional slot as `T | undefined`; the member's Optional bit already says the `undefined`.
		position := i
		if elementFlags&checker.ElementFlagsOptional != 0 {
			elementType = typeid.OptionalChildType(cache.typeChecker, elementType)
		}
		member := &reflection.RunType{
			Kind:     reflection.KindTupleMember,
			Child:    cache.Serialize(elementType),
			Position: &position,
		}
		if labelDecl := info.LabeledDeclaration(); labelDecl != nil {
			// .Text() is undefined on the wrapper: the label is on the inner name, as in tsgo's getTupleElementLabel (relater.go).
			if nameNode := labelDecl.Name(); nameNode != nil {
				member.Name = nameNode.Text()
			}
		}
		if i < len(labelOverride) {
			member.Name = labelOverride[i]
		}
		if elementFlags&checker.ElementFlagsOptional != 0 {
			member.Optional = true
		}
		if elementFlags&checker.ElementFlagsRest != 0 {
			member.Flags = append(member.Flags, "rest")
		}
		if elementFlags&checker.ElementFlagsVariadic != 0 {
			member.Flags = append(member.Flags, "variadic")
		}
		// The slot index is in the id: two members with the same payload at different positions must not dedup.
		structural := fmt.Sprintf("_tm_%s_%d", node.ID, i)
		memberID := cache.uniqueDict(structural, cache.opts.hashLength())
		member.ID = memberID
		cache.intern(structural, memberID)
		cache.putNode(memberID, member)
		node.Children = append(node.Children, reflection.NewRef(memberID))
	}
}

func (cache *Cache) projectObjectLiteral(tsType *checker.Type, node *reflection.RunType) {
	callSignatures := cache.typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall)
	properties := cache.typeChecker.GetPropertiesOfType(tsType)
	if len(callSignatures) > 0 && len(properties) == 0 {
		node.Kind = reflection.KindFunction
		cache.projectSignatureInto(callSignatures[0], node)
		return
	}
	node.Kind = reflection.KindObjectLiteral
	cache.projectMembersInto(tsType, node, properties, callSignatures, false)
	// Interfaces have no alias symbol the way `type X = {…}` does, but the inlining predicate treats NAMED types
	// as dedupe-worthy externals, so an interface must carry its name too. TypeName never participates in
	// structural ids, so two same-shape types still collapse to one id. Inherited members are already merged
	// into `properties` above; .Extends is for explicit tree walks.
	if symbol := tsType.Symbol(); symbol != nil && symbol.Flags&ast.SymbolFlagsInterface != 0 {
		if node.TypeName == "" {
			node.TypeName = symbol.Name
		}
		for _, baseType := range typeid.BaseTypesOf(cache.typeChecker, tsType) {
			node.Extends = append(node.Extends, cache.Serialize(baseType))
		}
	}
}

func (cache *Cache) projectClass(tsType *checker.Type, node *reflection.RunType) {
	node.Kind = reflection.KindClass
	// The bare name ("PlainDate") is ambiguous: TemporalInfoForType gates on the namespace.
	if info, ok := typeid.TemporalInfoForType(cache.typeChecker, tsType); ok {
		node.TypeName = info.Name
		node.SubKind = info.SubKind
		node.ClassRef = &reflection.ClassRef{Builtin: info.Builtin}
		return
	}
	if typeid.IsNativeUrl(cache.typeChecker, tsType) {
		node.TypeName = typeid.NativeUrlName
		node.SubKind = reflection.SubKindUrl
		node.ClassRef = &reflection.ClassRef{Builtin: typeid.NativeUrlName}
		return
	}
	var nativeName string
	if symbol := tsType.Symbol(); symbol != nil {
		nativeName, node.Readonly = typeid.NativeClassName(cache.typeChecker, tsType)
		node.TypeName = cmp.Or(nativeName, symbol.Name)
		switch nativeName {
		case "Date":
			node.ClassRef = &reflection.ClassRef{Builtin: nativeName}
			node.SubKind = reflection.SubKindDate
		case "Map":
			node.ClassRef = &reflection.ClassRef{Builtin: nativeName}
			node.SubKind = reflection.SubKindMap
		case "Set":
			node.ClassRef = &reflection.ClassRef{Builtin: nativeName}
			node.SubKind = reflection.SubKindSet
		case "RegExp":
			node.ClassRef = &reflection.ClassRef{Builtin: nativeName}
		default:
			// The BUILTIN name: the footer's `globalThis.<name>` is undefined for a subclass (`MyBytes extends Uint8Array`).
			if builtin, ok := typeid.NotDataBuiltinOf(cache.typeChecker, cache.environment, tsType); ok {
				node.ClassRef = &reflection.ClassRef{Builtin: builtin, Binary: typeid.IsBinaryBuiltin(cache.typeChecker, tsType)}
				node.SubKind = reflection.SubKindNonSerializable
			} else {
				node.ClassRef = &reflection.ClassRef{Name: symbol.Name}
			}
		}
	}
	// GetTypeArguments panics on a plain interface (the lib.d.ts Date one).
	if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		if typeArguments := cache.typeChecker.GetTypeArguments(tsType); len(typeArguments) > 0 {
			switch nativeName {
			case "Map":
				cache.appendMapArguments(node, typeArguments)
			case "Set":
				cache.appendSetArguments(node, typeArguments)
			default:
				for _, typeArgument := range typeArguments {
					node.Arguments = append(node.Arguments, cache.Serialize(typeArgument))
				}
			}
		}
	}
	// Builtins project ATOMICALLY: every consumer keys on subKind and never walks lib members.
	// Expanding them would intern dozens of nodes that vary with the loaded TS libs: an unstable structural id.
	if node.ClassRef != nil && node.ClassRef.Builtin != "" {
		return
	}
	// For explicit walks only: GetPropertiesOfType below already merges inherited members.
	// A bare GetBaseTypes call would crash on a Reference instantiation (`class B extends A<string>`).
	for _, baseType := range typeid.BaseTypesOf(cache.typeChecker, tsType) {
		node.ExtendsArguments = append(node.ExtendsArguments, cache.Serialize(baseType))
	}
	if symbol := tsType.Symbol(); symbol != nil {
		for _, implementedType := range collectImplementsTypes(cache.typeChecker, symbol) {
			node.Implements = append(node.Implements, cache.Serialize(implementedType))
		}
	}
	properties := cache.typeChecker.GetPropertiesOfType(tsType)
	// Static members live on the symbol's Exports table, not on the instance type.
	if symbol := tsType.Symbol(); symbol != nil {
		properties = appendStaticMembers(properties, symbol)
	}
	cache.projectMembersInto(tsType, node, properties, nil, true)
}

// appendMapArguments wraps Map<K,V>'s two type arguments as synthetic KindParameter members tagged with
// SubKindMapKey / SubKindMapValue. Each wrapper takes its own `_pa_<parentId>_<n>` id so it joins the cache.
func (cache *Cache) appendMapArguments(node *reflection.RunType, typeArguments []*checker.Type) {
	if len(typeArguments) != 2 {
		for _, typeArgument := range typeArguments {
			node.Arguments = append(node.Arguments, cache.Serialize(typeArgument))
		}
		return
	}
	keyName := "key"
	valueName := "value"
	keyParameter := cache.newNativeParameter(node.ID, 0, keyName, reflection.SubKindMapKey, typeArguments[0])
	valueParameter := cache.newNativeParameter(node.ID, 1, valueName, reflection.SubKindMapValue, typeArguments[1])
	node.Arguments = append(node.Arguments, keyParameter, valueParameter)
}

// appendSetArguments wraps Set<T>'s type argument as a synthetic KindParameter tagged SubKindSetItem. Symmetric to appendMapArguments.
func (cache *Cache) appendSetArguments(node *reflection.RunType, typeArguments []*checker.Type) {
	if len(typeArguments) != 1 {
		for _, typeArgument := range typeArguments {
			node.Arguments = append(node.Arguments, cache.Serialize(typeArgument))
		}
		return
	}
	itemParameter := cache.newNativeParameter(node.ID, 0, "item", reflection.SubKindSetItem, typeArguments[0])
	node.Arguments = append(node.Arguments, itemParameter)
}

// newNativeParameter builds a synthetic KindParameter wrapper for a Map or Set type argument, registers it under
// a `_pa_<parent>_<i>` id, and returns a ref the caller can splice into node.Arguments.
func (cache *Cache) newNativeParameter(parentID string, index int, name string, subKind reflection.ReflectionSubKind, childType *checker.Type) *reflection.RunType {
	position := index
	wrapper := &reflection.RunType{
		Kind:     reflection.KindParameter,
		SubKind:  subKind,
		Name:     name,
		Position: &position,
		Child:    cache.Serialize(childType),
	}
	structural := fmt.Sprintf("_pa_%s_%s_%d", parentID, name, index)
	wrapperID := cache.uniqueDict(structural, cache.opts.hashLength())
	wrapper.ID = wrapperID
	cache.intern(structural, wrapperID)
	cache.putNode(wrapperID, wrapper)
	return reflection.NewRef(wrapperID)
}

// appendStaticMembers sorts statics by declaration: Exports is a Go map, and a static's index makes its `_pr_` id.
// Skipped symbols are dropped here so they never take an index slot.
func appendStaticMembers(instanceProps []*ast.Symbol, classSymbol *ast.Symbol) []*ast.Symbol {
	statics := make([]*ast.Symbol, 0, len(classSymbol.Exports))
	for name, exportSymbol := range classSymbol.Exports {
		if exportSymbol == nil || skipsClassMember(exportSymbol) || typeid.IsSentinelPropName(exportSymbol.Name) {
			continue
		}
		if len(name) > 0 && name[0] == 0xFE {
			// InternalSymbolNamePrefix: @@call, @@constructor, @@new, `#name` fields.
			continue
		}
		if exportSymbol.Flags&(ast.SymbolFlagsProperty|ast.SymbolFlagsMethod|ast.SymbolFlagsAccessor) == 0 {
			continue
		}
		statics = append(statics, exportSymbol)
	}
	// Name breaks ties: symbols with no declaration, or declared in different files of a merge.
	slices.SortFunc(statics, func(left, right *ast.Symbol) int {
		return cmp.Or(cmp.Compare(declarationPos(left), declarationPos(right)), cmp.Compare(left.Name, right.Name))
	})
	return append(instanceProps, statics...)
}

// skipsClassMember drops `prototype`: via the constructor symbol it yields self-recursive children.
// Class projections only: an interface or object literal may legally have a property named "prototype".
func skipsClassMember(symbol *ast.Symbol) bool {
	return symbol.Name == "prototype"
}

func (cache *Cache) projectMembersInto(
	tsType *checker.Type,
	node *reflection.RunType,
	properties []*ast.Symbol,
	callSignatures []*checker.Signature,
	asClass bool,
) {
	for i, propertySymbol := range properties {
		if asClass && propertySymbol != nil && skipsClassMember(propertySymbol) {
			continue
		}
		// Sentinels live in FormatAnnotation / the check slots: projecting them leaks onto the wire. Twin of typeid.memberIDs.
		if propertySymbol != nil && typeid.IsSentinelPropName(propertySymbol.Name) {
			continue
		}
		// Default-lib members (Error's name/message/stack) stay: emitters write them only if enumerable, so no stack leaks.
		if checker.IsPrivateIdentifierSymbol(propertySymbol) {
			// Twin of the typeid.memberIDs skip: a `#name` field has no key, so a by-name read would only ever see undefined.
			if !slices.Contains(node.Flags, reflection.FlagPrivateFields) {
				node.Flags = append(node.Flags, reflection.FlagPrivateFields)
			}
			continue
		}
		cache.appendProperty(node, propertySymbol, asClass, i)
	}
	indexInfos := cache.typeChecker.GetIndexInfosOfType(tsType)
	for i, indexInfo := range indexInfos {
		indexNode := &reflection.RunType{
			Kind:  reflection.KindIndexSignature,
			Index: cache.Serialize(typeid.IndexKey(cache.typeChecker, indexInfo.KeyType())),
			Child: cache.Serialize(indexInfo.ValueType()),
		}
		if indexInfo.IsReadonly() {
			indexNode.Readonly = true
		}
		if len(indexInfos) > 1 {
			indexNode.WrittenRule = &reflection.WrittenRule{
				Key:   cache.typeChecker.TypeToString(indexInfo.KeyType()),
				Value: cache.typeChecker.TypeToString(indexInfo.ValueType()),
				At:    i,
			}
			for _, other := range indexInfos {
				indexNode.WrittenRule.Fits = append(indexNode.WrittenRule.Fits,
					cache.Serialize(other.ValueType()).ID == indexNode.Child.ID || typeid.ValueFits(cache.typeChecker, indexInfo.ValueType(), other.ValueType()))
			}
		}
		structural := fmt.Sprintf("_idx_%s_%d", node.ID, i)
		indexID := cache.uniqueDict(structural, cache.opts.hashLength())
		indexNode.ID = indexID
		cache.intern(structural, indexID)
		cache.putNode(indexID, indexNode)
		node.Children = append(node.Children, reflection.NewRef(indexID))
	}
	for i, signature := range callSignatures {
		callNode := &reflection.RunType{Kind: reflection.KindCallSignature}
		// Id BEFORE projecting: parameter nodes intern under the owning node's id, and an empty id collides them all.
		structural := fmt.Sprintf("_cs_%s_%d", node.ID, i)
		callID := cache.uniqueDict(structural, cache.opts.hashLength())
		callNode.ID = callID
		cache.projectSignatureInto(signature, callNode)
		cache.intern(structural, callID)
		cache.putNode(callID, callNode)
		node.Children = append(node.Children, reflection.NewRef(callID))
	}
}

func (cache *Cache) appendProperty(parent *reflection.RunType, symbol *ast.Symbol, asClass bool, index int) {
	propertyType := cache.typeChecker.GetTypeOfSymbol(symbol)

	isMethod := false
	if propertyType != nil {
		signatures := cache.typeChecker.GetSignaturesOfType(propertyType, checker.SignatureKindCall)
		if len(signatures) > 0 && len(cache.typeChecker.GetPropertiesOfType(propertyType)) == 0 {
			isMethod = true
		}
	}

	memberName := typeid.StableMemberName(cache.typeChecker, symbol.Name)
	member := &reflection.RunType{Name: memberName}
	// Optional because the wire may omit it; NonEnumerable also gates the write on enumerability.
	// typeid.memberID reads the same IsNonEnumerable, so id and projection cannot drift.
	guarded := typeid.IsNonEnumerable(cache.typeChecker, symbol)
	if symbol.Flags&ast.SymbolFlagsOptional != 0 || guarded || typeid.IsTypelessPrivateSymbol(symbol) || typeid.IsSetterOnly(symbol) {
		member.Optional = true
	}
	member.NonEnumerable = guarded
	member.IsSafeName = isSafeName(memberName)
	applyMemberModifiers(member, symbol, asClass)

	// The id must exist before a signature projects: parameters intern under it, so an empty one merges same-named ones.
	structural := fmt.Sprintf("_pr_%s_%s_%d", parent.ID, memberName, index)
	memberID := cache.uniqueDict(structural, cache.opts.hashLength())
	member.ID = memberID

	if isMethod {
		if asClass {
			member.Kind = reflection.KindMethod
			if typeid.IsFunctionField(symbol) {
				member.Flags = append(member.Flags, reflection.FlagField)
			}
		} else {
			member.Kind = reflection.KindMethodSignature
		}
		signatures := cache.typeChecker.GetSignaturesOfType(propertyType, checker.SignatureKindCall)
		cache.projectSignatureInto(signatures[0], member)
	} else {
		if asClass {
			member.Kind = reflection.KindProperty
		} else {
			member.Kind = reflection.KindPropertySignature
		}
		// Twins of the same reads in typeid.memberID, past the method form.
		member.Readonly = member.Readonly || typeid.IsGetterOnly(symbol)
		// Stays a member on encode: missing from the JSON, a decoded plain object fails validation for its own type.
		if typeid.IsAccessorMember(symbol) {
			member.Flags = append(member.Flags, reflection.FlagAccessor)
		}
		if typeid.HasNoUsableSetter(cache.typeChecker, symbol) {
			member.Flags = append(member.Flags, reflection.FlagAccessorNoSetter)
		}
		// Optional already says `undefined`; left in, a circular `next?: Self` would close on a union, not on Self.
		if member.Optional {
			propertyType = typeid.OptionalChildType(cache.typeChecker, propertyType)
		}
		member.Child = cache.Serialize(propertyType)
	}

	cache.intern(structural, memberID)
	cache.putNode(memberID, member)
	parent.Children = append(parent.Children, reflection.NewRef(memberID))
}

func (cache *Cache) projectSignatureInto(signature *checker.Signature, node *reflection.RunType) {
	params := signature.Parameters()
	for i, paramSymbol := range params {
		paramType := cache.typeChecker.GetTypeOfSymbol(paramSymbol)
		// `(...args: [a: A]) => R` and `(a: A) => R` share an id (typeid.signatureID), so both must project the same parameters.
		rest := i == len(params)-1 && signature.HasRestParameter()
		if rest && cache.expandRestTupleParam(paramType, node) {
			continue
		}
		position := i
		parameter := &reflection.RunType{
			Kind:     reflection.KindParameter,
			Name:     paramSymbol.Name,
			Position: &position,
			Optional: typeid.IsOptionalParameter(paramSymbol),
		}
		if rest {
			parameter.Flags = append(parameter.Flags, "rest")
		}
		// Optional already says `undefined`, as in appendProperty and projectTuple.
		if parameter.Optional {
			paramType = typeid.OptionalChildType(cache.typeChecker, paramType)
		}
		parameter.Child = cache.Serialize(paramType)
		applyParameterDefault(parameter, paramSymbol)
		structural := fmt.Sprintf("_pa_%s_%s_%d", node.ID, paramSymbol.Name, i)
		paramID := cache.uniqueDict(structural, cache.opts.hashLength())
		parameter.ID = paramID
		cache.intern(structural, paramID)
		cache.putNode(paramID, parameter)
		node.Parameters = append(node.Parameters, reflection.NewRef(paramID))
	}
	node.Return = cache.Serialize(cache.typeChecker.GetReturnTypeOfSignature(signature))
}

// expandRestTupleParam expands a labeled or empty rest tuple, whose id equals a written `(a: A) => R` or `() => R`.
// Any other keeps its rest parameter: every spelling of an unlabeled tuple's id projects alike.
func (cache *Cache) expandRestTupleParam(paramType *checker.Type, node *reflection.RunType) bool {
	elements, ok := typeid.RestTupleParameters(cache.typeChecker, paramType)
	// TS labels every slot or none, so probing the first element decides.
	if !ok || (len(elements) > 0 && elements[0].Label == "") {
		return false
	}
	for i, element := range elements {
		position := i
		parameter := &reflection.RunType{
			Kind:     reflection.KindParameter,
			Name:     element.Label,
			Position: &position,
			Optional: element.Optional,
			Child:    cache.Serialize(element.Type),
		}
		structural := fmt.Sprintf("_pa_%s_%s_%d", node.ID, element.Label, i)
		paramID := cache.uniqueDict(structural, cache.opts.hashLength())
		parameter.ID = paramID
		cache.intern(structural, paramID)
		cache.putNode(paramID, parameter)
		node.Parameters = append(node.Parameters, reflection.NewRef(paramID))
	}
	return true
}

// ---------------------------------------------------------------------------
// enums
// ---------------------------------------------------------------------------

func (cache *Cache) projectEnum(tsType *checker.Type, node *reflection.RunType) {
	node.Kind = reflection.KindEnum
	symbol := tsType.Symbol()
	if symbol == nil {
		return
	}
	node.TypeName = symbol.Name
	members := typeid.EnumMembers(cache.typeChecker, tsType)
	node.EnumVal = make(map[string]any, len(members))
	node.Values = make([]any, 0, len(members))
	if slices.ContainsFunc(members, typeid.EnumMember.IsRefused) {
		node.RefusedEnum = typeid.EnumKey(tsType, members)
	}
	allString, allNumber := true, true
	for _, member := range members {
		if member.Value == nil {
			continue
		}
		value := enumValue(member.Value)
		node.EnumVal[member.Name] = value
		if !member.IsRefused() {
			node.Values = append(node.Values, value)
		}
		if _, isString := value.(string); isString {
			allNumber = false
		} else {
			allString = false
		}
	}
	switch {
	case len(node.EnumVal) == 0:
		// Nothing for a function to read.
		node.EnumVal, node.Values = nil, nil
	case allString:
		node.IndexT = &reflection.RunType{Kind: reflection.KindString, ID: "_enumIdx_string"}
	case allNumber:
		node.IndexT = &reflection.RunType{Kind: reflection.KindNumber, ID: "_enumIdx_number"}
	default:
		node.IndexT = &reflection.RunType{Kind: reflection.KindUnion, ID: "_enumIdx_mixed"}
	}
}

// RefusedEnumMembers lists the members without a value to check that this program declares, by RunType.RefusedEnum.
func (cache *Cache) RefusedEnumMembers() map[string][]typeid.EnumMember {
	refused := map[string][]typeid.EnumMember{}
	collect := func(computer *typeid.Computer) {
		for key, members := range computer.RefusedMembers() {
			refused[key] = append(refused[key], members...)
		}
	}
	collect(cache.idComputer)
	for _, computer := range cache.foreignComputers {
		collect(computer)
	}
	// The computers come in no fixed order, and the message lists each place.
	for _, members := range refused {
		slices.SortFunc(members, func(left, right typeid.EnumMember) int {
			leftFile, rightFile := ast.GetSourceFileOfNode(left.Declaration).FileName(), ast.GetSourceFileOfNode(right.Declaration).FileName()
			return cmp.Or(cmp.Compare(leftFile, rightFile), left.Declaration.Pos()-right.Declaration.Pos())
		})
	}
	return refused
}

func enumValue(value any) any {
	if text, isString := value.(string); isString {
		return text
	}
	// The checker's number type prints as JavaScript does.
	return parseNumberLiteral(fmt.Sprint(value))
}

func declarationPos(symbol *ast.Symbol) int {
	if symbol == nil || symbol.ValueDeclaration == nil {
		return 0
	}
	return symbol.ValueDeclaration.Pos()
}

// uniqueSymbolDescription extracts the description argument of a `Symbol(<desc>)` call when the type is
// `typeof <const>`, falling back to the binding name for declarations that don't resolve statically.
// Symbol literals are validated by matching runtime `.description`, so the emit needs the constructor's string.
func uniqueSymbolDescription(typeChecker *checker.Checker, tsType *checker.Type) string {
	symbol := tsType.Symbol()
	if symbol == nil {
		return ""
	}
	// The platform's `Symbol.iterator` has no `Symbol()` call to read; "Symbol.iterator" is its runtime description.
	fallback := typeid.UniqueSymbolName(typeChecker, tsType)
	declaration := symbol.ValueDeclaration
	if declaration == nil {
		return fallback
	}
	var initializer *ast.Node
	if declaration.Kind == ast.KindVariableDeclaration {
		variableDecl := declaration.AsVariableDeclaration()
		if variableDecl != nil {
			initializer = variableDecl.Initializer
		}
	}
	if initializer == nil || initializer.Kind != ast.KindCallExpression {
		return fallback
	}
	callExpression := initializer.AsCallExpression()
	if callExpression == nil || callExpression.Arguments == nil {
		// `Symbol()` with no description: returning "" makes the RT compare `v.description === ''`, a known
		// gap, since the real description is undefined.
		return ""
	}
	args := callExpression.Arguments.Nodes
	if len(args) == 0 {
		return ""
	}
	first := args[0]
	if first == nil {
		return ""
	}
	switch first.Kind {
	case ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		return first.Text()
	}
	return fallback
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func isClass(tsType *checker.Type) bool {
	flags := tsType.ObjectFlags()
	if flags&checker.ObjectFlagsClass != 0 {
		return true
	}
	if flags&checker.ObjectFlagsReference != 0 {
		if target := tsType.Target(); target != nil && target.ObjectFlags()&checker.ObjectFlagsClass != 0 {
			return true
		}
	}
	return false
}

func parseNumberLiteral(text string) any {
	if asInt, err := strconv.ParseInt(text, 10, 64); err == nil {
		return asInt
	}
	if asFloat, err := strconv.ParseFloat(text, 64); err == nil {
		return asFloat
	}
	return text
}

// isSafeName reports whether name works with dot access (obj.foo) rather than brackets (obj["weird name"]),
// i.e. `^[a-zA-Z_][a-zA-Z0-9_]*$`. Every name is a string in our wire model, so leading-digit names ("5") are
// rejected: dot access on a numeric-stringified name (`obj.5`) is a JS syntax error anyway.
func isSafeName(name string) bool { return reflection.IsSafeName(name) }

// ─────────────────── cross-site mock-sample reconciliation ───────────────────

// reconcileSamples compares the DECLARED mock-sample pool of a type that just deduped onto an existing entry
// against the pool that entry already carries. Everything reachable here is declared-only: pattern sample
// AUTO-GENERATION is a later pass over interned nodes (resolver.enrichPatternSamples), so no cached pool is
// generated yet. Three outcomes: an entry with no pool ADOPTS the incoming declaration, agreeing pools do
// nothing, and two differing declarations latch a conflict for the resolver to raise.
func (cache *Cache) reconcileSamples(id string, tsType *checker.Type) {
	node := cache.nodes[id]
	if node == nil || node.FormatAnnotation == nil {
		return
	}
	incomingAnnotation := typeid.FormatAnnotationFromType(cache.typeChecker, tsType)
	if incomingAnnotation == nil {
		return
	}
	incoming, hasIncoming := declaredSamples(incomingAnnotation.Params)
	if !hasIncoming {
		return
	}
	kept, hasKept := declaredSamples(node.FormatAnnotation.Params)
	if !hasKept {
		// Absence is not an opinion: the declared pool wins over the pool-less site that was seen first.
		node.FormatAnnotation.Params["mockSamples"] = incomingAnnotation.Params["mockSamples"]
		return
	}
	if sameSamples(kept, incoming) {
		return
	}
	cache.sampleConflicts = append(cache.sampleConflicts, SampleConflict{
		ID:       id,
		Format:   node.FormatAnnotation.Name,
		Kept:     kept,
		Incoming: incoming,
	})
}

// declaredSamples reads a params map's `mockSamples` as a string slice; the second result is false unless the
// declaration is non-empty, the only case worth comparing.
func declaredSamples(params map[string]any) ([]string, bool) {
	raw, ok := params["mockSamples"]
	if !ok {
		return nil, false
	}
	values, ok := raw.([]any)
	if !ok || len(values) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(values))
	for _, value := range values {
		text, ok := value.(string)
		if !ok {
			return nil, false
		}
		out = append(out, text)
	}
	return out, true
}

// sameSamples compares ORDER-SENSITIVELY: the mock generator indexes into the order, so a reorder produces
// different values for the same seed.
func sameSamples(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
