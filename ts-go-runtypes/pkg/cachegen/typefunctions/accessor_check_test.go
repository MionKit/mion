package typefunctions

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// spelledFamilies build every accessor as a value, so no text of theirs may spell a local.
var spelledFamilies = []string{
	"validate", "validateStrict", "validateUnionKeys",
	"validationErrors", "validationErrorsStrict", "validationErrorsUnionKeys",
	"prepareForJsonMutate", "formatTransform",
}

func recordLocal(walker *Walker, local *codenode.Accessor) {
	record := frameRecordFor(walker)
	record.locals = append(record.locals, local)
}

// respell builds an accessor's text again from its facts, apart from the constructors that set it.
func respell(accessor *codenode.Accessor) string {
	base := ""
	if accessor.Base() != nil {
		base = accessor.Base().Text()
	}
	switch accessor.Step() {
	case codenode.StepArgument, codenode.StepCounter, codenode.StepKey, codenode.StepElement, codenode.StepRaw:
		return accessor.Text()
	case codenode.StepMember:
		if accessor.InBrackets() {
			return base + "[" + quoteJS(accessor.Name()) + "]"
		}
		if !reflection.IsSafeName(accessor.Name()) {
			return "a bare name that is no identifier: " + accessor.Name()
		}
		return base + "." + accessor.Name()
	case codenode.StepPosition:
		return base + "[" + strconv.Itoa(accessor.Position()) + "]"
	case codenode.StepIndex:
		return base + "[" + accessor.Item().Text() + "]"
	case codenode.StepFromEnd:
		return base + "[(" + base + ".length - " + strconv.Itoa(accessor.Position()) + ")]"
	case codenode.StepUnwrap, codenode.StepBeforeUnwrap:
		return base
	case codenode.StepView:
		// A view's surrounding text is no fact: only its base is checked.
		if !strings.Contains(accessor.Text(), base) {
			return "a view that does not hold " + base
		}
		return accessor.Text()
	}
	panic("unreachable")
}

// checkAccessors: every accessor leaf prints what its facts say, and lists the locals a scan of its text finds.
func checkAccessors(walker *Walker, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	for _, node := range nodes {
		accessor := node.Accessor()
		if accessor == nil {
			continue
		}
		if want := respell(accessor); accessor.Text() != want {
			fail(node, fmt.Sprintf("an accessor prints %q, but its steps say %q", accessor.Text(), want))
		}
		if accessor.Step() == codenode.StepArgument {
			continue
		}
		listed, scanned := accessorTexts(accessor.AppendLocals(nil, walker.scanLocals)), accessorTexts(walker.scanLocals(accessor.Text()))
		// A result object has a fixed name, no allocated one.
		listed = slices.DeleteFunc(listed, func(name string) bool { return !walker.isAllocatedLocal(name) })
		if !slices.Equal(listed, scanned) {
			fail(node, fmt.Sprintf("an accessor lists the locals %v, but its text holds %v", listed, scanned))
		}
	}
}

func accessorTexts(accessors []*codenode.Accessor) []string {
	texts := make([]string, len(accessors))
	for i, accessor := range accessors {
		texts[i] = accessor.Text()
	}
	return texts
}

// checkSpelledLocals: a node's own text never spells a local, so a walk over the leaves finds every read.
func checkSpelledLocals(record *poppedFrameRecord, nodes []*codenode.Node, fail func(*codenode.Node, string)) {
	covered := slices.ContainsFunc(spelledFamilies, func(key string) bool {
		return FamilyByKey(key).Emitter == record.walker.Emitter
	})
	if !covered || len(record.locals) == 0 {
		return
	}
	locals := map[string]bool{}
	for _, local := range record.locals {
		locals[local.Text()] = true
	}
	for _, node := range nodes {
		for _, name := range identifiersIn(codenode.OwnText(node)) {
			if locals[name] {
				fail(node, fmt.Sprintf("a text spells the local %s", name))
			}
		}
	}
}

func TestTreeCheck_FailsOnALocalSpelledAsText(t *testing.T) {
	saved := spelledFamilies
	spelledFamilies = []string{"validate"}
	t.Cleanup(func() { spelledFamilies = saved })
	build := func(spelling any) (*Walker, *codenode.Node) {
		walker := &Walker{FnName: "broken", Emitter: FamilyByKey("validate").Emitter, localVarCounters: map[string]int{}}
		counter := walker.getEmitContext(atText("v")).counter("i")
		if spelling == nil {
			spelling = counter
		}
		return walker, codenode.Code("for (let ", spelling, " = 0;;) {x['i0'] = v.i0}")
	}
	walker, listed := build(nil)
	listed.Src()
	checkFactoryTree(walker.FnName, listed)
	walker, text := build("i0")
	expectTreeCheckPanicFor(t, walker.FnName, text, "a text spells the local i0")
}

// checkCtxFnParams: the parameters an accessor lists are the ones a scan of its text would find.
func checkCtxFnParams(walker *Walker, accessor *codenode.Accessor, params []*codenode.Accessor) {
	var want []string
	for _, arg := range walker.Emitter.Args() {
		want = append(want, arg.Name)
	}
	for _, name := range identifiersIn(accessor.Text()) {
		if walker.isAllocatedLocal(name) && !slices.Contains(want, name) {
			want = append(want, name)
		}
	}
	if got := accessorTexts(params); !slices.Equal(got, want) {
		panic(fmt.Sprintf("tree check: %s: a function hoisted at %q takes %v, but the text reads %v", walker.FnName, accessor.Text(), got, want))
	}
}

func TestTreeCheck_FailsOnAHoistMissingALocal(t *testing.T) {
	walker := newTestWalker()
	item := codenode.Argument("v").Index(codenode.Counter(walker.nextLocalVar("i")))
	walker.ctxFnParams(item)
	defer func() {
		if problem := fmt.Sprint(recover()); !strings.Contains(problem, `hoisted at "v[i0]" takes [v], but the text reads [v i0]`) {
			t.Errorf("the check panicked with %q", problem)
		}
	}()
	checkCtxFnParams(walker, item, []*codenode.Accessor{codenode.Argument("v")})
}

func rawAccessors(texts ...string) []*codenode.Accessor {
	accessors := make([]*codenode.Accessor, len(texts))
	for i, text := range texts {
		accessors[i] = codenode.Raw(text)
	}
	return accessors
}
