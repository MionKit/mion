package typefunctions

import (
	"maps"
	"slices"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// union_shared_props.go checks a property shared by members of a union once, and a parser builds it once.

// sharedProps are the properties two or more object members of the union being compiled declare with one type id.
type sharedProps struct {
	// depth is the stack length while such a member's object is emitted: one nested deeper reads another value.
	depth int
	// members are the ids whose body must be inside the union's, where the locals are.
	members map[string]bool
	answers []*sharedAnswer
}

// sharedAnswer keeps what the first member to ask got, in locals of the union's own body.
type sharedAnswer struct {
	name, childID string
	askedBy       []sharedAsk
	// state is the local for the answer, built the parser's for the value.
	state, built string
	check        *codenode.Node
}

// sharedAsk is one member's ask, and the literal properties that member tests before it.
type sharedAsk struct {
	memberID string
	literals map[string]string
}

// sharing lets the object members compiled until end is called share the properties they declare alike.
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
		// Only a type that can reach itself is shared: the code of any other stays as it is.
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

// sharers are the members no literal property tells apart from every other one that asks.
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

// inlinesShared: rt is a member of the union being compiled that shares a property.
func (w *Walker) inlinesShared(rt *reflection.RunType) bool {
	return w.shared != nil && len(w.Stack) == w.shared.depth && w.shared.members[rt.ID]
}

// sharedAnswerOf is nil unless the property belongs to the own object of a member that shares, objectDepth being its stack length.
func (ctx *EmitContext) sharedAnswerOf(member *reflection.RunType, objectDepth int, name string, childRef *reflection.RunType) *sharedAnswer {
	shared, child := ctx.walker.shared, ctx.ResolveRef(childRef)
	if shared == nil || child == nil || objectDepth != shared.depth || !shared.members[member.ID] {
		return nil
	}
	return findSharedAnswer(shared.answers, name, child.ID)
}

// sharedCheck is the check of prop's value, asked once for all the members that share it.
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

// The states of a shared property in a parser: 0 is not asked yet.
const (
	sharedBuilt   = "1"
	sharedRefused = "2"
)

// sharedBuild reads slot's value into item with parsed, once for all the members that share it.
// A later member only needs to be refused again: the union drops every member's error.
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
