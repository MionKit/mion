package typefunctions

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// A property that union members share is checked once, and a parser builds it once.

// sharedProps are the properties that object members of one union declare with the same type id.
type sharedProps struct {
	// depth is the stack length at a member's own object: one nested deeper reads another value.
	depth int
	// members are the ids to inline in the union's body, where the locals are.
	members map[string]bool
	answers []*sharedAnswer
}

// sharedAnswer keeps what the first member to ask got, in locals of the union's body.
type sharedAnswer struct {
	name, childID string
	askedBy       []sharedAsk
	// state names the answer's local, built a parser's local for the value.
	state, built string
	check        *codenode.Node
}

// sharedAsk is one member's ask and the literal properties it tests before.
type sharedAsk struct {
	memberID string
	literals map[string]string
}

// sharing lets the members compiled before end is called share the properties they declare alike.
func (ctx *EmitContext) sharing(members []*reflection.RunType, depth int) (shared *sharedProps, end func()) {
	shared = collectSharedProps(members, depth, ctx)
	outer := ctx.walker.shared
	ctx.walker.shared = shared
	return shared, func() { ctx.walker.shared = outer }
}

func collectSharedProps(members []*reflection.RunType, depth int, ctx *EmitContext) *sharedProps {
	shared := &sharedProps{depth: depth, members: map[string]bool{}}
	var found []*sharedAnswer
	for _, ref := range members {
		member := ctx.ResolveRef(ref)
		if member == nil || !isObjectLikeKind(member.Kind) || ctx.walker.hasOverride(member) {
			continue
		}
		literals := map[string]string{}
		for _, child := range member.Children {
			prop := ctx.ResolveRef(child)
			if prop == nil || prop.Child == nil || prop.IsStatic || prop.Kind != reflection.KindProperty && prop.Kind != reflection.KindPropertySignature {
				continue
			}
			if literal, ok := requiredLiteral(prop, ctx); ok {
				literals[prop.Name] = literal
				continue
			}
			value := ctx.ResolveRef(prop.Child)
			if value == nil {
				continue
			}
			answer := findSharedAnswer(found, prop.Name, value.ID)
			if answer == nil {
				answer = &sharedAnswer{name: prop.Name, childID: value.ID}
				found = append(found, answer)
			}
			answer.askedBy = append(answer.askedBy, sharedAsk{memberID: member.ID, literals: maps.Clone(literals)})
		}
	}
	for _, answer := range found {
		// Only a type that can reach itself is shared: other types keep their code.
		if !mockOnLoop(&reflection.RunType{Kind: reflection.KindRef, ID: answer.childID}, ctx) {
			continue
		}
		sharers := answer.sharers()
		if len(sharers) == 0 {
			continue
		}
		shared.answers = append(shared.answers, answer)
		for _, id := range sharers {
			shared.members[id] = true
		}
	}
	return shared
}

func findSharedAnswer(answers []*sharedAnswer, name, childID string) *sharedAnswer {
	for _, answer := range answers {
		if answer.name == name && answer.childID == childID {
			return answer
		}
	}
	return nil
}

// sharers are the members with another asker that no literal tells apart from them.
func (answer *sharedAnswer) sharers() []string {
	var ids []string
	for _, one := range answer.askedBy {
		if slices.ContainsFunc(answer.askedBy, func(other sharedAsk) bool {
			return other.memberID != one.memberID && !toldApart(one.literals, other.literals)
		}) {
			ids = append(ids, one.memberID)
		}
	}
	return ids
}

func toldApart(one, other map[string]string) bool {
	for name, literal := range one {
		if otherLiteral, ok := other[name]; ok && otherLiteral != literal {
			return true
		}
	}
	return false
}

// inlinesShared: rt is a direct member of the union and shares a property.
func (w *Walker) inlinesShared(rt *reflection.RunType) bool {
	return w.shared != nil && len(w.Stack) == w.shared.depth && w.shared.members[rt.ID]
}

// sharedAnswerOf is nil unless the property is on a sharing member's own object; objectDepth is its stack length.
func (ctx *EmitContext) sharedAnswerOf(member *reflection.RunType, objectDepth int, name string, childRef *reflection.RunType) *sharedAnswer {
	shared, child := ctx.walker.shared, ctx.ResolveRef(childRef)
	if shared == nil || child == nil || objectDepth != shared.depth || !shared.members[member.ID] {
		return nil
	}
	return findSharedAnswer(shared.answers, name, child.ID)
}

// sharedCheck checks prop's value once for all the members that share it.
func (ctx *EmitContext) sharedCheck(prop *reflection.RunType) RTCode {
	var answer *sharedAnswer
	if objectDepth := len(ctx.walker.Stack) - 1; objectDepth > 0 {
		answer = ctx.sharedAnswerOf(ctx.walker.Stack[objectDepth-1].RT, objectDepth, prop.Name, prop.Child)
	}
	if answer == nil {
		return ctx.CompileChild(prop.Child, CodeE)
	}
	if answer.check == nil {
		check := ctx.CompileChild(prop.Child, CodeE)
		if check.Type == CodeNS || check.IsEmpty() {
			return check
		}
		answer.check, answer.state = check.Node, ctx.NextLocalVar("s")
		// Not `(s=check)`: V8 runs a tree of first members 10% slower with it.
		return expr(codenode.Group(answer.check, "?("+answer.state+"=true):("+answer.state+"=false)"))
	}
	return expr(codenode.Group(answer.state+"===undefined?("+answer.state+"=", answer.check, "):"+answer.state))
}

// States of a shared property in a parser: 0 is not asked yet.
const (
	sharedBuilt   = "1"
	sharedRefused = "2"
)

// sharedBuild runs parsed once for all sharers; a later one is refused with any error, as the union drops it.
func (ctx *EmitContext) sharedBuild(member *reflection.RunType, slot compactDeclaredSlot, item, accessor *codenode.Accessor, parsed RTCode) RTCode {
	answer := ctx.sharedAnswerOf(member, len(ctx.walker.Stack), slot.name, slot.childRef)
	if answer == nil || parsed.IsEmpty() {
		return parsed
	}
	first := answer.state == ""
	if first {
		answer.state, answer.built = ctx.NextLocalVar("s"), ctx.NextLocalVar("b")
	}
	build := codenode.Code(answer.state+"="+sharedRefused+";", fullStopCode(parsed).Node, answer.state+"="+sharedBuilt+";"+answer.built+"=", item, ";")
	if first {
		return statements(build)
	}
	return statements("if("+answer.state+"===0){", build, "}else if("+answer.state+"==="+sharedBuilt+")", item, "="+answer.built+";else ", throwInvalidAt(ctx, "union", accessor))
}

// declare writes the locals the members used, nil for none.
func (shared *sharedProps) declare(ctx *EmitContext) *codenode.Node {
	var out codenode.Builder
	for _, answer := range shared.answers {
		switch {
		case answer.built != "":
			out.Add("let "+answer.state+"=0,"+answer.built, codenode.Annotation(ctx.AnyType(), false), ";")
		case answer.state != "":
			out.Add("let "+answer.state, codenode.Annotation(ctx.walker.ts().only(codenode.UnionType(typeBoolean, typeUndefined)), false), ";")
		}
	}
	return out.Done()
}
