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

// Computer is the stateful walker: results memoise on the *checker.Type pointer and stack is the live
// recursion path used for cycle detection.
type Computer struct {
	typeChecker *checker.Checker
	cache       map[*checker.Type]string
	stack       []walkFrame
	lastVisit   int
	// openVisits is the visit of each pending type. Its cluster root's canonical emission replaces every raw text
	// beneath it, so meeting it again returns a token: expanding it again would follow every path of the cluster.
	openVisits map[*checker.Type]int
	// pending is every type popped with a dangling token, in pop order, until the pop of its SCC root takes it.
	pending []*checker.Type
	// templating, when non-nil, redirects Compute for in-cluster children to slot placeholders
	// (canonicalize.go) — the template-extraction re-walk.
	templating *clusterState
	// alias maps a block's COMPOSITION SPELLING (its template with every slot substituted by the target block's
	// full canonical id — exactly what an acyclic parent pointing into the cluster composes as its dispatch
	// base) to the block's canonical ids. An entry container that sits OUTSIDE the pointer-SCC (the interned
	// `Array<N0>` under `Record<string, N0[]>`) is bisimilar to a cluster block but never triggers
	// canonicalization itself; remapping it at its cacheable pop is what converges the two authoring forms.
	alias map[string]aliasEntry
	// depthExceeded latches when Compute hits maxWalkDepth: a type graph that instantiates a fresh
	// *checker.Type per level (defeating the pointer cycle guard), or a genuinely unbounded one. The walk
	// returns a deterministic sentinel instead of recursing to a fatal stack overflow, and the cache layer
	// reads this flag to raise a diagnostic. Reset per top-level walk via ResetDepthExceeded.
	depthExceeded bool
	// depthCulprit is the cause classified when depthExceeded latches: the name of the type whose
	// instantiations dominate the overflowing path (a SELF-INSTANTIATING GENERIC), or ""
	// when no single named type dominates (marker-type-too-deep).
	depthCulprit string
	// walkOps counts Compute's real expansions since the last ResetDepthExceeded. The depth cap alone cannot
	// bound a graph that mints a fresh *checker.Type per member query at SHALLOW depth (tsgo's error-recovered
	// parse of a truncated source): no pointer repeats, so every subtree re-expands per query — bounded depth,
	// exponential time. maxWalkOps latches the same discard-and-diagnose path as the depth cap.
	walkOps int
	// overrides folds `overrideX<T>(pureFn)` registrations into the structural id. Keyed by a node's BASE
	// structural key (children's overrides already folded, this node's own NOT yet) → family op key → cfn body
	// hash. When a node's base key matches, OverrideStructuralKey's `|cfn:…` suffix is appended, so an
	// overridden type hashes differently from its twin and the override propagates to every containing type.
	// Nil = no folding (the plain id path; unit tests / the early override-collection pass).
	overrides map[string]map[string]string
	// Which declaration files the project loads (NotDataBuiltinOf).
	environment Environment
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
	return &Computer{typeChecker: typeChecker, cache: make(map[*checker.Type]string), openVisits: make(map[*checker.Type]int), overrides: overrides}
}

// maxWalkDepth caps Computer.Compute's recursion per path: trips on a self-instantiating generic, 64 levels of nesting,
// or a cycle of 65 `{next: C}` / 33 `{next: C | null}` named types (each type and union holds a frame until it closes).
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

// Compute returns the structural id of tsType. Safe to call repeatedly — results are cached.
func (computer *Computer) Compute(tsType *checker.Type) string {
	if tsType == nil {
		return strconv.Itoa(int(reflection.KindNever))
	}
	// A latched walk is already doomed (its ids are discarded and the site diagnosed), so
	// composing more text is waste, and on a fresh-type-minting graph EXPONENTIAL waste: unwind immediately.
	if computer.depthExceeded {
		return depthSentinel
	}
	// Template-extraction re-walk (canonicalize.go): ONE check here covers every child-resolution site in
	// dispatch and its helpers.
	if st := computer.templating; st != nil {
		if slot, ok := st.slotOf[tsType]; ok {
			return slotMark(slot)
		}
	}
	// Cycle BEFORE cache: a node can be both cached and on the live stack when a re-entrant walk
	// (BaseStructuralKey at override-stamp time) pushes an already-cached node, and the cached FINAL id must
	// not stand in for the back-edge or the re-entrant walk composes a different base key than the fold pass
	// did. Ordinary walks write the cache only at pop, so the order costs nothing.
	if index := computer.stackIndex(tsType); index >= 0 {
		return computer.cycleRef(tsType, index)
	}
	if cached, ok := computer.cache[tsType]; ok {
		return cached
	}
	if visit, ok := computer.openVisits[tsType]; ok {
		return computer.openRef(visit)
	}
	// Walk backstop: a graph that mints a FRESH *checker.Type on every member query (lib.esnext's
	// IteratorObject family, a self-instantiating generic, a genuinely unbounded alias) never repeats a
	// pointer, so neither the cache nor stackIndex ever fires. maxWalkDepth caps the live recursion (a deep
	// spiral would overflow the Go stack, which is fatal and uncatchable); maxWalkOps caps total expansions,
	// for a SHALLOW fresh-minting graph that re-expands every subtree per query instead. Both sit after the
	// cheap cache/cycle returns and before the push. The flag is authoritative and the sentinel is never
	// cached: once latched, the entry check above unwinds every remaining Compute immediately.
	computer.walkOps++
	if len(computer.stack) >= maxWalkDepth || computer.walkOps >= maxWalkOps {
		if !computer.depthExceeded {
			computer.depthExceeded = true
			computer.depthCulprit = computer.classifySpiral()
		}
		return depthSentinel
	}
	computer.pushFrame(tsType)
	base := computer.dispatch(tsType)
	frame := computer.popFrame()
	if !frame.cacheable() {
		// Cycle interior — this raw text is meaningful only at the current stack position and the SCC root's
		// pop discards it. Record the pointer so the root's canonicalization includes it in the cluster. No
		// override fold (doomed text).
		computer.addPending(tsType, frame.visit)
		return base
	}
	members := computer.takePending(frame.visit)
	if frame.cycleTarget && !computer.depthExceeded {
		// SCC root: the canonical cluster emission replaces the raw entry-dependent unroll, and
		// canonicalizeCluster caches every member.
		return computer.canonicalizeCluster(tsType, members, base).final
	}
	// Fold this node's own override suffix AFTER dispatch: `base` already carries the children's (composed
	// via their Compute calls) and the override map is keyed by exactly this base key. The alias probe comes
	// first: a node whose base equals a canonical block's composition spelling is bisimilar to that block (an
	// entry container outside the pointer-SCC) and must take the block's id, or bisimilar roots diverge.
	if entry, ok := computer.alias[base]; ok {
		return computer.commitCache(tsType, entry.final)
	}
	return computer.commitCache(tsType, base+computer.overrideSuffix(base))
}

// commitCache writes the pop-time pointer-cache entry and returns id, EXCEPT while the depth latch is set.
// The sentinel is never cached, but an ANCESTOR of the frame that returned it composes it into its own
// text, and the latch clears per top-level walk — so without this gate a later, non-latching walk could
// cache-hit that ancestor and commit a `$depth`-poisoned string as a real id, with no diagnostic. Skipping
// the write is a safe overapproximation: frames popped BEFORE the latch cannot hold the sentinel and only
// lose a cache entry, and a walk that latches is discarded and diagnosed anyway (the depth diagnostics).
func (computer *Computer) commitCache(tsType *checker.Type, id string) string {
	id = boundedID(id)
	if !computer.depthExceeded {
		computer.cache[tsType] = id
	}
	return id
}

// maxIDLength is the longest id a parent embeds as text: copies double at every level of a type that repeats inside itself.
const maxIDLength = 64 * 1024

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
	// cycleTarget: some back-edge targets the frame. The lowlink alone cannot mark a direct self-loop's root, since
	// the token's target IS the top frame and nothing lowers.
	cycleTarget bool
}

// cacheable is false when a token dangles ABOVE the frame: its text holds a relative depth baked at this position, so a
// cache hit at another depth would be wrong. Cacheable and a cycleTarget is an SCC root, the canonicalization trigger.
func (frame walkFrame) cacheable() bool { return frame.lowlink >= frame.visit }

func (computer *Computer) pushFrame(tsType *checker.Type) {
	computer.lastVisit++
	computer.stack = append(computer.stack, walkFrame{tsType: tsType, visit: computer.lastVisit, lowlink: computer.lastVisit})
}

// popFrame closes the top frame. A still-dangling token propagates into the parent frame's lowlink; a frame whose
// lowlink equals its own visit closes here and must NOT propagate, since poisoning the parent would needlessly
// stop it caching.
func (computer *Computer) popFrame() walkFrame {
	top := len(computer.stack) - 1
	frame := computer.stack[top]
	computer.stack = computer.stack[:top]
	if !frame.cacheable() {
		computer.lowerLink(frame.lowlink)
	}
	return frame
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

// classifySpiral names the depth cap's CAUSE: when instantiations of one named type dominate the
// overflowing stack the graph is a SELF-INSTANTIATING GENERIC — every level is a fresh *checker.Type of
// the same declaration, so the pointer cycle guard can never close — and the diagnostic names the type
// rather than reporting "too deeply nested". Instantiations share their declaration's symbol, so frames
// bucket by symbol pointer (alias symbol preferred: an alias instantiation's own symbol is the anonymous
// literal). Runs once, at latch time, past the cap, so it cannot misclassify a working type.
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
	// Depth RELATIVE to the cycle target, NOT the absolute stack index: the absolute position depends on where
	// the walk first reaches the recursive type, so a type-first recursive type and an equivalent value-first
	// `Recursive<Body>` used to get different back-edge tokens and thus different ids. Relative depth is a
	// structural quantity, so the two authoring paths converge.
	// The token is BARE — no structural anchor. Raw-walk text containing tokens never survives (the SCC root's
	// pop replaces it with the canonical cluster emission, whose own tokens are relative to the canonical
	// emission stack), and a token is always followed by a composition delimiter (`,` `}` `]` `?` `...` or
	// end), never a digit, so `$30_2` cannot prefix-collide with `$30_21`.
	relDepth := len(computer.stack) - index
	// Every frame between the back-edge and its target composes a string meaningful only at its current stack
	// position — record the escape on the top frame so popFrame keeps those out of the pointer cache, and mark
	// the TARGET frame so its pop triggers canonicalization (the lowlink alone cannot mark a direct self-loop's
	// root). Lives here, not in Compute, so BaseStructuralKey's cycle path registers both too.
	computer.lowerLink(computer.stack[index].visit)
	computer.stack[index].cycleTarget = true
	return "$" + strconv.Itoa(int(kind)) + "_" + strconv.Itoa(relDepth)
}

func (computer *Computer) dispatch(tsType *checker.Type) string {
	kind := KindOf(computer.typeChecker, tsType)
	flags := tsType.Flags()

	if flags&checker.TypeFlagsStringLiteral != 0 ||
		flags&checker.TypeFlagsNumberLiteral != 0 ||
		flags&checker.TypeFlagsBooleanLiteral != 0 ||
		flags&checker.TypeFlagsBigIntLiteral != 0 {
		return strconv.Itoa(int(kind)) + ":" + computer.lit(literalString(tsType, computer.typeChecker))
	}

	// Unique symbol literal — also a literal kind in the reflection model,
	// but tsgo's flag is `UniqueESSymbol` not a `*Literal`.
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

	// Enum — a bare `String(kind)` collapses every enum onto one id, so the typeName + sorted member values
	// are appended to keep two declarations apart at the cache level. (The reference runtime gets away with
	// the bare-kind id because each enum is handed a distinct Type object per declaration.)
	if flags&checker.TypeFlagsEnum != 0 || flags&checker.TypeFlagsEnumLike != 0 || flags&checker.TypeFlagsEnumLiteral != 0 {
		return strconv.Itoa(int(reflection.KindEnum)) + ":" + computer.lit(enumDiscriminator(tsType, computer.typeChecker))
	}

	// Template literal — text pieces are quoted, so a piece spelling `|` cannot merge two patterns into one id.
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
		// Sort member ids so union member ORDER doesn't affect the structural id (objects already sort in
		// memberIDs). This converges a value-first `union([...])` with the written `A | B | …` even when tsgo
		// computes the two in different member orders, and dedups `A | B` with `B | A`. Runtime member precedence
		// is unaffected — it is driven by node.Children downstream (union_safeorder.go), not by this id.
		members := tsType.Distributed()
		unionIDs := computer.childIDs(members)
		return collectionJoined(int(kind), computer.sortedJoin(unionIDs), false)
	}
	if flags&checker.TypeFlagsIntersection != 0 {
		return computer.collapsedIntersectionID(tsType)
	}

	// Object-flavoured: tuple / array / promise / function / class / objectLiteral.
	if flags&checker.TypeFlagsObject != 0 {
		return computer.objectID(tsType)
	}

	return strconv.Itoa(int(kind))
}

// tupleID folds a tuple type's id — a bracket-delimited child list with each element's variadic FLAGS
// (rest / variadic) folded in. Our AOT cache is project-global, so without the flag a rest tuple
// `[number, ...string[]]` and a fixed tuple `[number, string]` both reduce to `Tuple[<number>,<string>]`,
// collide on one cache slot, and the winner gives one of them the wrong validator. Mirrors the flag
// handling in pkg/cachegen/runtype/serialize.go:projectTuple.
// Element LABELS fold into the id too (`[s: string]` → `Tuple[s:5]`, unlabeled `[string]` stays
// `Tuple[5]`): canonical nodes are shared singletons and the projected node carries `children[].name`, so
// two same-shape tuples differing only in labels MUST NOT collapse onto one node whose labels come from
// whichever site was interned first. Labeled `Parameters<H>` tuples are exactly how frameworks reflect
// handler param names.
// labelOverride (one entry per element) substitutes the declaration labels — how the lifted `__rtLabels`
// sentinel folds the value-first object form onto the type-first labeled tuple's id. nil reads the
// ElementInfos labels.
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
		// Optional tuple slots type as `T | undefined`; strip it so the slot id matches the projected node
		// (serialize.go projectTuple does the same). Tuple slots carry no memberID/optBit, so the `?` suffix is
		// what keeps optionality in the id — otherwise `[T, U?]` and `[T, U]` collide. Rest reuses TS's `...`;
		// variadic keeps a distinct `#variadic` marker since it can't share `...` with rest.
		var child string
		if optional {
			child = computer.optionalChildID(typeArgument) + "?"
		} else {
			child = computer.Compute(typeArgument)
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
	if symbol := tsType.Symbol(); symbol != nil && reflection.IsPromiseSymbol(symbol.Name) {
		typeArguments := computer.typeChecker.GetTypeArguments(tsType)
		if len(typeArguments) > 0 {
			child := computer.Compute(typeArguments[0])
			return memberID(int(reflection.KindPromise), "0", false, child)
		}
	}

	// Builtin Temporal types (Temporal.PlainDate, …): their structural id is the SubKind prefix, same scheme
	// as Date. Namespace-qualified detection keeps a user `PlainDate` distinct. Checked before the
	// Date/Map/Set switch since Temporal types are namespace members, not top-level.
	if info, ok := TemporalInfoForType(tsType); ok {
		return strconv.Itoa(int(info.SubKind))
	}

	// Checked before NotDataBuiltinOf, which would otherwise take the lib.dom URL whole as non-data.
	if IsNativeUrl(tsType) {
		return strconv.Itoa(int(reflection.SubKindUrl))
	}

	// Built-in classes — Date / Map / Set — get their own subKind id: the numeric prefix is the SubKind
	// (2001 / 2002 / 2003), not KindClass.
	if symbol := tsType.Symbol(); symbol != nil {
		switch symbol.Name {
		case "Date":
			return strconv.Itoa(int(reflection.SubKindDate))
		case "Map":
			if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
				typeArguments := computer.typeChecker.GetTypeArguments(tsType)
				if len(typeArguments) == 2 {
					return strconv.Itoa(int(reflection.SubKindMap)) + "{" +
						strconv.Itoa(int(reflection.SubKindMapKey)) + ":" + computer.Compute(typeArguments[0]) + "," +
						strconv.Itoa(int(reflection.SubKindMapValue)) + ":" + computer.Compute(typeArguments[1]) + "}"
				}
			}
			return strconv.Itoa(int(reflection.SubKindMap))
		case "Set":
			if tsType.ObjectFlags()&checker.ObjectFlagsReference != 0 {
				typeArguments := computer.typeChecker.GetTypeArguments(tsType)
				if len(typeArguments) == 1 {
					return strconv.Itoa(int(reflection.SubKindSet)) + "{" +
						strconv.Itoa(int(reflection.SubKindSetItem)) + ":" + computer.Compute(typeArguments[0]) + "}"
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

// memberIDs returns the member id list UNSORTED — callers compose it through sortedJoin (ordinary walks
// sort immediately, template walks defer to emission; see canonicalize.go).
func (computer *Computer) memberIDs(tsType *checker.Type, asClass bool) []string {
	properties := computer.typeChecker.GetPropertiesOfType(tsType)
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
	for _, indexInfo := range computer.typeChecker.GetIndexInfosOfType(tsType) {
		keyID := computer.Compute(indexInfo.KeyType())
		valueID := computer.Compute(indexInfo.ValueType())
		out = append(out, strconv.Itoa(int(reflection.KindIndexSignature))+":"+keyID+":"+valueID+readonlyBit(indexInfo.IsReadonly()))
	}
	return out
}

func (computer *Computer) memberID(symbol *ast.Symbol, asClass bool) string {
	propertyType := computer.typeChecker.GetTypeOfSymbol(symbol)
	memberName := computer.lit(strconv.Quote(StableMemberName(computer.typeChecker, symbol.Name)))
	// A non-enumerable-guarded member (lib-global-inherited or `@nonEnumerable`) is treated as optional in the
	// projected shape — the wire may omit it — so its `optional` id bit folds the guard in, matching
	// serialize.go's appendProperty. The separate `#ne` bit keeps a guarded-optional member distinct from a
	// plain declared-optional one (enumerability check vs `!== undefined`).
	guarded := IsNonEnumerable(symbol)
	optional := symbol.Flags&ast.SymbolFlagsOptional != 0 || guarded || IsTypelessPrivateSymbol(symbol) || IsSetterOnly(symbol)
	// Readonly splits the id: `{a: string}` and `{readonly a: string}` must not share a cache slot.
	// Mirrors pkg/cachegen/runtype/modifiers.go:applyMemberModifiers; on mapped / synthetic symbols the AST lies.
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

	// A single-call-signature function type with no other members maps to the reflection `method` form.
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
	// The `optional` bit says undefined: resolve the child without it, as serializer's ResolveOptionalChild does,
	// or a recursive optional property's back-edge differs between the type-first and value-first paths.
	// Keep the if/else: walking the raw wrapper too pollutes the pointer cache with depths inflated by the union frame.
	var child string
	if optional {
		child = computer.optionalChildID(propertyType)
	} else {
		child = computer.Compute(propertyType)
	}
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
	// Param NAMES fold into the id alongside the position (`18{0:a|<child>,…}`): the projected parameter nodes
	// carry `name` and canonical nodes are shared singletons, so two same-shape signatures differing only in
	// param names must not collapse onto one node whose names come from whichever site was interned first
	// (same rule as tuple labels above). Positions stay in the id, so the naming is additive; params are
	// behaviour-neutral (notSupported) but their names are graph DATA.
	// A trailing FIXED rest-tuple param (`(...args: [a: A, b: B])`, the shape a value-first
	// `func({params: [a: A, b: B], ret: R})` brands) is expanded into positional element params carrying the
	// tuple LABELS as their names; the `__rtLabels` carrier expands the same way with the lifted labels. So
	// both value-first spellings match the written `(a: A, b: B)`. An UNLABELED value-first tuple expands with
	// empty names and matches only other unlabeled forms — sound, just less dedup.
	for i, paramSymbol := range params {
		paramType := computer.typeChecker.GetTypeOfSymbol(paramSymbol)
		if i == len(params)-1 && isRestParam(paramSymbol) {
			restTuple, labelOverride := paramType, []string(nil)
			if !checker.IsTupleType(restTuple) {
				if carrierTuple, labels, ok := SplitLabeledTupleIntersection(computer.typeChecker, paramType); ok {
					restTuple, labelOverride = carrierTuple, labels
				}
			}
			if checker.IsTupleType(restTuple) {
				if elements, ok := computer.fixedTupleParamElements(restTuple, labelOverride); ok {
					for _, element := range elements {
						parts = append(parts, memberID(int(reflection.KindParameter), paramNameSlot(position, computer.lit(element.label)), false, element.id))
						position++
					}
					continue
				}
			}
		}
		optional := paramSymbol.Flags&ast.SymbolFlagsOptional != 0
		// Optional params type as `T | undefined`; strip it so the param id matches the projected node
		// (serialize.go projectSignatureInto does the same).
		var child string
		if optional {
			child = computer.optionalChildID(paramType)
		} else {
			child = computer.Compute(paramType)
		}
		if isRestParam(paramSymbol) {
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

// tupleParamElement is one expanded rest-tuple parameter: the element's type id plus its tuple LABEL
// (empty when unlabeled), which becomes the expanded param's name.
type tupleParamElement struct {
	id    string
	label string
}

// fixedTupleParamElements returns the element type ids + labels of tupleType when it is a FIXED tuple (no
// rest / variadic element), for expanding a trailing rest-tuple parameter into positional params. ok=false
// for a tuple carrying a variadic-ish element (a genuine variadic signature), which is kept as a single
// `...` entry instead. labelOverride (the lifted `__rtLabels` sentinel, one entry per element) substitutes
// the declaration labels; nil reads the ElementInfos labels.
func (computer *Computer) fixedTupleParamElements(tupleType *checker.Type, labelOverride []string) ([]tupleParamElement, bool) {
	typeArguments := computer.typeChecker.GetTypeArguments(tupleType)
	elementInfos := tupleType.TargetTupleType().ElementInfos()
	elements := make([]tupleParamElement, 0, len(typeArguments))
	for i, typeArgument := range typeArguments {
		label := ""
		if i < len(elementInfos) {
			flags := elementInfos[i].TupleElementFlags()
			if flags&checker.ElementFlagsRest != 0 || flags&checker.ElementFlagsVariadic != 0 {
				return nil, false
			}
			label = TupleElementLabel(elementInfos[i])
		}
		if i < len(labelOverride) {
			label = labelOverride[i]
		}
		elements = append(elements, tupleParamElement{id: computer.Compute(typeArgument), label: label})
	}
	return elements, true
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
//     in a `lib.*.d.ts`). Its runtime descriptor is non-enumerable (Error's `stack?` / `cause?`), so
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
func IsNonEnumerable(symbol *ast.Symbol) bool {
	if symbol == nil {
		return false
	}
	if !isOptionalSymbol(symbol) {
		return false
	}
	return isDefaultLibGlobalMember(symbol) || hasJSDocTag(symbol, NonEnumerableTagName)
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
func isDefaultLibGlobalMember(symbol *ast.Symbol) bool {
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
		sourceFile := ast.GetSourceFileOfNode(declaration)
		if sourceFile == nil || !IsDefaultLibFileName(sourceFile.FileName()) {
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

// IsDefaultLibFileName reports whether a file name is a TypeScript default lib
// (`lib.es5.d.ts`, `lib.es2022.error.d.ts`, …) by its basename shape.
func IsDefaultLibFileName(fileName string) bool {
	base := fileName
	if i := strings.LastIndexAny(base, "/\\"); i >= 0 {
		base = base[i+1:]
	}
	return strings.HasPrefix(base, "lib.") && strings.HasSuffix(base, ".d.ts")
}

// isRestParam reports whether a parameter symbol's declaration carries `...`. Replicated from
// pkg/cachegen/runtype/modifiers.go (the typeid subpackage can't import its parent without a cycle).
func isRestParam(symbol *ast.Symbol) bool {
	declaration := symbol.ValueDeclaration
	if declaration == nil && len(symbol.Declarations) > 0 {
		declaration = symbol.Declarations[0]
	}
	if declaration == nil || declaration.Kind != ast.KindParameter {
		return false
	}
	return declaration.AsParameterDeclaration().DotDotDotToken != nil
}

func (computer *Computer) childIDs(types []*checker.Type) []string {
	out := make([]string, len(types))
	for i, tsType := range types {
		out[i] = computer.Compute(tsType)
	}
	return out
}

// OptionalChild is the resolved shape of an optional member's child type once the redundant `undefined` is
// removed. Exactly one field is set: Type when the child resolves to a single checker type (the common
// case — `T | undefined` → T), Members when the survivors form a genuine multi-member union with no single
// checker type to hand back (notably `T | null | undefined`, which must keep `null`) and the caller
// synthesizes a union node / structural id from them.
type OptionalChild struct {
	Type    *checker.Type
	Members []*checker.Type
}

// ResolveOptionalChild strips the redundant `undefined` an optional member's type carries (the member's
// `optional` bit already signals absence), restores a de-normalized boolean (`true | false`) back to the
// `boolean` atomic, and PRESERVES every other member — including `null`, so `x?: string | null` stays
// `string | null` and the `null | undefined` shape of `x?: null` collapses to the lone `null`. It never
// returns a type that still carries `undefined`.
// A `getTypeWithFacts(t, checker.TypeFactsNEUndefined)` shim export would collapse this whole function to
// a single checker call — exactly what the checker uses for optional-property narrowing — but the tsgolint
// shim does not expose that method today.
func ResolveOptionalChild(typeChecker *checker.Checker, childType *checker.Type) OptionalChild {
	if childType == nil || childType.Flags()&checker.TypeFlagsUnion == 0 {
		return OptionalChild{Type: childType}
	}
	parts := childType.Distributed()
	survivors := make([]*checker.Type, 0, len(parts))
	hasUndefined := false
	hasNull := false
	for _, part := range parts {
		if part.Flags()&checker.TypeFlagsUndefined != 0 {
			hasUndefined = true
			continue
		}
		if part.Flags()&checker.TypeFlagsNull != 0 {
			hasNull = true
		}
		survivors = append(survivors, part)
	}
	// No `undefined` to strip, or nothing survives (an `undefined`-only optional) — leave the type untouched.
	if !hasUndefined || len(survivors) == 0 {
		return OptionalChild{Type: childType}
	}
	if len(survivors) == 1 {
		return OptionalChild{Type: survivors[0]}
	}
	// No `null` present: GetNonNullableType strips exactly `undefined` here (there is no null to lose) and
	// re-normalizes `true | false` back to the boolean atomic.
	if !hasNull {
		return OptionalChild{Type: checker.Checker_GetNonNullableType(typeChecker, childType)}
	}
	// `null` present: keep it, collapse a `{true, false}` pair back to boolean, and synthesize a union from
	// the survivors (no single checker type expresses `T | null` without a constructor the shim doesn't have).
	members := collapseBooleanPair(typeChecker, survivors)
	if len(members) == 1 {
		return OptionalChild{Type: members[0]}
	}
	return OptionalChild{Members: members}
}

// collapseBooleanPair replaces a `{true, false}` boolean-literal pair among the members with the single
// `boolean` atomic. A union holds at most one of each boolean literal, so exactly two means the whole
// boolean.
func collapseBooleanPair(typeChecker *checker.Checker, members []*checker.Type) []*checker.Type {
	boolLiterals := 0
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsBooleanLiteral != 0 {
			boolLiterals++
		}
	}
	if boolLiterals != 2 {
		return members
	}
	out := make([]*checker.Type, 0, len(members)-1)
	for _, member := range members {
		if member.Flags()&checker.TypeFlagsBooleanLiteral != 0 {
			continue
		}
		out = append(out, member)
	}
	return append(out, checker.Checker_booleanType(typeChecker))
}

// SyntheticUnionStructural returns the structural id of a union synthesized from an explicit member list —
// an optional child that keeps `null` after `undefined` is stripped. Mirrors the union case in dispatch
// (sorted member ids) so a synthesized union and a real one with the same members converge on one id.
func SyntheticUnionStructural(computer *Computer, members []*checker.Type) string {
	return computer.syntheticUnionID(computer.childIDs(members))
}

// syntheticUnionID bounds its id like commitCache does for the real union. Not in a template: its slot marks are no final text.
func (computer *Computer) syntheticUnionID(memberIDs []string) string {
	id := collectionJoined(int(reflection.KindUnion), computer.sortedJoin(memberIDs), false)
	if computer.templating != nil {
		return id
	}
	return boundedID(id)
}

// optionalChildID returns the structural id of an optional member's child with the redundant `undefined`
// stripped. Mirrors serialize.go's serializeOptionalChild so the structural id and the projected node
// agree on the child's shape (the recursion-safety contract described on memberID).
func (computer *Computer) optionalChildID(childType *checker.Type) string {
	child := ResolveOptionalChild(computer.typeChecker, childType)
	if child.Members == nil {
		return computer.Compute(child.Type)
	}
	return SyntheticUnionStructural(computer, child.Members)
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
	case flags&checker.TypeFlagsStringLiteral != 0,
		flags&checker.TypeFlagsNumberLiteral != 0,
		flags&checker.TypeFlagsBooleanLiteral != 0,
		flags&checker.TypeFlagsBigIntLiteral != 0,
		flags&checker.TypeFlagsUniqueESSymbol != 0:
		return reflection.KindLiteral
	case flags&checker.TypeFlagsString != 0:
		return reflection.KindString
	case flags&checker.TypeFlagsNumber != 0:
		return reflection.KindNumber
	case flags&checker.TypeFlagsBoolean != 0:
		return reflection.KindBoolean
	case flags&checker.TypeFlagsBigInt != 0:
		return reflection.KindBigInt
	case flags&checker.TypeFlagsESSymbol != 0:
		return reflection.KindSymbol
	case flags&checker.TypeFlagsEnum != 0,
		flags&checker.TypeFlagsEnumLike != 0,
		flags&checker.TypeFlagsEnumLiteral != 0:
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
	if _, ok := TemporalInfoForType(tsType); ok {
		return reflection.KindClass
	}
	if IsNativeUrl(tsType) {
		return reflection.KindClass
	}
	if symbol := tsType.Symbol(); symbol != nil {
		if reflection.IsPromiseSymbol(symbol.Name) {
			return reflection.KindPromise
		}
		switch symbol.Name {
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

// enumDiscriminator spells the name + sorted members so differently shaped enums get different ids.
// Values are read directly: TypeToString prints both a `0` and a `"red"` member as `Color.Red`.
func enumDiscriminator(tsType *checker.Type, typeChecker *checker.Checker) string {
	name := ""
	if symbol := tsType.Symbol(); symbol != nil {
		name = symbol.Name
	}
	parts := []string{name}
	if symbol := tsType.Symbol(); symbol != nil && symbol.Exports != nil {
		members := make([]string, 0, len(symbol.Exports))
		for memberName, memberSymbol := range symbol.Exports {
			if memberSymbol == nil || memberSymbol.ValueDeclaration == nil {
				continue
			}
			value := "?"
			if memberType := typeChecker.GetTypeOfSymbol(memberSymbol); memberType != nil {
				if memberType.Flags()&checker.TypeFlagsLiteral != 0 {
					value = stringifyLiteralValue(memberType.AsLiteralType().Value())
				} else {
					value = typeChecker.TypeToString(memberType)
				}
			}
			members = append(members, strconv.Quote(memberName)+"="+value)
		}
		sort.Strings(members)
		parts = append(parts, members...)
	}
	return strings.Join(parts, ",")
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

func literalString(tsType *checker.Type, typeChecker *checker.Checker) string {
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
	// Also converges `RT.enum(MyEnum)` with `RT.enum({record})`; the serialize projector strips the name the same way.
	if flags&checker.TypeFlagsEnumLiteral != 0 {
		if value := tsType.AsLiteralType().Value(); value != nil {
			return fmt.Sprintf("%v", value)
		}
	}
	// Fall through: TypeToString gives a stable canonical form for number, bigint and any other literal.
	return typeChecker.TypeToString(tsType)
}

// TemporalInfoForType returns the reflection.TemporalInfo for a *checker.Type that resolves to a builtin
// Temporal type (e.g. `Temporal.PlainDate`), or ok=false otherwise. Detection is namespace-qualified: the
// symbol's name must match a registry entry AND its parent must be the `Temporal` namespace, so a user type
// named `PlainDate` never matches. Shared by the serialize-side projector and the structural-id computer.
func TemporalInfoForType(tsType *checker.Type) (reflection.TemporalInfo, bool) {
	if tsType == nil {
		return reflection.TemporalInfo{}, false
	}
	symbol := tsType.Symbol()
	if symbol == nil || symbol.Parent == nil || symbol.Parent.Name != reflection.TemporalNamespace {
		return reflection.TemporalInfo{}, false
	}
	return reflection.TemporalInfoByName(symbol.Name)
}
