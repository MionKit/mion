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
//
// Known narrower residual (diverges today too, unreachable by the fuzz lane's two-sided fixtures): a later
// walk's cluster that pointer-references a member of a PREVIOUSLY closed, bisimilar-overlapping cluster
// embeds that member's finished id as an opaque leaf, so rotated hand-written partial duplications of one
// cycle can still spell differently. A session-level block registry would close it; deliberately not built.

import (
	"sort"
	"strconv"
	"strings"

	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// Template control bytes — valid only INSIDE template strings, never in final ids. User-provided bytes
// (literal values, member names, labels, enum discriminators, class names) are escaped in template mode by
// Computer.lit, so a literal type like "\x00S0\x00" cannot spoof a slot.
const (
	slotByte     = "\x00" // \x00<decimal slot index>\x00
	runOpenByte  = "\x01" // unordered run: \x01 member \x02 member … \x03
	runSepByte   = "\x02"
	runCloseByte = "\x03"
	// An id to bound at emission, see boundedText: \x04 id \x05.
	groupOpenByte  = "\x04"
	groupCloseByte = "\x05"
	escapeByte     = 0x1B // \x1b\x1b = literal \x1b; \x1b(b|0x10) = literal b
)

func slotMark(index int) string {
	return slotByte + strconv.Itoa(index) + slotByte
}

// clusterState marks a template-extraction re-walk: Compute resolves any child in slotOf to a placeholder.
type clusterState struct {
	slotOf map[*checker.Type]int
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

// lit escapes user-provided bytes when (and only when) a template extraction is active, so template control
// bytes stay unforgeable. Identity on every ordinary walk — acyclic ids keep their exact bytes.
func (computer *Computer) lit(s string) string {
	if computer.templating == nil {
		return s
	}
	if !strings.ContainsAny(s, "\x00\x01\x02\x03\x04\x05\x1b") {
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
		case c <= 0x05:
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

// canonicalizeCluster caches the canonical id of every member of an SCC cluster (root, and interior: the pointers popped
// uncacheable since it was pushed) and registers the blocks' composition spellings. rawBase, the discarded raw unroll,
// is returned only on a depth-cap abort (the cache layer discards and diagnoses that walk anyway).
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

	// The member frame is a defense: a checker query minting a FRESH pointer mid-template computes normally, and a fresh
	// spiral hits the depth backstop.
	templates := make([]string, len(members))
	kinds := make([]reflection.ReflectionKind, len(members))
	saved := computer.templating
	computer.templating = &clusterState{slotOf: slotOf}
	for i, member := range members {
		computer.pushFrame(member)
		templates[i] = computer.dispatch(member)
		computer.popFrame()
		kinds[i] = computer.tokenKind(member, templates[i])
		if computer.depthExceeded {
			break
		}
	}
	computer.templating = saved
	if computer.depthExceeded {
		return canonResult{final: rawBase, pure: rawBase}
	}

	blocks := make([]int, len(members))
	labels := make([]string, len(members))
	relabel := func(labelOf func(slot int) string) {
		for i, template := range templates {
			labels[i] = computer.resolveTemplate(template, labelOf, true)
		}
	}
	relabel(func(int) string { return slotByte + "S" + slotByte })
	blocks = assignOrdinals(labels)
	for round := 0; round <= len(members); round++ {
		relabel(func(slot int) string { return slotByte + strconv.Itoa(blocks[slot]) + slotByte })
		next := assignOrdinals(labels)
		if samePartition(blocks, next) {
			blocks = next
			break
		}
		blocks = next
	}
	representative := make(map[int]int, len(members))
	for i, block := range blocks {
		if _, ok := representative[block]; !ok {
			representative[block] = i
		}
	}

	// Rooted emissions. ok is false past a limit, which counts structure alone: bisimilar clusters cross it together.
	// Too deep latches here too, or a group would resolve or fail depending on the member read first.
	isUnion := func(block int) bool { return kinds[representative[block]] == reflection.KindUnion }
	emit := func(rootBlock int, suffixOf func(block int) string) (text string, ok bool) {
		expansions := 0
		ok = true
		var emitBlock func(block int, stack []int, depth int) string
		emitBlock = func(block int, stack []int, depth int) string {
			expansions++
			ok = ok && expansions <= maxClusterExpansions
			if ok && depth >= maxWalkDepth {
				computer.depthExceeded = true
				ok = false
			}
			if !ok {
				return ""
			}
			stack = append(stack, block)
			if !isUnion(block) {
				depth++
			}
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
	return canonResult{final: finalOf[blocks[0]], pure: pureOf[blocks[0]]}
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

// resolveTemplate walks a template string, replacing slot placeholders via resolveSlot and resolving
// unordered runs (members resolved recursively, then sorted, then comma-joined) and groups. keepControl keeps the
// framing and escape sequences intact so refinement labels stay in template space; emission
// (keepControl=false) unescapes user bytes and joins runs with `,` to give a plain structural id.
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
				// Unreachable by construction (slot marks are machine-written);
				// keep the bytes rather than corrupt the id silently.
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
		case groupOpenByte[0]:
			end := groupEnd(template, i+1)
			inner := computer.resolveTemplate(template[i+1:end], resolveSlot, keepControl)
			if keepControl {
				b.WriteString(groupOpenByte + inner + groupCloseByte)
			} else {
				b.WriteString(boundedID(inner))
			}
			i = end + 1
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}

// groupEnd returns the index of the byte closing the group whose text starts at start.
func groupEnd(template string, start int) int {
	depth := 0
	for i := start; i < len(template); i++ {
		switch template[i] {
		case escapeByte:
			i++
		case groupOpenByte[0]:
			depth++
		case groupCloseByte[0]:
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	// Unterminated group: unreachable by construction.
	return len(template)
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
