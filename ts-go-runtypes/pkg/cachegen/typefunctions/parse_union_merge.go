package typefunctions

import (
	"slices"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// parse_union_merge.go parses an untagged union whose members declare different keys: the first member that fits gives
// the value, and each later one that fits adds the keys no fitting member before it declares.

// laterKeys lists, per object member, the merged props it lacks and a later member fitting the same wire may add.
// Nil when a parser refuses undeclared keys: there a fitting member declares them all.
func (layout FlatLayout) laterKeys(checkMemberKeys bool, ctx *EmitContext) [][]int {
	if checkMemberKeys || ctx.ChecksUnknownKeys() {
		return nil
	}
	keys, found := make([][]int, len(layout.ObjectMembers)), false
	for member := range layout.ObjectMembers {
		for i, mp := range layout.MergedProps {
			if mp.candidateOf(member) < 0 && slices.ContainsFunc(mp.members(), func(later int) bool {
				return later > member && layout.mayFitTogether(member, later, ctx)
			}) {
				keys[member], found = append(keys[member], i), true
			}
		}
	}
	if !found {
		return nil
	}
	return keys
}

// mayFitTogether: no key both members require tells their wires apart.
func (layout FlatLayout) mayFitTogether(one, two int, ctx *EmitContext) bool {
	first, second := layout.memberProps(one, ctx), layout.memberProps(two, ctx)
	return !slices.ContainsFunc(layout.MergedProps, func(mp FlatMergedProp) bool {
		prop, other := first[mp.Name], second[mp.Name]
		if prop == nil || other == nil || prop.Optional || other.Optional || keyMayBeMissing(prop.Child, ctx) || keyMayBeMissing(other.Child, ctx) {
			return false
		}
		return !mp.shareWire(mp.candidateOf(one), mp.candidateOf(two))
	})
}

func (mp FlatMergedProp) members() []int {
	var members []int
	for _, cand := range mp.Candidates {
		members = append(members, cand.Members...)
	}
	return members
}

// unionMerge is the state of an untagged union's object arms when several may fit.
type unionMerge struct {
	ctx       *EmitContext
	layout    FlatLayout
	src       *codenode.Accessor
	laterKeys [][]int
	// runs comes from objectMemberRuns: one shape each, so a run's first member declares its keys.
	runs [][]int
	// fits names each run's emitted flag.
	fits []string
}

func anyOf(flags []string) *codenode.Node {
	some := codenode.List{Separator: "||"}
	for _, flag := range flags {
		some.Add(codenode.Atom(flag))
	}
	return some.Done()
}

func newUnionMerge(ctx *EmitContext, layout FlatLayout, src *codenode.Accessor, laterKeys, runs [][]int) unionMerge {
	merge := unionMerge{ctx: ctx, layout: layout, src: src, laterKeys: laterKeys, runs: runs}
	for range runs {
		merge.fits = append(merge.fits, ctx.NextLocalVar("fit"))
	}
	return merge
}

// settles: the run fits first and the wire holds no key a later one may add. Nil when always.
func (merge unionMerge) settles(run int) *codenode.Node {
	checks := codenode.List{Separator: "&&"}
	for _, earlier := range merge.fits[:run] {
		checks.Item("!"+earlier, nil, "")
	}
	for _, key := range merge.laterKeys[merge.runs[run][0]] {
		checks.Add(codenode.Not(namedPropertyInTest(merge.layout.MergedProps[key].Name, merge.src)))
	}
	return checks.Done()
}

// addKeys joins what write returns for each key of the run that no fitting run before it declares.
func (merge unionMerge) addKeys(run int, write func(mp FlatMergedProp) *codenode.Node) *codenode.Node {
	var out codeBuilder
	for _, mp := range merge.layout.MergedProps {
		if mp.candidateOf(merge.runs[run][0]) < 0 {
			continue
		}
		var owners []string
		for earlier := range run {
			if mp.candidateOf(merge.runs[earlier][0]) >= 0 {
				owners = append(owners, merge.fits[earlier])
			}
		}
		if len(owners) == run {
			continue
		}
		written := write(mp)
		if written != nil && len(owners) > 0 {
			out.add("if(", codenode.Not(anyOf(owners)), ")")
		}
		out.node(written)
	}
	return out.done(CodeS).Node
}

// dropOtherNames deletes inherited names another run set to `undefined`, once a run declares every key result holds.
func (merge unionMerge) dropOtherNames(result *codenode.Accessor) *codenode.Node {
	if !merge.layout.restoresInheritedName() {
		return nil
	}
	var arms []*codenode.Node
	dropping := 0
	for run, members := range merge.runs {
		declares := codenode.List{Separator: "&&"}
		declares.Add(merge.fits[run])
		var dropped codenode.Builder
		for _, mp := range merge.layout.MergedProps {
			if mp.candidateOf(members[0]) >= 0 {
				continue
			}
			key := result.Member(mp.Name, mp.IsSafeName)
			if len(mp.RestoresKeyIn) > 0 && isInheritedPropertyName(mp.Name) {
				declares.Add(codenode.Not(codenode.Group(ownValueTest(mp.Name, result, key))))
				dropped.Add("delete ", key, ";")
				dropping = run + 1
			} else {
				declares.Add(codenode.Not(codenode.Group(namedPropertyInTest(mp.Name, result))))
			}
		}
		arms = append(arms, codenode.Code("if(", declares.Done(), "){", dropped.Done(), "}"))
	}
	// A run after the last one that drops needs no arm.
	return codenode.Join(arms[:dropping], "else ")
}

// parseRun parses src into local; mutate skips a group's checks, as its test arm ran them.
func (merge unionMerge) parseRun(run int, strategy parseStrategy) (local *codenode.Accessor, code *codenode.Node, ok bool) {
	ctx, members := merge.ctx, merge.runs[run]
	first := merge.layout.ObjectMembers[members[0]]
	var parsed RTCode
	if len(members) == 1 {
		local, parsed, ok = compileUnionObjectMemberParse(ctx, first, "el", merge.src, strategy)
	} else {
		local = ctx.element("el", merge.src)
		defer ctx.provingCopy(local, merge.src)()
		parsed = compileGroupBase(first.Resolved, ctx, local, strategy, true)
		ok = parsed.Type != CodeNS
	}
	if !ok {
		return nil, nil, false
	}
	var out codeBuilder
	out.add("let ", local, codenode.Annotation(ctx.AnyType(), false), "=", merge.src, ";", fullStopCode(parsed).Node)
	if len(members) > 1 && strategy != parseStrategyMutate {
		var resolved []*reflection.RunType
		for _, member := range members {
			resolved = append(resolved, merge.layout.ObjectMembers[member].Resolved)
		}
		if check, unconstrained := emitGroupedPostConstraintPred(resolved, ctx, local); !unconstrained {
			out.add("if(", codenode.Not(check), ")", throwInvalidAt(ctx, "union", merge.src))
		}
	}
	return local, out.done(CodeS).Node, true
}

// tryArm runs body when the run may fit; a refused wire moves on to the next one.
func (merge unionMerge) tryArm(run int, subSlots []parseSubWrapSlot, body *codenode.Node) RTCode {
	ctx, resolved := merge.ctx, merge.layout.ObjectMembers[merge.runs[run][0]].Resolved
	errVar := ctx.NextLocalVar("e")
	arm := statements("try{", body, "}catch("+errVar+"){if(!", ctx.utl(), ".isInvalid("+errVar+"))throw "+errVar+"}")
	if guard := allOf(allGrouped(memberSubWrapChecks(resolved, subSlots, ctx)), looseCheckGate(resolved, ctx, merge.src)); guard != nil {
		return ifCode(guard, "{", arm, "}")
	}
	return arm
}

// emitArms leaves src unchanged, so a later run's keys are copied from its own result.
func (merge unionMerge) emitArms(v *codenode.Accessor, subSlots []parseSubWrapSlot, label string, strategy parseStrategy) (RTCode, bool) {
	ctx, kept := merge.ctx, merge.ctx.element("kept", merge.src)
	var out codeBuilder
	last, drops := len(merge.runs)-1, merge.dropOtherNames(kept)
	flags := merge.fits[:last]
	if drops != nil {
		flags = merge.fits
	}
	out.add("let ", kept, codenode.Annotation(ctx.AnyType(), false), ";let "+strings.Join(flags, "=false,")+"=false;")
	for run := range merge.runs {
		local, parsed, ok := merge.parseRun(run, strategy)
		if !ok {
			return RTCode{}, false
		}
		var arm codeBuilder
		arm.node(parsed)
		if run < len(flags) {
			arm.text(merge.fits[run] + "=true;")
		}
		settles := merge.settles(run)
		if settles != nil {
			arm.ifNode(settles)
		}
		arm.add("{", v, "=", local, ";break "+label+"}")
		switch {
		case settles == nil:
		case run == 0:
			arm.add(kept, "=", local, ";")
		default:
			// Copied first: the kept result may be the wire itself.
			added := codenode.Code(kept, "={...", kept, "};", merge.addKeys(run, func(mp FlatMergedProp) *codenode.Node {
				return codenode.Code("if(", namedPropertyInTest(mp.Name, local), ")",
					kept.Member(mp.Name, mp.IsSafeName), "=", local.Member(mp.Name, mp.IsSafeName), ";")
			}))
			if len(merge.laterKeys[merge.runs[run][0]]) > 0 {
				added = codenode.Code("if(", kept, "===undefined)", kept, "=", local, ";else{", added, "}")
			}
			arm.node(added)
		}
		out.code(merge.tryArm(run, subSlots, arm.done(CodeS).Node))
	}
	out.add("if(", kept, "!==undefined){", drops, v, "=", kept, ";break "+label+"}")
	return out.done(CodeS), true
}

// emitArmsInPlace tests the runs before any rewrite: a rewritten key fits no other run.
func (merge unionMerge) emitArmsInPlace(v *codenode.Accessor, subSlots []parseSubWrapSlot, label string) (RTCode, bool) {
	ctx, src, tests := merge.ctx, merge.src, merge.ctx.NextLocalVar("t")
	var out, rewrites, added codeBuilder
	out.text("let " + strings.Join(merge.fits, "=false,") + "=false;" + tests + ":{")
	for run, members := range merge.runs {
		var test *codenode.Node
		compileChild := compileParseChild
		if len(members) == 1 {
			probe := ctx.registerRTLookup(ctx.CrossFamilyVariantHash("parseClone") + "_" + merge.layout.ObjectMembers[members[0]].Resolved.ID)
			test = codenode.Code(probe, "?.fn(", src, ");")
		} else {
			// The run's members differ by checks alone, already passed.
			compileChild = compileParseBaseChild(parseStrategyMutate)
			var ok bool
			if _, test, ok = merge.parseRun(run, parseStrategyClone); !ok {
				return RTCode{}, false
			}
		}
		var arm codeBuilder
		arm.node(test)
		arm.text(merge.fits[run] + "=true;")
		if settles := merge.settles(run); settles != nil {
			arm.ifNode(settles)
		}
		arm.text("break " + tests + ";")
		out.code(merge.tryArm(run, subSlots, arm.done(CodeS).Node))

		first := codenode.List{Separator: "&&"}
		first.Add(merge.fits[run])
		for _, earlier := range merge.fits[:run] {
			first.Add("!" + earlier)
		}
		ok := true
		if !parsesAsRead(merge.layout.ObjectMembers[members[0]].Resolved, ctx) {
			local, rewrite, compiled := merge.parseRun(run, parseStrategyMutate)
			if !compiled {
				return RTCode{}, false
			}
			rewrites.add("if(", first.Done(), "){", rewrite, v, "=", local, "}")
		}
		if run == 0 {
			continue
		}
		keys := merge.addKeys(run, func(mp FlatMergedProp) *codenode.Node {
			read, cand := src.Member(mp.Name, mp.IsSafeName), mp.Candidates[mp.candidateOf(members[0])]
			writesKey := isInheritedPropertyName(mp.Name) && slices.Contains(mp.RestoresKeyIn, members[0])
			if parsesAsRead(cand.Resolved, ctx) {
				if writesKey {
					return codenode.Code("if(", codenode.Not(namedPropertyInTest(mp.Name, src)), ")", read, "=undefined;")
				}
				return nil
			}
			el, child, compiled := compileChild(ctx, cand.ChildRef, "el", read)
			ok = ok && compiled
			parsed := codenode.Code("if(", namedPropertyPresenceTest(mp.Name, src, read), "){let ", el, "=", read, ";", fullStopCode(child).Node, read, "=", el, "}")
			if writesKey {
				return codenode.Code(parsed, "else ", read, "=undefined;")
			}
			return parsed
		})
		if !ok {
			return RTCode{}, false
		}
		if keys != nil {
			added.add("if("+merge.fits[run]+"&&", codenode.Group(anyOf(merge.fits[:run])), "){", keys, "}")
		}
	}
	out.add("}", rewrites.done(CodeS).Node, added.done(CodeS).Node, merge.dropOtherNames(src))
	out.text("if(" + strings.Join(merge.fits, "||") + ")break " + label + ";")
	return out.done(CodeS), true
}

// parsesAsRead: a wire that fits rt is already its value.
func parsesAsRead(rt *reflection.RunType, ctx *EmitContext) bool {
	if !isJsonCompatible(rt, ctx) || restoresDroppedKey(rt, ctx) || !isNoopForFormatTransform(rt, ctx) {
		return false
	}
	overridden := false
	reflection.WalkGraph(rt, ctx.walker.RefTable, func(node *reflection.RunType) reflection.WalkAction {
		if overrideHashForTag(node, parseFamilyTag(ctx)) != "" {
			overridden = true
			return reflection.WalkStop
		}
		return reflection.WalkContinue
	})
	return !overridden
}
