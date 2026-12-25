package typeid

// Canonical (entry-point-independent) ids for cyclic type clusters. A raw walk's cycle tokens anchor
// wherever the walk happened to close the cycle — entering `Record<string, N0[]>` through the
// checker-interned `Array<N0>` closes at the ARRAY, the jsonSchema-authored twin (a fresh array node per
// schema literal) closes at the object knot — so one bisimulation class ends up with two ids. This file
// replaces every raw cyclic unroll with a canonical one:
//
//  1. TEMPLATES — each cluster member is re-dispatched with in-cluster children resolved to slot
//     placeholders, non-cluster children to their real final ids. Composites sorted by CONTENT (unions,
//     brand sets, call-signature groups) are emitted as UNORDERED RUNS and sorted only at emission,
//     because checker member order is declaration-position-tiebroken and so not canonical across cloned
//     anonymous members.
//  2. REFINEMENT — partition members by normalized template, then refine by successor blocks using EXACT
//     per-round ordinals (hashes could silently merge non-bisimilar nodes). Monotone, so the partition
//     stabilizes within |cluster| rounds, and labels derive from structure alone, so bisimilar clusters
//     found by SEPARATE walks reach identical fixpoints — the property that converges independent twins.
//  3. EMISSION — each block's id is a deterministic unroll of the quotient rooted at that block: an
//     on-stack target renders as the bare token `$<kind>_<relDepth>` (relDepth in the EMISSION stack, so
//     walk-order independent), an off-stack target re-expands, runs sort after resolution. A function of
//     (block, stack) only, so the representative choice cannot matter. Re-expansion follows every path of the
//     cluster, so past maxClusterExpansions the id is a digest of the refined table instead.
//  4. OVERRIDES — refinement and the PURE emission are suffix-free; a block's `overrideX` families are
//     looked up by its pure emission, and the FINAL emission appends `OverrideStructuralKey(families)` at
//     each block expansion site. Fold and stamp passes both route through cold BaseStructuralKey walks,
//     so producer and consumer stay consistent.
//  5. ALIAS — every block registers its COMPOSITION SPELLING (template with slots substituted by full
//     final ids) on the Computer: that is byte-for-byte what an acyclic parent pointing into the cluster
//     composes as its dispatch base, so an entry container OUTSIDE the pointer-SCC remaps to the block's
//     canonical id at its own cacheable pop. Without it the motivating Record case still diverges: rooted
//     emission fixes the knot, the alias map fixes the container.
//  6. COPIES — a cluster that points into a finished one may be a copy of it (`interface B {n: B; m: A}` for
//     `interface A {n: A; m: A}`). Templates mark a finished block's id as an exit slot, so both clusters can be refined
//     together, and a copy takes the ids of its original.

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Control bytes valid only inside templates: Computer.lit escapes user-provided bytes, so no literal can spoof a slot.
const (
	slotByte     = "\x00" // \x00<decimal slot index>\x00
	runOpenByte  = "\x01" // unordered run: \x01 member \x02 member … \x03
	runSepByte   = "\x02"
	runCloseByte = "\x03"
	escapeByte   = 0x1B // \x1b\x1b = literal \x1b; \x1b(b|0x10) = literal b
)

func slotMark(index int) string {
	return slotByte + strconv.Itoa(index) + slotByte
}

// clusterState marks a template-extraction re-walk: Compute resolves any child in slotOf to a placeholder.
type clusterState struct {
	slotOf map[*checker.Type]int
	// exits are the finished blocks' ids met so far: exit i is slot len(slotOf)+i.
	exits []string
}

func (state *clusterState) exitMark(id string) string {
	exit := slices.Index(state.exits, id)
	if exit < 0 {
		exit = len(state.exits)
		state.exits = append(state.exits, id)
	}
	return slotMark(len(state.slotOf) + exit)
}

// finishedCluster is what a later cluster is compared with; templates and results hold one entry per block.
type finishedCluster struct {
	// templates have blocks as slots.
	templates []string
	// shapes are the templates with every slot alike.
	shapes  map[string]bool
	results []canonResult
}

type finishedBlock struct {
	cluster *finishedCluster
	block   int
}

// aliasEntry carries a canonical block's two spellings: `final` (override suffixes folded — what the
// pointer cache and parents compose) and `pure` (suffix-free — the override map's key space).
type aliasEntry struct {
	final string
	pure  string
}

type canonResult struct {
	final string
	pure  string
}

// lit escapes user-provided bytes only while a template is extracted: acyclic ids must keep their exact bytes.
func (computer *Computer) lit(s string) string {
	if computer.templating == nil {
		return s
	}
	if !strings.ContainsAny(s, "\x00\x01\x02\x03\x1b") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == escapeByte:
			b.WriteByte(escapeByte)
			b.WriteByte(escapeByte)
		case c <= 0x03:
			b.WriteByte(escapeByte)
			b.WriteByte(c | 0x10)
		default:
			b.WriteByte(c)
		}
	}
	return b.String()
}

// sortedJoin composes a content-sorted composite (union members, intersection brand sets, object members,
// call-signature groups). Ordinary walks sort and join immediately — byte-identical to the historical
// spelling. Template walks defer: checker member order is declaration-position-tiebroken (not canonical
// across cloned anonymous members) and members may hold slot placeholders whose bytes are
// walk-order-dependent, so the run stays unordered until emission resolves and sorts it.
func (computer *Computer) sortedJoin(ids []string) string {
	if computer.templating != nil {
		return runOpenByte + strings.Join(ids, runSepByte) + runCloseByte
	}
	sort.Strings(ids)
	return strings.Join(ids, ",")
}

// maxClusterExpansions caps the blocks one emission may spell out: an unroll follows every path of the cluster.
const maxClusterExpansions = 4096

// canonicalizeCluster caches the canonical id of every SCC member: root, and interior, popped uncacheable above it.
// rawBase, the discarded raw unroll, is returned only on a depth-cap abort: the cache layer discards that walk anyway.
func (computer *Computer) canonicalizeCluster(root *checker.Type, interior []*checker.Type, rawBase string) canonResult {
	members := make([]*checker.Type, 0, len(interior)+1)
	slotOf := make(map[*checker.Type]int, len(interior)+1)
	add := func(tsType *checker.Type) {
		if _, ok := slotOf[tsType]; !ok {
			slotOf[tsType] = len(members)
			members = append(members, tsType)
		}
	}
	add(root)
	for _, tsType := range interior {
		add(tsType)
	}

	// The frame is a defense: a type minted fresh mid-template computes normally, a fresh spiral hits the depth backstop.
	templates := make([]string, len(members))
	kinds := make([]reflection.ReflectionKind, len(members))
	saved := computer.templating
	state := &clusterState{slotOf: slotOf}
	computer.templating = state
	for i, member := range members {
		computer.pushFrame(member)
		templates[i] = computer.dispatch(member)
		computer.popFrame()
		if computer.depthExceeded {
			break
		}
	}
	computer.templating = saved
	if computer.depthExceeded {
		return canonResult{final: rawBase, pure: rawBase}
	}

	if results := computer.copiedResults(templates, state.exits); results != nil {
		for i, member := range members {
			computer.cache[member] = results[i].final
		}
		return results[0]
	}
	for i, member := range members {
		templates[i] = computer.resolveTemplate(templates[i], func(slot int) string {
			if slot < len(members) {
				return slotMark(slot)
			}
			return state.exits[slot-len(members)]
		}, true)
		kinds[i] = computer.tokenKind(member, templates[i])
	}

	blocks := computer.refine(templates)
	representative := make(map[int]int, len(members))
	for i, block := range blocks {
		if _, ok := representative[block]; !ok {
			representative[block] = i
		}
	}

	// ok is false past a limit that counts structure alone, so bisimilar clusters cross it together.
	// Too deep latches here too, or a group would resolve or fail depending on the member read first.
	emit := func(rootBlock int, suffixOf func(block int) string) (text string, ok bool) {
		expansions := 0
		ok = true
		var emitBlock func(block int, stack []int, depth int) string
		emitBlock = func(block int, stack []int, depth int) string {
			expansions++
			ok = ok && expansions <= maxClusterExpansions
			if kinds[representative[block]] != reflection.KindUnion {
				depth++
			}
			if ok && depth > maxWalkDepth {
				computer.depthExceeded = true
				ok = false
			}
			if !ok {
				return ""
			}
			stack = append(stack, block)
			text := computer.resolveTemplate(templates[representative[block]], func(slot int) string {
				target := blocks[slot]
				for i := len(stack) - 1; i >= 0; i-- {
					if stack[i] == target {
						return "$" + strconv.Itoa(int(kinds[representative[target]])) + "_" + strconv.Itoa(len(stack)-i)
					}
				}
				return emitBlock(target, stack, depth)
			}, false)
			return text + suffixOf(block)
		}
		text = emitBlock(rootBlock, nil, 0)
		return text, ok
	}
	// digests names each block by its ordinal in the cluster's table: canonical like the ordinals, at one row per block.
	digests := func(suffixOf func(block int) string) []string {
		rows := make([]string, len(representative))
		for block := range rows {
			rows[block] = computer.resolveTemplate(templates[representative[block]], func(slot int) string { return slotMark(blocks[slot]) }, true) + suffixOf(block)
		}
		table := digestID(strings.Join(rows, runSepByte))
		for block := range rows {
			rows[block] = digestID(table + ":" + strconv.Itoa(block))
		}
		return rows
	}

	// pure = suffix-free (override key space); final folds each block's override families at its expansion sites.
	noSuffix := func(int) string { return "" }
	pureOf := make([]string, len(representative))
	spelled := true
	for block := range pureOf {
		text, ok := emit(block, noSuffix)
		if computer.depthExceeded {
			return canonResult{final: rawBase, pure: rawBase}
		}
		if !ok {
			// The whole cluster at once: every other emission would follow the same paths.
			spelled = false
			pureOf = digests(noSuffix)
			break
		}
		pureOf[block] = text
	}
	families := make([]map[string]string, len(representative))
	if len(computer.overrides) > 0 {
		for block, pure := range pureOf {
			families[block] = computer.overrides[pure]
		}
	}
	suffixOf := func(block int) string { return OverrideStructuralKey(families[block]) }
	var finalOf []string
	if spelled {
		finalOf = make([]string, len(representative))
		for block := range finalOf {
			text, _ := emit(block, suffixOf)
			finalOf[block] = boundedID(text)
		}
	} else {
		finalOf = digests(suffixOf)
	}

	// First writer wins on an alias key: bisimilar clusters register byte-identical entries.
	for i, member := range members {
		computer.cache[member] = finalOf[blocks[i]]
	}
	if computer.alias == nil {
		computer.alias = make(map[string]aliasEntry, len(representative))
	}
	for block, index := range representative {
		spelling := computer.resolveTemplate(templates[index], func(slot int) string { return finalOf[blocks[slot]] }, false)
		if _, exists := computer.alias[spelling]; !exists {
			computer.alias[spelling] = aliasEntry{final: finalOf[block], pure: pureOf[block]}
		}
	}
	finished := &finishedCluster{
		templates: make([]string, len(representative)),
		shapes:    make(map[string]bool, len(representative)),
		results:   make([]canonResult, len(representative)),
	}
	if computer.finished == nil {
		computer.finished = make(map[string]finishedBlock, len(representative))
	}
	for block, index := range representative {
		finished.templates[block] = computer.resolveTemplate(templates[index], func(slot int) string { return slotMark(blocks[slot]) }, true)
		finished.shapes[computer.resolveTemplate(templates[index], anySlot, true)] = true
		finished.results[block] = canonResult{final: finalOf[block], pure: pureOf[block]}
		if _, exists := computer.finished[finalOf[block]]; !exists {
			computer.finished[finalOf[block]] = finishedBlock{cluster: finished, block: block}
		}
	}
	return finished.results[blocks[0]]
}

func anySlot(int) string { return slotByte + "S" + slotByte }

// refine returns the block of each template. Every slot must be an index into templates.
func (computer *Computer) refine(templates []string) []int {
	labels := make([]string, len(templates))
	relabel := func(labelOf func(slot int) string) {
		for i, template := range templates {
			labels[i] = computer.resolveTemplate(template, labelOf, true)
		}
	}
	relabel(anySlot)
	blocks := assignOrdinals(labels)
	for round := 0; round <= len(templates); round++ {
		relabel(func(slot int) string { return slotMark(blocks[slot]) })
		next := assignOrdinals(labels)
		stable := samePartition(blocks, next)
		blocks = next
		if stable {
			break
		}
	}
	return blocks
}

// copiedResults returns the ids of the finished blocks a cluster copies, one per template, or nil when it is no copy.
// It is one whole or not at all, as each of its types reaches all the others, and then only of a cluster it points into.
func (computer *Computer) copiedResults(templates []string, exits []string) []canonResult {
	size := len(templates)
	compared := map[*finishedCluster]bool{}
	for _, exit := range exits {
		original := computer.finished[exit].cluster
		if compared[original] {
			continue
		}
		compared[original] = true
		// The original's blocks follow the cluster's own types.
		slotOf := func(slot int) string {
			if slot < size {
				return slotMark(slot)
			}
			if target := computer.finished[exits[slot-size]]; target.cluster == original {
				return slotMark(size + target.block)
			}
			return exits[slot-size]
		}
		both := make([]string, 0, size+len(original.templates))
		both = append(both, computer.resolveTemplate(templates[0], slotOf, true))
		// Skips the refinement of a big original no type here looks like.
		if !original.shapes[computer.resolveTemplate(both[0], anySlot, true)] {
			continue
		}
		for _, template := range templates[1:] {
			both = append(both, computer.resolveTemplate(template, slotOf, true))
		}
		for _, template := range original.templates {
			both = append(both, computer.resolveTemplate(template, func(slot int) string { return slotMark(size + slot) }, true))
		}
		blocks := computer.refine(both)
		results := make([]canonResult, 0, size)
		for _, block := range blocks[:size] {
			if match := slices.Index(blocks[size:], block); match >= 0 {
				results = append(results, original.results[match])
			}
		}
		if len(results) == size {
			return results
		}
	}
	return nil
}

// tokenKind is the kind a cycle token spells. `{a: A} & {b: B}` and `interface L extends Array<L> {x: string}` have a
// plain object's text, so the kind follows the text: the checker's kind would tell equal types apart.
func (computer *Computer) tokenKind(member *checker.Type, template string) reflection.ReflectionKind {
	kind := KindOf(computer.typeChecker, member)
	digits := len(template) - len(strings.TrimLeft(template, "0123456789"))
	number, err := strconv.Atoi(template[:digits])
	if err == nil && (kind == reflection.KindIntersection || number == int(reflection.KindObjectLiteral)) {
		return reflection.ReflectionKind(number)
	}
	return kind
}

// resolveTemplate's keepControl leaves framing and escapes in, for refinement labels; without it the text is a plain id.
func (computer *Computer) resolveTemplate(template string, resolveSlot func(slot int) string, keepControl bool) string {
	var b strings.Builder
	b.Grow(len(template))
	i := 0
	for i < len(template) {
		c := template[i]
		switch c {
		case escapeByte:
			if i+1 < len(template) {
				if keepControl {
					b.WriteByte(template[i])
					b.WriteByte(template[i+1])
				} else if template[i+1] == escapeByte {
					b.WriteByte(escapeByte)
				} else {
					b.WriteByte(template[i+1] &^ 0x10)
				}
				i += 2
				continue
			}
			b.WriteByte(c)
			i++
		case slotByte[0]:
			end := strings.IndexByte(template[i+1:], slotByte[0])
			if end < 0 {
				// Unterminated slot — unreachable by construction.
				b.WriteString(template[i:])
				return b.String()
			}
			slot, err := strconv.Atoi(template[i+1 : i+1+end])
			if err != nil {
				// Unreachable: slot marks are machine-written. Keeping the bytes beats corrupting the id silently.
				b.WriteString(template[i : i+2+end])
			} else {
				b.WriteString(resolveSlot(slot))
			}
			i += end + 2
		case runOpenByte[0]:
			memberStrings, next := computer.resolveRun(template, i+1, resolveSlot, keepControl)
			sort.Strings(memberStrings)
			if keepControl {
				b.WriteString(runOpenByte)
				b.WriteString(strings.Join(memberStrings, runSepByte))
				b.WriteString(runCloseByte)
			} else {
				b.WriteString(strings.Join(memberStrings, ","))
			}
			i = next
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// resolveRun parses one unordered run starting just past its opening byte, resolving each member fragment
// recursively (members may nest runs). Returns the resolved members and the index past the closing byte.
func (computer *Computer) resolveRun(template string, start int, resolveSlot func(slot int) string, keepControl bool) ([]string, int) {
	var memberStrings []string
	var current strings.Builder
	depth := 0
	i := start
	flush := func() {
		memberStrings = append(memberStrings, computer.resolveTemplate(current.String(), resolveSlot, keepControl))
		current.Reset()
	}
	for i < len(template) {
		c := template[i]
		switch c {
		case escapeByte:
			if i+1 < len(template) {
				current.WriteByte(template[i])
				current.WriteByte(template[i+1])
				i += 2
				continue
			}
			current.WriteByte(c)
			i++
		case runOpenByte[0]:
			depth++
			current.WriteByte(c)
			i++
		case runCloseByte[0]:
			if depth == 0 {
				if current.Len() > 0 || len(memberStrings) > 0 {
					flush()
				}
				return memberStrings, i + 1
			}
			depth--
			current.WriteByte(c)
			i++
		case runSepByte[0]:
			if depth == 0 {
				flush()
			} else {
				current.WriteByte(c)
			}
			i++
		default:
			current.WriteByte(c)
			i++
		}
	}
	// Unterminated run — unreachable by construction; flush what we have.
	if current.Len() > 0 || len(memberStrings) > 0 {
		flush()
	}
	return memberStrings, i
}

// assignOrdinals maps each label to its rank among the sorted distinct labels — canonical given canonical
// labels, and collision-free by construction (unlike hashing, which could silently merge non-bisimilar
// nodes).
func assignOrdinals(labels []string) []int {
	distinct := make([]string, len(labels))
	copy(distinct, labels)
	sort.Strings(distinct)
	distinct = compact(distinct)
	rank := make(map[string]int, len(distinct))
	for i, label := range distinct {
		rank[label] = i
	}
	out := make([]int, len(labels))
	for i, label := range labels {
		out[i] = rank[label]
	}
	return out
}

func compact(sorted []string) []string {
	out := sorted[:0]
	for i, s := range sorted {
		if i == 0 || s != sorted[i-1] {
			out = append(out, s)
		}
	}
	return out
}

// samePartition reports whether two ordinal assignments induce the same grouping: ordinal VALUES may
// permute between rounds while the partition is already stable, so compare group structure, not labels.
func samePartition(a, b []int) bool {
	firstA := make(map[int]int)
	firstB := make(map[int]int)
	for i := range a {
		ra, okA := firstA[a[i]]
		rb, okB := firstB[b[i]]
		if okA != okB {
			return false
		}
		if !okA {
			firstA[a[i]] = i
			firstB[b[i]] = i
			continue
		}
		if ra != rb {
			return false
		}
	}
	return true
}
