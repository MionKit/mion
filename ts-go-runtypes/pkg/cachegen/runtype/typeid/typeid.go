// Package typeid computes the structural type id from a tsgo *checker.Type: two structurally-equal types
// (identical kind + identical children, regardless of alias name) produce the same string. Atomic kinds are
// `String(kind)`, collections compose `${kind}{c1,c2,…}`, and cyclic clusters are CANONICALIZED
// (canonicalize.go) so the id depends on the type's bisimulation class alone, never on the walk entry point,
// checker node interning or union member order. The output feeds pkg/cachegen/hashid.Dict.Unique,
// which shortens it to the id that travels on the wire.
package typeid

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/bundled"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Computer is the stateful walker; results memoise on the *checker.Type pointer.
type Computer struct {
	typeChecker *checker.Checker
	cache       map[*checker.Type]string
	stack       []walkFrame
	// depth counts the frames of stack that are not unions, see maxWalkDepth.
	depth     int
	lastVisit int
	// openVisits is the visit of each pending type: meeting one again returns a token, or the walk would follow every path.
	openVisits map[*checker.Type]int
	// pending is every type popped with a dangling token, in pop order, until its SCC root pops.
	pending []*checker.Type
	// templating, when non-nil, makes Compute return slot placeholders for in-cluster children (canonicalize.go).
	templating *clusterState
	// equality holds the answers of EqualTypes; asker is set only on the worker of compare (equaltypes.go).
	equality *equality
	asker    *question
	// outlining writes mergeOutline for whatever a tuple merge can give (equaltypes.go).
	outlining bool
	// alias maps a composition spelling (canonicalize.go, ALIAS) to canonical ids, for a container outside the pointer-SCC.
	alias map[string]aliasEntry
	// finished maps a cyclic type's id to its block, for a later cluster that copies it (canonicalize.go).
	finished map[string]finishedBlock
	// depthExceeded latches past maxWalkDepth or maxWalkOps: a sentinel and a diagnostic, not a fatal stack overflow.
	depthExceeded bool
	// depthCulprit is the self-instantiating generic dominating the overflowing path, or "" when no single named type does.
	depthCulprit string
	// walkOps bounds a shallow graph minting a fresh type per query: the depth cap misses it, and it takes exponential time.
	// Seen in tsgo's error-recovered parse of a truncated source.
	walkOps int
	// overrides: base structural key (children's overrides folded, this node's own not yet) → family op key → cfn body hash.
	// Nil = no folding (unit tests, the early override-collection pass).
	overrides map[string]map[string]string
	// Which declaration files the project loads (NotDataBuiltinOf).
	environment Environment
	// Every enum member without a value to check, by EnumKey.
	refusedMembers map[string][]EnumMember
	// visited collects the types of one ComputeVisited call, nil outside of it.
	visited *[]*checker.Type
}

// Environment reports whether the tsconfig loads a declaration file (program.EnvironmentFile); nil is the lib alone.
type Environment func(*ast.SourceFile) bool

// SetEnvironment returns the computer so a constructor call can chain it.
func (computer *Computer) SetEnvironment(environment Environment) *Computer {
	computer.environment = environment
	return computer
}

// New returns a fresh Computer bound to the supplied checker.
func New(typeChecker *checker.Checker) *Computer {
	return NewWithOverrides(typeChecker, nil)
}

// NewWithOverrides returns a Computer that folds the supplied override map (see the `overrides` field) into
// every structural id, once the early override-collection pass has built it.
func NewWithOverrides(typeChecker *checker.Checker, overrides map[string]map[string]string) *Computer {
	return &Computer{typeChecker: typeChecker, cache: make(map[*checker.Type]string), openVisits: make(map[*checker.Type]int), refusedMembers: make(map[string][]EnumMember), overrides: overrides}
}

// maxWalkDepth caps recursion per path: a self-instantiating generic, 64 levels of nesting, a cycle of 65 named types.
// A union is not a level: it never holds another union, and `next: C | null` nests like `next: C`.
const maxWalkDepth = 64

// maxWalkOps caps one top-level walk's TOTAL expansions (see walkOps). A legitimate walk expands each
// distinct node once, so only a walk whose pointers never repeat can reach it, and such a walk never
// terminates usefully. A var, not a const, ONLY so the package's own tests can lower it (export_test.go):
// a fresh-minting graph goes DEEP before it goes wide, so maxWalkDepth always latches first and the ops
// branch is otherwise unreachable from a fixture. Nothing in production ever assigns it.
var maxWalkOps = 1_000_000

// depthSentinel is the deterministic string Compute returns at maxWalkDepth. It never ships as a real id —
// the cache layer detects the depthExceeded flag and diagnoses instead — it only has to be stable so
// sink-less walks stay reproducible.
const depthSentinel = "$depth"

// DepthExceeded reports whether any Compute call hit maxWalkDepth since the last ResetDepthExceeded.
func (computer *Computer) DepthExceeded() bool { return computer.depthExceeded }

// DepthCulprit returns the name of the self-instantiating generic dominating the walk when the depth cap
// latched, or "" when the overflow has no single named cause.
func (computer *Computer) DepthCulprit() string { return computer.depthCulprit }

// ResetDepthExceeded clears the depth-cap latch before a fresh top-level walk.
func (computer *Computer) ResetDepthExceeded() {
	computer.depthExceeded = false
	computer.depthCulprit = ""
	computer.walkOps = 0
}

// ComputeVisited is Compute plus every type it walked for the first time, as written.
func (computer *Computer) ComputeVisited(tsType *checker.Type) (string, []*checker.Type) {
	var visited []*checker.Type
	computer.visited = &visited
	id := computer.Compute(tsType)
	computer.visited = nil
	return id, visited
}

// noteVisited skips the second walk of a cycle (templating): the first noted its types.
func (computer *Computer) noteVisited(tsType *checker.Type) {
	if computer.visited != nil && computer.templating == nil {
		*computer.visited = append(*computer.visited, tsType)
	}
}

// ComputedID is the id a finished walk gave tsType, "" without one.
func (computer *Computer) ComputedID(tsType *checker.Type) string {
	return computer.cache[Readable(computer.typeChecker, tsType)]
}

// Compute returns the structural id of tsType, cached.
func (computer *Computer) Compute(tsType *checker.Type) string {
	if tsType == nil {
		return strconv.Itoa(int(reflection.KindNever))
	}
	// A latched walk is discarded and diagnosed anyway, and composing on is EXPONENTIAL on a fresh-type-minting graph.
	if computer.depthExceeded {
		return depthSentinel
	}
	if readable := Readable(computer.typeChecker, tsType); readable != tsType {
		computer.noteVisited(tsType)
		tsType = readable
	}
	// Checked here to cover every child-resolution site in dispatch and its helpers (canonicalize.go).
	if st := computer.templating; st != nil {
		if slot, ok := st.slotOf[tsType]; ok {
			return slotMark(slot)
		}
	}
	// Cycle before cache: BaseStructuralKey pushes cached nodes, whose final id in place of a back-edge changes its key.
	if index := computer.stackIndex(tsType); index >= 0 {
		return computer.cycleRef(tsType, index)
	}
	if cached, ok := computer.cache[tsType]; ok {
		if computer.templating != nil {
			if _, cyclic := computer.finished[cached]; cyclic {
				return computer.templating.exitMark(cached)
			}
		}
		return cached
	}
	if visit, ok := computer.openVisits[tsType]; ok {
		return computer.openRef(visit)
	}
	// No pointer repeats in a graph that mints fresh types per query (a self-instantiating generic, lib's IteratorObject).
	// maxWalkDepth stops the fatal, uncatchable stack overflow; maxWalkOps a shallow graph that re-expands every subtree.
	computer.walkOps++
	if computer.depth+levelsOf(tsType) > maxWalkDepth || computer.walkOps >= maxWalkOps {
		if !computer.depthExceeded {
			computer.depthExceeded = true
			computer.depthCulprit = computer.classifySpiral()
		}
		return depthSentinel
	}
	computer.noteVisited(tsType)
	computer.pushFrame(tsType)
	base := computer.dispatch(tsType)
	frame := computer.popFrame()
	if !frame.cacheable() {
		// Cycle interior: valid only at this stack position, and the SCC root discards it, so no override fold.
		computer.addPending(tsType, frame.visit)
		return base
	}
	members := computer.takePending(frame.visit)
	if frame.cycleTarget && !computer.depthExceeded {
		// SCC root: canonicalizeCluster replaces the entry-dependent unroll and caches every member.
		return computer.canonicalizeCluster(tsType, members, base).final
	}
	// Alias first: an entry container outside the pointer-SCC must take its bisimilar block's id.
	// The override map is keyed by this base, children's suffixes included, so the own suffix comes after dispatch.
	if entry, ok := computer.alias[base]; ok {
		return computer.commitCache(tsType, entry.final)
	}
	return computer.commitCache(tsType, base+computer.overrideSuffix(base))
}

// commitCache caches the bounded id, EXCEPT while the depth latch is set: an ANCESTOR composes the sentinel into its own
// text, and a later walk would take that `$depth`-poisoned string from the cache as a real id, with no diagnostic.
func (computer *Computer) commitCache(tsType *checker.Type, id string) string {
	id = boundedID(id)
	if !computer.depthExceeded {
		computer.cache[tsType] = id
	}
	return id
}

// maxIDLength is the longest id a parent embeds as text: copies double at every level of a type that repeats inside itself.
// A var only so a test can lower it.
var maxIDLength = 64 * 1024

func boundedID(id string) string {
	if len(id) <= maxIDLength {
		return id
	}
	return digestID(id)
}

// digestID starts with a byte no spelled id starts with, so the two never collide.
func digestID(spelling string) string {
	digest := sha256.Sum256([]byte(spelling))
	return "#" + hex.EncodeToString(digest[:])
}

func (computer *Computer) stackIndex(tsType *checker.Type) int {
	for i := len(computer.stack) - 1; i >= 0; i-- {
		if computer.stack[i].tsType == tsType {
			return i
		}
	}
	return -1
}

// walkFrame is one open type of the walk.
type walkFrame struct {
	tsType *checker.Type
	// visit is the order in which this computer opened the frame.
	visit int
	// lowlink is the earliest visit a cycle token minted inside the frame reaches (its own when none).
	lowlink int
	// cycleTarget: a back-edge targets the frame. The lowlink cannot tell: a direct self-loop's token lowers nothing.
	cycleTarget bool
}

// cacheable is false when a token dangles ABOVE the frame: its relative depth would be wrong on a cache hit elsewhere.
// Cacheable and a cycleTarget is an SCC root, the canonicalization trigger.
func (frame walkFrame) cacheable() bool { return frame.lowlink >= frame.visit }

func (computer *Computer) pushFrame(tsType *checker.Type) {
	computer.lastVisit++
	computer.depth += levelsOf(tsType)
	computer.stack = append(computer.stack, walkFrame{tsType: tsType, visit: computer.lastVisit, lowlink: computer.lastVisit})
}

// popFrame passes on only a still-dangling token: one for a cycle closed here would needlessly stop the parent caching.
func (computer *Computer) popFrame() walkFrame {
	top := len(computer.stack) - 1
	frame := computer.stack[top]
	computer.stack = computer.stack[:top]
	computer.depth -= levelsOf(frame.tsType)
	if !frame.cacheable() {
		computer.lowerLink(frame.lowlink)
	}
	return frame
}

func levelsOf(tsType *checker.Type) int {
	if tsType.Flags()&checker.TypeFlagsUnion != 0 {
		return 0
	}
	return 1
}

// lowerLink records on the top frame that text composed inside it reaches back to visit.
func (computer *Computer) lowerLink(visit int) {
	if top := len(computer.stack) - 1; top >= 0 {
		computer.stack[top].lowlink = min(computer.stack[top].lowlink, visit)
	}
}

func (computer *Computer) addPending(tsType *checker.Type, visit int) {
	computer.pending = append(computer.pending, tsType)
	computer.openVisits[tsType] = visit
}

// takePending closes the cluster of a cacheable frame: the pending types opened after it. Also on a depth-capped walk,
// or its types would stay open for the next one.
func (computer *Computer) takePending(visit int) []*checker.Type {
	cut := len(computer.pending)
	for cut > 0 && computer.openVisits[computer.pending[cut-1]] > visit {
		cut--
	}
	members := computer.pending[cut:]
	computer.pending = computer.pending[:cut]
	for _, member := range members {
		delete(computer.openVisits, member)
	}
	return members
}

// classifySpiral names the type whose instantiations dominate the overflowing stack: a SELF-INSTANTIATING GENERIC, where
// every level is a fresh *checker.Type of one declaration, so the pointer cycle guard never closes. Frames bucket by
// symbol, alias symbol first, since an alias instantiation's own symbol is the anonymous literal.
// Runs only past the cap, so it cannot misclassify a working type.
func (computer *Computer) classifySpiral() string {
	counts := map[*ast.Symbol]int{}
	names := map[*ast.Symbol]string{}
	for _, frame := range computer.stack {
		symbol, name := spiralIdentity(frame.tsType)
		if symbol == nil {
			continue
		}
		counts[symbol]++
		names[symbol] = name
	}
	var best *ast.Symbol
	bestCount := 0
	for symbol, count := range counts {
		if count > bestCount {
			best, bestCount = symbol, count
		}
	}
	// A handful of same-symbol frames is normal composition; a dominating symbol on a CAPPED stack is the
	// spiral. 8 sits far above any terminating same-symbol nesting that could share one active path.
	if bestCount >= 8 {
		return names[best]
	}
	return ""
}

// bundledLibPrefix is the directory the bundled tsgo standard library lives in. Membership of that
// directory is the only trustworthy "this is a lib file" test: a basename check alone also matches a
// consumer's own `src/lib.d.ts`, and telling that author "this is not a problem in your code" about a type
// they wrote is worse than saying nothing. A var, not a const, so the package's own tests can stage a lib
// file (export_test.go); nothing in production ever assigns it.
var bundledLibPrefix = tspath.NormalizePath(bundled.LibPath())

// spiralIdentity buckets a stack frame for spiral classification: the alias symbol when the type came from
// a named alias instantiation, else the type's own symbol. Internal/anonymous names identify nothing.
func spiralIdentity(tsType *checker.Type) (*ast.Symbol, string) {
	if alias := checker.Type_alias(tsType); alias != nil {
		if symbol := alias.Symbol(); symbol != nil && userVisibleName(symbol.Name) {
			return symbol, symbol.Name
		}
	}
	if symbol := tsType.Symbol(); symbol != nil && userVisibleName(symbol.Name) {
		return symbol, symbol.Name
	}
	return nil, ""
}

// userVisibleName rejects tsgo-internal symbol names (late-bound 0xFE prefix,
// "__type"/"__object" anonymous literals) that would make a useless culprit.
func userVisibleName(name string) bool {
	return name != "" && name[0] != 0xFE && !strings.HasPrefix(name, "__")
}

// openRef stands for a pending type. The visit keeps two of them apart where dispatch compares texts.
func (computer *Computer) openRef(visit int) string {
	computer.lowerLink(visit)
	return "$open_" + strconv.Itoa(visit)
}

func (computer *Computer) cycleRef(tsType *checker.Type, index int) string {
	kind := KindOf(computer.typeChecker, tsType)
	// Depth RELATIVE to the target, NOT the absolute stack index, which depends on where the walk enters the cycle: a
	// type-first recursive type and an equivalent value-first `Recursive<Body>` must get one id.
	// The token is BARE: raw text holding one never survives the SCC root's pop, and a composition delimiter or the end
	// always follows it, so `$30_2` cannot prefix-collide with `$30_21`.
	relDepth := len(computer.stack) - index
	// Lives here, not in Compute, so BaseStructuralKey's cycle path registers both too.
	computer.lowerLink(computer.stack[index].visit)
	computer.stack[index].cycleTarget = true
	return "$" + strconv.Itoa(int(kind)) + "_" + strconv.Itoa(relDepth)
}

//mion:kind-subset
func (computer *Computer) dispatch(tsType *checker.Type) string {
	if computer.outlining && (tsType.Flags()&checker.TypeFlagsNever != 0 || checker.IsTupleType(tsType)) {
		return mergeOutline
	}
	kind := KindOf(computer.typeChecker, tsType)
	flags := tsType.Flags()

	// Before the literals: a NaN member is a number literal to TypeScript.
	if kind == reflection.KindEnum {
		return strconv.Itoa(int(kind)) + ":" + computer.lit(computer.enumKey(tsType))
	}

	if flags&checker.TypeFlagsStringLiteral != 0 ||
		flags&checker.TypeFlagsNumberLiteral != 0 ||
		flags&checker.TypeFlagsBooleanLiteral != 0 ||
		flags&checker.TypeFlagsBigIntLiteral != 0 {
		return strconv.Itoa(int(kind)) + ":" + computer.lit(LiteralString(tsType, computer.typeChecker))
	}

	// A literal kind in the reflection model, but not a `*Literal` flag in tsgo.
	if flags&checker.TypeFlagsUniqueESSymbol != 0 {
		return strconv.Itoa(int(kind)) + ":sym:" + computer.lit(UniqueSymbolName(computer.typeChecker, tsType))
	}

	switch kind {
	case reflection.KindAny, reflection.KindUnknown, reflection.KindNever, reflection.KindVoid,
		reflection.KindNull, reflection.KindUndefined,
		reflection.KindString, reflection.KindNumber, reflection.KindBoolean,
		reflection.KindBigInt, reflection.KindSymbol, reflection.KindObject,
		reflection.KindRegexp:
		return strconv.Itoa(int(kind))
	}

	// Text pieces are quoted, so a piece spelling `|` cannot merge two patterns into one id.
	if flags&checker.TypeFlagsTemplateLiteral != 0 {
		tpl := tsType.AsTemplateLiteralType()
		if tpl != nil {
			texts := tpl.Texts()
			spanIDs := computer.childIDs(tpl.Types())
			var b strings.Builder
			b.WriteString(strconv.Itoa(int(reflection.KindTemplateLiteral)))
			b.WriteString(":tl:")
			for i, text := range texts {
				if i > 0 {
					b.WriteByte('|')
				}
				b.WriteString(computer.lit(strconv.Quote(text)))
			}
			b.WriteByte('#')
			for i, id := range spanIDs {
				if i > 0 {
					b.WriteByte(',')
				}
				b.WriteString(id)
			}
			return b.String()
		}
	}

	if flags&checker.TypeFlagsUnion != 0 {
		// Sorted, as tsgo may order `union([...])` and the written `A | B` differently.
		// Runtime member precedence comes from node.Children (union_safeorder.go), not from this id.
		members := tsType.Distributed()
		unionIDs := computer.childIDs(members)
		return collectionJoined(int(kind), computer.sortedJoin(unionIDs), false)
	}
	if flags&checker.TypeFlagsIntersection != 0 {
		return computer.collapsedIntersectionID(tsType)
	}

	if flags&checker.TypeFlagsObject != 0 {
		return computer.objectID(tsType) + computer.ownRulesKey(tsType)
	}

	return strconv.Itoa(int(kind))
}

// tupleID folds in the flags, or `[number, ...string[]]` and `[number, string]` would share one validator.
// Labels too: the shared node carries them, and frameworks read handler param names from `Parameters<H>`.
// labelOverride (the lifted `__rtLabels`, one per element) gives the value-first form the labeled tuple's id.
func (computer *Computer) tupleID(tsType *checker.Type, labelOverride []string) string {
	typeArguments := computer.typeChecker.GetTypeArguments(tsType)
	elementInfos := tsType.TargetTupleType().ElementInfos()
	ids := make([]string, 0, len(typeArguments))
	for i, typeArgument := range typeArguments {
		optional, rest, variadic := false, false, false
		label := ""
		if i < len(elementInfos) {
			elementFlags := elementInfos[i].TupleElementFlags()
			optional = elementFlags&checker.ElementFlagsOptional != 0
			rest = elementFlags&checker.ElementFlagsRest != 0
			variadic = elementFlags&checker.ElementFlagsVariadic != 0
			label = TupleElementLabel(elementInfos[i])
		}
		if i < len(labelOverride) {
			label = labelOverride[i]
		}
		// Stripped of `undefined` as serialize.go's projectTuple does, so the slot id matches the node.
		// The `?` keeps `[T, U?]` and `[T, U]` apart; rest takes `...`, so variadic needs a marker of its own.
		if optional {
			typeArgument = OptionalChildType(computer.typeChecker, typeArgument)
		}
		child := computer.Compute(typeArgument)
		if optional {
			child += "?"
		}
		if rest {
			child += "..."
		}
		if variadic {
			child += "#variadic"
		}
		if label != "" {
			child = computer.lit(label) + ":" + child
		}
		ids = append(ids, child)
	}
	return collectionID(int(reflection.KindTuple), ids, true) + readonlyBit(IsReadonlyCollection(computer.typeChecker, tsType))
}

func (computer *Computer) objectID(tsType *checker.Type) string {
	if checker.IsTupleType(tsType) {
		return computer.tupleID(tsType, nil)
	}

	// Array. GetTypeArguments only works on TypeReference targets — an array-LIKE mapped hybrid (a mapped
	// type over `T[] & {brand}`) passes IsArrayLikeType with no reference target and would segfault the
	// checker, so gate on the Reference flag and let non-references fall through to the member walks.
	if computer.typeChecker.IsArrayLikeType(tsType) && tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
		typeArguments := computer.typeChecker.GetTypeArguments(tsType)
		if len(typeArguments) > 0 {
			child := computer.Compute(typeArguments[0])
			return memberID(int(reflection.KindArray), "0", false, child) + readonlyBit(IsReadonlyCollection(computer.typeChecker, tsType))
		}
	}

	// Promise and PromiseLike — see reflection.PromiseGlobals.
	if IsNativePromise(computer.typeChecker, tsType) {
		typeArguments := computer.typeChecker.GetTypeArguments(tsType)
		if len(typeArguments) > 0 {
			child := computer.Compute(typeArguments[0])
			return memberID(int(reflection.KindPromise), "0", false, child)
		}
	}

	// Builtin Temporal types (Temporal.PlainDate, …): their structural id is the SubKind prefix, same scheme
	// as Date. Namespace-qualified detection keeps a user `PlainDate` distinct. Checked before the
	// Date/Map/Set switch since Temporal types are namespace members, not top-level.
	if info, ok := TemporalInfoForType(computer.typeChecker, tsType); ok {
		return strconv.Itoa(int(info.SubKind))
	}

	// Checked before NotDataBuiltinOf, which would otherwise take the lib.dom URL whole as non-data.
	if IsNativeUrl(computer.typeChecker, tsType) {
		return strconv.Itoa(int(reflection.SubKindUrl))
	}

	// Built-in classes — Date / Map / Set — get their own subKind id: the numeric prefix is the SubKind
	// (2001 / 2002 / 2003), not KindClass.
	if symbol := tsType.Symbol(); symbol != nil {
		className, readonly := NativeClassName(computer.typeChecker, tsType)
		switch className {
		case "Date":
			return strconv.Itoa(int(reflection.SubKindDate))
		case "Map":
			if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
				typeArguments := computer.typeChecker.GetTypeArguments(tsType)
				if len(typeArguments) == 2 {
					return strconv.Itoa(int(reflection.SubKindMap)) + "{" +
						strconv.Itoa(int(reflection.SubKindMapKey)) + ":" + computer.Compute(typeArguments[0]) + "," +
						strconv.Itoa(int(reflection.SubKindMapValue)) + ":" + computer.Compute(typeArguments[1]) + "}" + readonlyBit(readonly)
				}
			}
			return strconv.Itoa(int(reflection.SubKindMap))
		case "Set":
			if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
				typeArguments := computer.typeChecker.GetTypeArguments(tsType)
				if len(typeArguments) == 1 {
					return strconv.Itoa(int(reflection.SubKindSet)) + "{" +
						strconv.Itoa(int(reflection.SubKindSetItem)) + ":" + computer.Compute(typeArguments[0]) + "}" + readonlyBit(readonly)
				}
			}
			return strconv.Itoa(int(reflection.SubKindSet))
		}
	}
	// Id: the `subKind || kind` prefix, the type's name and arguments, never its members; in lockstep with projectClass.
	// Members made ids unstable: `subarray()` gives a cycle token or a fresh instantiation, by how it was reached.
	// The type's own name, not the matched base's, keeps two `Uint8Array` subclasses apart; classRef uses the base's.
	if _, ok := NotDataBuiltinOf(computer.typeChecker, computer.environment, tsType); ok {
		id := strconv.Itoa(int(reflection.SubKindNonSerializable))
		if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
			if typeArguments := computer.typeChecker.GetTypeArguments(tsType); len(typeArguments) > 0 {
				// Positional, not sorted — argument ORDER is part of the type.
				id = collectionJoined(int(reflection.SubKindNonSerializable),
					strings.Join(computer.childIDs(typeArguments), ","), false)
			}
		}
		// Same `#name` suffix convention as the class branch below: outside the `{…}` group so it cannot be
		// mistaken for a member.
		name := ""
		if symbol := tsType.Symbol(); symbol != nil {
			name = symbol.Name
		}
		return id + "#" + computer.lit(name)
	}
	if isClass(tsType) {
		// Generic user class — property ids (sorted for determinism) PLUS the class name. Unlike an interface or
		// object literal (pure structural data, name irrelevant), a class routes reconstruction through the
		// name-keyed class-serializer registry, so two structurally-identical classes with different names must
		// NOT share a structural id: they would collapse to one cache entry that bakes in a single name and
		// mis-routes the other's (de)serialization, and in a union both members become one node the `rt$classID`
		// discriminant can't tell apart. Anonymous classes (TS internal symbol name, 0xFE prefix) are never
		// registered, so they keep the nameless structural id.
		ids := computer.memberIDs(tsType, true)
		id := collectionJoined(int(reflection.KindClass), computer.sortedJoin(ids), false) + computer.privateFieldsBit(tsType)
		// Append the class name OUTSIDE the `{…}` member group: a bare `name:` token inside could collide with a
		// property literally named `name`, and `#` never appears in a member id.
		if symbol := tsType.Symbol(); symbol != nil && symbol.Name != "" && symbol.Name[0] != 0xFE {
			id += "#" + computer.lit(symbol.Name)
		}
		return id
	}

	// Free function — bare callable with no own properties. The full signature shape has to be encoded, or
	// every function in the program would collide on a single structural id (and dedup to one cache entry).
	callSignatures := computer.typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall)
	properties := computer.typeChecker.GetPropertiesOfType(tsType)
	if len(callSignatures) > 0 && len(properties) == 0 {
		return computer.signatureID(callSignatures[0], reflection.KindFunction, "")
	}

	ids := computer.memberIDs(tsType, false)
	if len(callSignatures) > 0 {
		for _, signature := range callSignatures {
			ids = append(ids, computer.signatureID(signature, reflection.KindCallSignature, ""))
		}
	}
	return collectionJoined(int(reflection.KindObjectLiteral), computer.sortedJoin(ids), false)
}

// memberIDs is UNSORTED: callers use sortedJoin, as template walks sort only at emission (see canonicalize.go).
func (computer *Computer) memberIDs(tsType *checker.Type, asClass bool) []string {
	properties, _ := IntersectionProperties(computer.typeChecker, tsType)
	out := make([]string, 0, len(properties))
	for _, propertySymbol := range properties {
		// Sentinels fold in as a format key / slot fold, never as members. Twin of serialize.go's projectMembersInto skip.
		if IsSentinelPropName(propertySymbol.Name) {
			continue
		}
		// Twin of the projection skip: a `#name` field folds in once, as the class's privateFieldsBit.
		if checker.IsPrivateIdentifierSymbol(propertySymbol) {
			continue
		}
		out = append(out, computer.memberID(propertySymbol, asClass))
	}
	var valueOfKey map[string]*checker.Type
	indexInfos := computer.typeChecker.GetIndexInfosOfType(tsType)
	if len(indexInfos) > 1 {
		valueOfKey = map[string]*checker.Type{}
	}
	for _, indexInfo := range indexInfos {
		keyID := computer.Compute(IndexKey(computer.typeChecker, indexInfo.KeyType()))
		valueID := computer.Compute(indexInfo.ValueType())
		// One key id with two values is a build error: the id holds the written keys, so each error names its own.
		if other, repeated := valueOfKey[keyID]; repeated && !computer.outlining && !computer.EqualTypes(other, indexInfo.ValueType()) {
			for _, info := range indexInfos {
				out = append(out, computer.lit(strconv.Quote(computer.typeChecker.TypeToString(info.KeyType()))))
			}
		}
		if valueOfKey != nil {
			valueOfKey[keyID] = indexInfo.ValueType()
		}
		out = append(out, strconv.Itoa(int(reflection.KindIndexSignature))+":"+keyID+":"+valueID+readonlyBit(indexInfo.IsReadonly()))
	}
	return out
}

func (computer *Computer) memberID(symbol *ast.Symbol, asClass bool) string {
	propertyType := computer.typeChecker.GetTypeOfSymbol(symbol)
	memberName := computer.lit(strconv.Quote(StableMemberName(computer.typeChecker, symbol.Name)))
	// Guarded means optional, as the wire may omit it; serialize.go's appendProperty does the same.
	// `#ne` keeps it apart from a declared-optional one: enumerability check vs `!== undefined`.
	guarded := IsNonEnumerable(computer.typeChecker, symbol)
	optional := symbol.Flags&ast.SymbolFlagsOptional != 0 || guarded || IsTypelessPrivateSymbol(symbol) || IsSetterOnly(symbol)
	// Readonly splits the id: readonly twins must not share a cache slot.
	// Mirrors modifiers.go:applyMemberModifiers: on mapped / synthetic symbols the AST lies about readonly.
	var readonly bool
	if symbol.CheckFlags&checkFlagsSynthOrMapped != 0 {
		readonly = symbol.CheckFlags&ast.CheckFlagsReadonly != 0
	} else {
		if symbol.CheckFlags&ast.CheckFlagsReadonly != 0 {
			readonly = true
		}
		if !readonly {
			for _, declaration := range symbol.Declarations {
				if declaration == nil {
					continue
				}
				if ast.GetCombinedModifierFlags(declaration)&ast.ModifierFlagsReadonly != 0 {
					readonly = true
					break
				}
			}
		}
	}

	if propertyType != nil {
		signatures := computer.typeChecker.GetSignaturesOfType(propertyType, checker.SignatureKindCall)
		if len(signatures) > 0 && len(computer.typeChecker.GetPropertiesOfType(propertyType)) == 0 {
			kind := reflection.KindMethodSignature
			if asClass {
				kind = reflection.KindMethod
			}
			return computer.signatureID(signatures[0], kind, memberName) + optBit(optional) + readonlyBit(readonly) + guardedBit(guarded) + fieldBit(asClass && IsFunctionField(symbol))
		}
	}

	kind := reflection.KindPropertySignature
	if asClass {
		kind = reflection.KindProperty
	}
	// Past the method form: a getter of a function is a method, and a method cannot spell `readonly`.
	readonly = readonly || IsGetterOnly(symbol)
	// Without this, as in appendProperty, a recursive optional's back-edge differs between type-first and value-first.
	if optional {
		propertyType = OptionalChildType(computer.typeChecker, propertyType)
	}
	child := computer.Compute(propertyType)
	return memberID(int(kind), memberName, optional, child) + readonlyBit(readonly) + guardedBit(guarded) +
		accessorBit(IsAccessorMember(symbol), HasNoUsableSetter(computer.typeChecker, symbol))
}

// accessorDeclarations reads declarations because a mapped copy keeps those but not the symbol's accessor flag.
// One in an object literal is skipped: there `get` makes an own key, which is plain data.
func accessorDeclarations(symbol *ast.Symbol) (getter, setter *ast.Node) {
	if symbol == nil {
		return nil, nil
	}
	for _, declaration := range symbol.Declarations {
		if declaration == nil || (declaration.Parent != nil && declaration.Parent.Kind == ast.KindObjectLiteralExpression) {
			continue
		}
		switch declaration.Kind {
		case ast.KindGetAccessor:
			getter = declaration
		case ast.KindSetAccessor:
			setter = declaration
		}
	}
	return getter, setter
}

// checkFlagsSynthOrMapped marks a symbol the checker built, whose declarations no longer answer for it.
const checkFlagsSynthOrMapped = ast.CheckFlagsMapped | ast.CheckFlagsSyntheticProperty | ast.CheckFlagsSyntheticMethod

// IsAccessorMember reports get / set or auto `accessor x`, a pair with hidden storage; shared so id and flag cannot drift.
// Tags keep a printed declaration's id: `get` / `set` cannot spell optional, a readonly pair or a setter of another type.
func IsAccessorMember(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	getter, setter := accessorDeclarations(symbol)
	return getter != nil || setter != nil || slices.ContainsFunc(symbol.Declarations, isAutoAccessor) ||
		hasAccessorTag(symbol, reflection.FlagAccessor) || hasAccessorTag(symbol, reflection.FlagAccessorNoSetter)
}

func isAutoAccessor(declaration *ast.Node) bool {
	return declaration != nil && ast.IsAutoAccessorPropertyDeclaration(declaration)
}

// hasAccessorTag reads a printed member's tag; a real class field holds its own value whatever its doc comment says.
func hasAccessorTag(symbol *ast.Symbol, name string) bool {
	isField := func(declaration *ast.Node) bool {
		return declaration != nil && declaration.Kind == ast.KindPropertyDeclaration && declaration.Flags&ast.NodeFlagsAmbient == 0
	}
	return !slices.ContainsFunc(symbol.Declarations, isField) && hasJSDocTag(symbol, name)
}

// IsGetterOnly reports a member TypeScript reads as readonly; on a mapped or merged copy the checker already decided.
func IsGetterOnly(symbol *ast.Symbol) bool {
	if symbol != nil && symbol.CheckFlags&checkFlagsSynthOrMapped != 0 {
		return false
	}
	getter, setter := accessorDeclarations(symbol)
	return getter != nil && setter == nil
}

// IsSetterOnly reports a member with nothing to read, so a real instance reads undefined whatever its type says.
func IsSetterOnly(symbol *ast.Symbol) bool {
	getter, setter := accessorDeclarations(symbol)
	return getter == nil && setter != nil
}

// HasNoUsableSetter reports getter-only, setter-only and a setter refusing the getter's type: no function may write those.
// A setter-only value cannot be read back, so no check covers it; the getter's type is the only one the wire holds.
func HasNoUsableSetter(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if symbol != nil && hasAccessorTag(symbol, reflection.FlagAccessorNoSetter) {
		return true
	}
	getter, setter := accessorDeclarations(symbol)
	if getter == nil {
		return setter != nil
	}
	if setter == nil {
		return true
	}
	parameters := setter.Parameters()
	if getter.Type() == nil || len(parameters) == 0 || parameters[0].Type() == nil {
		return false
	}
	return !checker.Checker_isTypeAssignableTo(typeChecker, typeChecker.GetTypeFromTypeNode(getter.Type()), typeChecker.GetTypeFromTypeNode(parameters[0].Type()))
}

// IsFunctionField reports a member declared as a property (`fn = () => 1`, a parameter property), not a method.
func IsFunctionField(symbol *ast.Symbol) bool {
	return symbol != nil && symbol.Flags&ast.SymbolFlagsProperty != 0
}

// accessorBit keeps a getter apart from a same-typed data property, and a no-write member apart from a writable one.
func accessorBit(accessor, noSetter bool) string {
	switch {
	case noSetter:
		return "#acn"
	case accessor:
		return "#acc"
	}
	return ""
}

// fieldBit keeps a function-typed field apart from a method: the field is an own value, the method sits on the prototype.
func fieldBit(field bool) string {
	if field {
		return "#fld"
	}
	return ""
}

// privateFieldsBit marks a class with `#name` fields, whose members list leaves them out.
func (computer *Computer) privateFieldsBit(tsType *checker.Type) string {
	for _, propertySymbol := range computer.typeChecker.GetPropertiesOfType(tsType) {
		if checker.IsPrivateIdentifierSymbol(propertySymbol) {
			return "#pf"
		}
	}
	return ""
}

func readonlyBit(readonly bool) string {
	if readonly {
		return "#ro"
	}
	return ""
}

// guardedBit folds the non-enumerable-guard flag (IsNonEnumerable) into the structural id so a guarded
// member gets a distinct id from an unguarded twin: the runtime serialization differs (enumerability-gated
// write) and the per-ID noop memo keys on this id. Appended after readonlyBit; `#` never appears in a
// member name, so the suffix can't collide.
func guardedBit(guarded bool) string {
	if guarded {
		return "#ne"
	}
	return ""
}

func (computer *Computer) signatureID(signature *checker.Signature, kind reflection.ReflectionKind, name string) string {
	params := signature.Parameters()
	parts := make([]string, 0, len(params)+1)
	position := 0
	// Names fold in (`18{0:a|<child>,…}`), as tuple labels do: the shared parameter nodes carry them.
	// A fixed rest tuple expands into its elements, so the value-first `(...args: [a: A, b: B])` matches `(a: A, b: B)`.
	// Unlabeled, it matches only other unlabeled forms: sound, just less dedup.
	for i, paramSymbol := range params {
		paramType := computer.typeChecker.GetTypeOfSymbol(paramSymbol)
		rest := i == len(params)-1 && signature.HasRestParameter()
		if rest {
			if parameters, ok := RestTupleParameters(computer.typeChecker, paramType); ok {
				for _, parameter := range parameters {
					parts = append(parts, memberID(int(reflection.KindParameter), paramNameSlot(position, computer.lit(parameter.Label)), parameter.Optional, computer.Compute(parameter.Type)))
					position++
				}
				continue
			}
		}
		optional := IsOptionalParameter(paramSymbol)
		// Stripped of `undefined` as serialize.go's projectSignatureInto does, so the param id matches the node.
		if optional {
			paramType = OptionalChildType(computer.typeChecker, paramType)
		}
		child := computer.Compute(paramType)
		if rest {
			child += "..."
		}
		parts = append(parts, memberID(int(reflection.KindParameter), paramNameSlot(position, computer.lit(paramSymbol.Name)), optional, child))
		position++
	}
	parts = append(parts, "->"+computer.Compute(computer.typeChecker.GetReturnTypeOfSignature(signature)))
	body := "{" + strings.Join(parts, ",") + "}"
	if name != "" {
		return strconv.Itoa(int(kind)) + name + body
	}
	return strconv.Itoa(int(kind)) + body
}

// paramNameSlot renders a signature parameter's member-name slot: the position, plus `:<name>` when the
// parameter has a declared name. Position stays first so unlabeled value-first expansions keep their
// historical `18{0|…}` shape and ordering is explicit in the id.
func paramNameSlot(position int, name string) string {
	if name == "" {
		return strconv.Itoa(position)
	}
	return strconv.Itoa(position) + ":" + name
}

// TupleParameter is one element of a rest tuple, read as the parameter it stands for. Label is "" when unlabeled.
type TupleParameter struct {
	Type     *checker.Type
	Label    string
	Optional bool
}

// RestTupleParameters reads `...args: [a: A, b?: B]` as `a: A, b?: B`; ok is false for a real rest parameter.
// The labels of a `__rtLabels` carrier win.
func RestTupleParameters(typeChecker *checker.Checker, paramType *checker.Type) ([]TupleParameter, bool) {
	tupleType, labels := paramType, []string(nil)
	if !checker.IsTupleType(tupleType) {
		var ok bool
		if tupleType, labels, ok = SplitLabeledTupleIntersection(typeChecker, paramType); !ok {
			return nil, false
		}
	}
	typeArguments := typeChecker.GetTypeArguments(tupleType)
	parameters := make([]TupleParameter, 0, len(typeArguments))
	for i, info := range tupleType.TargetTupleType().ElementInfos() {
		flags := info.TupleElementFlags()
		if flags&(checker.ElementFlagsRest|checker.ElementFlagsVariadic) != 0 {
			return nil, false
		}
		parameter := TupleParameter{Type: typeArguments[i], Label: TupleElementLabel(info), Optional: flags&checker.ElementFlagsOptional != 0}
		if i < len(labels) {
			parameter.Label = labels[i]
		}
		if parameter.Optional {
			parameter.Type = OptionalChildType(typeChecker, parameter.Type)
		}
		parameters = append(parameters, parameter)
	}
	return parameters, true
}

// TupleElementLabel extracts a tuple element's declared label (`[s: string]` → "s"), or "" when unlabeled.
// The label lives on the labeled Parameter / NamedTupleMember AST node's inner binding name — mirrors
// serialize.go:projectTuple and the tsgo checker's getTupleElementLabel. Exported for the serialize side's
// rest-tuple parameter expansion, whose label reads must match this fold exactly.
func TupleElementLabel(info checker.TupleElementInfo) string {
	labelDecl := info.LabeledDeclaration()
	if labelDecl == nil {
		return ""
	}
	nameNode := labelDecl.Name()
	if nameNode == nil {
		return ""
	}
	return nameNode.Text()
}

// IsReadonlyCollection is shared by the projection and the id, so readonly never shares a node with its mutable twin.
func IsReadonlyCollection(typeChecker *checker.Checker, tsType *checker.Type) bool {
	if tsType == nil || tsType.ObjectFlags()&checker.ObjectFlagsReference == 0 {
		return false
	}
	if checker.IsTupleType(tsType) {
		return tsType.TargetTupleType().IsReadonly()
	}
	// IsArrayType holds only for the global Array / ReadonlyArray, so a local `ReadonlyArray` interface is not one.
	return typeChecker.IsArrayType(tsType) && tsType.Target().Symbol().Name == "ReadonlyArray"
}

// AllReadonlyCollections reports a tuple merge readonly only when every member is, as in TypeScript.
func AllReadonlyCollections(typeChecker *checker.Checker, members []*checker.Type) bool {
	for _, member := range members {
		if !IsReadonlyCollection(typeChecker, member) {
			return false
		}
	}
	return len(members) > 0
}

// NonEnumerableTagName is the JSDoc tag (`@nonEnumerable`) a user writes to mark a property whose runtime
// own-descriptor is non-enumerable — the type-aware bridge for a descriptor TS can't express (it models
// only readonly / `?`). Exported so the resolver's syntactic data-non-enumerable-required lint walk matches the exact tag this
// predicate reads.
const NonEnumerableTagName = "nonEnumerable"

// IsNonEnumerable reports whether a class/interface member symbol must have its by-name serialization
// gated by a runtime own-enumerability check (`Object.prototype.propertyIsEnumerable.call(v, 'k')`). Two
// cases, and BOTH require the member to be OPTIONAL in its declared type:
//
//  1. it is INHERITED from a default-lib GLOBAL type (every declaration sits inside an `interface`/`class`
//     in a lib file). Its runtime descriptor is non-enumerable (Error's `stack?` / `cause?`), so
//     materializing it by name would put data on the wire that native `JSON.stringify` omits — for a user
//     error class that means server stack traces leak by default. A subclass that REDECLARES it as its own
//     data prop (a declaration OUTSIDE a lib file) owns it and is not guarded.
//  2. it is tagged `@nonEnumerable` in JSDoc. A required tagged member is NOT guarded (the tag is ignored)
//     and the `data-non-enumerable-required` lint rule tells the user to make it optional.
//
// The shared OPTIONAL requirement gives the invariant GUARDED ⇒ OPTIONAL-in-type, which makes `DataOnly<T>`
// sound by construction: a REQUIRED global-inherited member (Error's `name` / `message`) is always
// serialized, so the decoder's return type never over-promises a prop the wire can omit. Exported because
// the projection (serialize.go / modifiers.go) and the structural id (memberID above) MUST apply the same
// predicate or id and projection drift.
func IsNonEnumerable(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	if !isOptionalSymbol(symbol) {
		return false
	}
	return isDefaultLibGlobalMember(typeChecker, symbol) || hasJSDocTag(symbol, NonEnumerableTagName)
}

// IsTypelessPrivateSymbol reports a member whose every declaration is an ambient typeless `private`, as plain tsc emits.
// Field and method look alike there, so serialize.go and memberID read it as optional; the resolver reports marker-untyped-private-member.
func IsTypelessPrivateSymbol(symbol *ast.Symbol) bool {
	if symbol == nil || len(symbol.Declarations) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations {
		if !IsTypelessPrivateMember(declaration) {
			return false
		}
	}
	return true
}

// IsTypelessPrivateMember is IsTypelessPrivateSymbol for one declaration.
func IsTypelessPrivateMember(declaration *ast.Node) bool {
	if declaration == nil || declaration.Flags&ast.NodeFlagsAmbient == 0 || ast.GetCombinedModifierFlags(declaration)&ast.ModifierFlagsPrivate == 0 {
		return false
	}
	switch declaration.Kind {
	case ast.KindPropertyDeclaration:
		property := declaration.AsPropertyDeclaration()
		return property.Type == nil && property.Initializer == nil
	case ast.KindGetAccessor:
		return declaration.Type() == nil
	case ast.KindSetAccessor:
		parameters := declaration.Parameters()
		return len(parameters) == 0 || parameters[0].Type() == nil
	}
	return false
}

// isOptionalSymbol reports whether a property symbol is optional (`?`) in its declared type — the same flag
// serialize.go / memberID read for the `optional` bit. Guarding is gated on it so the guard never makes a
// REQUIRED prop absent from the wire (which would break DataOnly<T>).
func isOptionalSymbol(symbol *ast.Symbol) bool {
	return symbol.Flags&ast.SymbolFlagsOptional != 0
}

// isDefaultLibGlobalMember reports whether EVERY declaration of the member sits inside an interface or
// class declaration in a default lib file — i.e. the member is inherited from a global built-in and
// carries that type's runtime (non-enumerable) descriptor. A single declaration outside the lib (a user
// redeclaration) disqualifies it, so the class keeps ownership.
func isDefaultLibGlobalMember(typeChecker *checker.Checker, symbol *ast.Symbol) bool {
	if len(symbol.Declarations) == 0 {
		return false
	}
	for _, declaration := range symbol.Declarations {
		if declaration == nil || declaration.Parent == nil {
			return false
		}
		parentKind := declaration.Parent.Kind
		if parentKind != ast.KindInterfaceDeclaration && parentKind != ast.KindClassDeclaration {
			return false
		}
		if !DeclaredInLib(typeChecker, declaration) {
			return false
		}
	}
	return true
}

// hasJSDocTag matches the bare name (no `@`) since custom tags parse as JSDocUnknownTag, as tsgolint no_deprecated does.
func hasJSDocTag(symbol *ast.Symbol, name string) bool {
	for _, declaration := range symbol.Declarations {
		if declaration == nil {
			continue
		}
		for _, jsdoc := range declaration.JSDoc(nil) {
			tags := jsdoc.AsJSDoc().Tags
			if tags == nil {
				continue
			}
			for _, tag := range tags.Nodes {
				if !ast.IsJSDocUnknownTag(tag) {
					continue
				}
				tagName := tag.TagName()
				if tagName != nil && tagName.Text() == name {
					return true
				}
			}
		}
	}
	return false
}

// isDefaultLibFileName reports whether a file name is a TypeScript default lib
// (`lib.es5.d.ts`, `lib.es2022.error.d.ts`, …) by its basename shape.
func isDefaultLibFileName(fileName string) bool {
	base := fileName
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	return strings.HasPrefix(base, "lib.") && strings.HasSuffix(base, ".d.ts")
}

// IsOptionalParameter reads both: the checker flags only a parameter it builds itself, for a union of functions.
func IsOptionalParameter(symbol *ast.Symbol) bool {
	parameter := ParameterDeclaration(symbol)
	return symbol.Flags&ast.SymbolFlagsOptional != 0 || (parameter != nil && parameter.QuestionToken != nil)
}

// ParameterDeclaration is nil when the symbol was not declared as a parameter.
func ParameterDeclaration(symbol *ast.Symbol) *ast.ParameterDeclaration {
	declaration := symbol.ValueDeclaration
	if declaration == nil && len(symbol.Declarations) > 0 {
		declaration = symbol.Declarations[0]
	}
	if declaration == nil || declaration.Kind != ast.KindParameter {
		return nil
	}
	return declaration.AsParameterDeclaration()
}

func (computer *Computer) childIDs(types []*checker.Type) []string {
	out := make([]string, len(types))
	for i, tsType := range types {
		out[i] = computer.Compute(tsType)
	}
	return out
}

// OptionalChildType drops the `undefined` the optional bit already says: the member's type were it required.
func OptionalChildType(typeChecker *checker.Checker, childType *checker.Type) *checker.Type {
	if childType == nil || childType.Flags()&checker.TypeFlagsUnion == 0 {
		return childType
	}
	return checkerFilterType(typeChecker, childType, func(part *checker.Type) bool { return part.Flags()&checker.TypeFlagsUndefined == 0 })
}

// helpers — pure functions, no Computer state

// KindOf returns the ReflectionKind that best classifies a tsgo type. Exported because the serializer
// needs the same classification logic to produce the reflection.RunType.
func KindOf(typeChecker *checker.Checker, tsType *checker.Type) reflection.ReflectionKind {
	if tsType == nil {
		return reflection.KindNever
	}
	flags := tsType.Flags()
	switch {
	case flags&checker.TypeFlagsAny != 0:
		return reflection.KindAny
	case flags&checker.TypeFlagsUnknown != 0:
		return reflection.KindUnknown
	case flags&checker.TypeFlagsNever != 0:
		return reflection.KindNever
	case flags&checker.TypeFlagsVoid != 0:
		return reflection.KindVoid
	case flags&checker.TypeFlagsUndefined != 0:
		return reflection.KindUndefined
	case flags&checker.TypeFlagsNull != 0:
		return reflection.KindNull
	case IsValuelessMember(tsType):
		return reflection.KindEnum
	case flags&checker.TypeFlagsStringLiteral != 0,
		flags&checker.TypeFlagsNumberLiteral != 0,
		flags&checker.TypeFlagsBooleanLiteral != 0,
		flags&checker.TypeFlagsBigIntLiteral != 0,
		flags&checker.TypeFlagsUniqueESSymbol != 0:
		return reflection.KindLiteral
	case flags&(checker.TypeFlagsString|checker.TypeFlagsStringMapping) != 0:
		return reflection.KindString
	case flags&checker.TypeFlagsNumber != 0:
		return reflection.KindNumber
	case flags&checker.TypeFlagsBoolean != 0:
		return reflection.KindBoolean
	case flags&checker.TypeFlagsBigInt != 0:
		return reflection.KindBigInt
	case flags&checker.TypeFlagsESSymbol != 0:
		return reflection.KindSymbol
	case flags&checker.TypeFlagsEnumLiteral != 0:
		return reflection.KindEnum
	case flags&checker.TypeFlagsTemplateLiteral != 0:
		return reflection.KindTemplateLiteral
	case flags&checker.TypeFlagsUnion != 0:
		return reflection.KindUnion
	case flags&checker.TypeFlagsIntersection != 0:
		return reflection.KindIntersection
	case flags&checker.TypeFlagsNonPrimitive != 0:
		return reflection.KindObject
	case flags&checker.TypeFlagsObject != 0:
		return objectKind(typeChecker, tsType)
	}
	return reflection.KindUnknown
}

func objectKind(typeChecker *checker.Checker, tsType *checker.Type) reflection.ReflectionKind {
	if checker.IsTupleType(tsType) {
		return reflection.KindTuple
	}
	if typeChecker.IsArrayLikeType(tsType) {
		return reflection.KindArray
	}
	// tsgo reports builtin Temporal types (namespace-member interfaces) as object literals; we treat them as
	// classes (atomic builtins).
	if _, ok := TemporalInfoForType(typeChecker, tsType); ok {
		return reflection.KindClass
	}
	if IsNativeUrl(typeChecker, tsType) {
		return reflection.KindClass
	}
	if IsNativePromise(typeChecker, tsType) {
		return reflection.KindPromise
	}
	if symbol := tsType.Symbol(); symbol != nil {
		className, _ := NativeClassName(typeChecker, tsType)
		switch className {
		case "RegExp":
			return reflection.KindRegexp
		case "Date", "Map", "Set":
			// Built-in interfaces from lib.d.ts that we treat as classes.
			return reflection.KindClass
		}
	}
	if isClass(tsType) {
		return reflection.KindClass
	}
	if len(typeChecker.GetSignaturesOfType(tsType, checker.SignatureKindCall)) > 0 &&
		len(typeChecker.GetPropertiesOfType(tsType)) == 0 {
		return reflection.KindFunction
	}
	return reflection.KindObjectLiteral
}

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

// collectionID composes a structural id with the given numeric prefix. It takes a bare int because the
// prefix may be either a ReflectionKind or a ReflectionSubKind, per the `subKind || kind` rule.
func collectionID(prefix int, children []string, brackets bool) string {
	return collectionJoined(prefix, strings.Join(children, ","), brackets)
}

// collectionJoined is collectionID over an already-joined child list — the form the content-sorted
// composites use so sortedJoin can defer their ordering to canonical emission in template mode.
func collectionJoined(prefix int, joined string, brackets bool) string {
	if brackets {
		return strconv.Itoa(prefix) + "[" + joined + "]"
	}
	return strconv.Itoa(prefix) + "{" + joined + "}"
}

func memberID(prefix int, name string, optional bool, child string) string {
	return strconv.Itoa(prefix) + ":" + name + optBit(optional) + ":" + child
}

func optBit(optional bool) string {
	if optional {
		return "?"
	}
	return ""
}

// enumKey keeps the refused members too: their places belong to this program, while a node outlives it.
func (computer *Computer) enumKey(tsType *checker.Type) string {
	members := EnumMembers(computer.typeChecker, tsType)
	key := EnumKey(tsType, members)
	for _, member := range members {
		if member.IsRefused() && !slices.ContainsFunc(computer.refusedMembers[key], func(known EnumMember) bool { return known.Declaration == member.Declaration }) {
			computer.refusedMembers[key] = append(computer.refusedMembers[key], member)
		}
	}
	return key
}

// RefusedMembers is keyed by EnumKey.
func (computer *Computer) RefusedMembers() map[string][]EnumMember { return computer.refusedMembers }

// EnumKey spells the name + sorted members so differently shaped enums get different ids.
// Values are read directly: TypeToString prints both a `0` and a `"red"` member as `Color.Red`.
func EnumKey(tsType *checker.Type, members []EnumMember) string {
	parts := make([]string, 0, len(members))
	for _, member := range members {
		value := "?"
		if member.Value != nil {
			value = stringifyLiteralValue(member.Value)
		}
		parts = append(parts, strconv.Quote(member.Name)+"="+value)
	}
	sort.Strings(parts)
	name := ""
	if symbol := tsType.Symbol(); symbol != nil {
		name = symbol.Name
		// Not the whole enum's id: that one accepts its other members.
		if isMember(symbol) {
			name = EnumName(symbol.ValueDeclaration) + "." + name
		}
	}
	return strings.Join(append([]string{name}, parts...), ",")
}

// stringifyLiteralValue gives a canonical form for a reflection literal value (string / number / bigint /
// bool), for structural id composition.
func stringifyLiteralValue(value any) string {
	switch typed := value.(type) {
	case string:
		return strconv.Quote(typed)
	case bool:
		if typed {
			return "true"
		}
		return "false"
	default:
		return fmt.Sprintf("%v", value)
	}
}

// LiteralString spells a literal type's value, for the id and for a number literal's node.
func LiteralString(tsType *checker.Type, typeChecker *checker.Checker) string {
	flags := tsType.Flags()
	if flags&checker.TypeFlagsBooleanLiteral != 0 {
		return typeChecker.TypeToString(tsType)
	}
	// Quoted so `'0'` / `'true'` / `'1n'` never share an id with the number, boolean or bigint of the same text.
	if flags&checker.TypeFlagsStringLiteral != 0 {
		if value, ok := tsType.AsLiteralType().Value().(string); ok {
			return strconv.Quote(value)
		}
	}
	// A numeric / bigint enum member prints as its name (`Color.Red`): read the value so it shares the plain literal's id.
	// Also converges `RT.enum(MyEnum)` with `RT.enum({record})`.
	if flags&checker.TypeFlagsEnumLiteral != 0 {
		if value := tsType.AsLiteralType().Value(); value != nil {
			return fmt.Sprintf("%v", value)
		}
	}
	// TypeToString is a stable canonical form for number, bigint and any other literal.
	return typeChecker.TypeToString(tsType)
}

// TemporalInfoForType returns the reflection.TemporalInfo for a *checker.Type that resolves to a builtin
// Temporal type (e.g. `Temporal.PlainDate`), or ok=false otherwise: a registry name inside the global `Temporal`
// namespace, or inside one a module's `.d.ts` exports (an imported polyfill) when the type carries its standard tag.
// Shared by the serialize-side projector and the structural-id computer.
func TemporalInfoForType(typeChecker *checker.Checker, tsType *checker.Type) (reflection.TemporalInfo, bool) {
	if tsType == nil {
		return reflection.TemporalInfo{}, false
	}
	symbol := tsType.Symbol()
	if symbol == nil || symbol.Parent == nil || symbol.Parent.Name != reflection.TemporalNamespace {
		return reflection.TemporalInfo{}, false
	}
	info, ok := reflection.TemporalInfoByName(symbol.Name)
	if !ok || !IsGlobalBuiltIn(typeChecker, typeChecker.GetMergedSymbol(symbol.Parent), ast.SymbolFlagsNamespace) && !isTemporalPolyfill(typeChecker, tsType, info) {
		return reflection.TemporalInfo{}, false
	}
	return info, true
}

// isTemporalPolyfill: a `.d.ts` type whose `[Symbol.toStringTag]` is this built-in's own, as every spec-true one declares.
func isTemporalPolyfill(typeChecker *checker.Checker, tsType *checker.Type, info reflection.TemporalInfo) bool {
	if !slices.ContainsFunc(tsType.Symbol().Declarations, inDeclarationFile) {
		return false
	}
	tag := checker.Checker_getPropertyOfType(typeChecker, tsType, checker.Checker_getPropertyNameForKnownSymbolName(typeChecker, "toStringTag"))
	if tag == nil {
		return false
	}
	tagType := typeChecker.GetTypeOfSymbol(tag)
	return tagType.Flags()&checker.TypeFlagsStringLiteral != 0 && tagType.AsLiteralType().Value() == info.Builtin
}

// WrittenTemporalName is the `Temporal.<Name>` a type reference writes for a built-in, resolved or not.
// A name inside the author's own `Temporal` namespace is not one.
func WrittenTemporalName(typeChecker *checker.Checker, typeRefNode *ast.Node) (string, bool) {
	typeRef := typeRefNode.AsTypeReferenceNode()
	if typeRef == nil || typeRef.TypeName == nil || !ast.IsQualifiedName(typeRef.TypeName) {
		return "", false
	}
	qualified := typeRef.TypeName.AsQualifiedName()
	if qualified == nil || qualified.Left == nil || qualified.Right == nil ||
		qualified.Left.Kind != ast.KindIdentifier || qualified.Left.Text() != reflection.TemporalNamespace {
		return "", false
	}
	if _, ok := reflection.TemporalInfoByName(qualified.Right.Text()); !ok {
		return "", false
	}
	// No namespace symbol: nothing declares `Temporal`, or its import does not resolve.
	namespace := typeChecker.GetSymbolAtLocation(qualified.Left)
	if namespace != nil {
		namespace = checker.SkipAlias(namespace, typeChecker)
	}
	if namespace != nil && namespace.Flags&ast.SymbolFlagsNamespace != 0 && !IsGlobalBuiltIn(typeChecker, namespace, ast.SymbolFlagsNamespace) {
		return "", false
	}
	return reflection.TemporalNamespace + "." + qualified.Right.Text(), true
}
