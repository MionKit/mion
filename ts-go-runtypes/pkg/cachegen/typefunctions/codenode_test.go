package typefunctions

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// TestJoinStatementCodes_ListsTheNonEmptyParts: walker_test's joinStatements table pins the text.
func TestJoinStatementCodes_ListsTheNonEmptyParts(t *testing.T) {
	for _, row := range [][]string{{"a", "b"}, {"a;", "b"}, {"a}", "b"}, {"", "a", "", "b", ""}, {"a;", "b;", "c"}} {
		parts := textCodes(row)
		joined := joinStatementCodes(parts...)
		var want []*codenode.Node
		for _, part := range parts {
			if !part.IsEmpty() {
				want = append(want, part.Node)
			}
		}
		if !slices.Equal(joined.Node.Children(), want) {
			t.Errorf("joinStatementCodes(%q) lists %d children, want the %d non-empty parts in order", row,
				len(joined.Node.Children()), len(want))
		}
	}
}

func TestJoinStatementCodes_LoneAndEmptyParts(t *testing.T) {
	lone := RTCode{Node: textNode("a"), Type: CodeS}
	if joined := joinStatementCodes(RTCode{Type: CodeS}, lone, RTCode{}); joined.Node != lone.Node {
		t.Errorf("a lone part must come back as is, got %+v", joined)
	}
	if joined := joinStatementCodes(RTCode{}, RTCode{}); !joined.IsEmpty() || joined.Type != CodeS {
		t.Errorf("all empty parts must join to an empty code, got %+v", joined)
	}
	if joined := joinStatementCodes(); !joined.IsEmpty() {
		t.Errorf("no parts must join to an empty code, got %+v", joined)
	}
}

func TestStatementEndCodes_SameTextAsTheStringSteps(t *testing.T) {
	cases := []struct {
		code, endStatement, fullStop string
	}{
		{"", ";", ""},
		{"a", "a;", "a;"},
		{"a;", "a;", "a;"},
		{"a}", "a};", "a}"},
	}
	for _, row := range cases {
		child := RTCode{Node: textNode(row.code), Type: CodeS}
		for _, step := range []struct {
			name string
			got  RTCode
			want string
		}{
			{"endStatementCode", endStatementCode(child), row.endStatement},
			{"fullStopCode", fullStopCode(child), row.fullStop},
		} {
			if got := step.got.Src(); got != step.want {
				t.Errorf("%s(%q) = %q, want %q", step.name, row.code, got, step.want)
			}
			if step.got.Type != CodeS {
				t.Errorf("%s(%q) type = %s, want the child's S", step.name, row.code, step.got.Type)
			}
			addsNothing := step.want == row.code
			if addsNothing && step.got.Node != child.Node {
				t.Errorf("%s(%q) adds nothing, so it must return the child itself", step.name, row.code)
			}
			if !addsNothing && child.Node != nil && !slices.Equal(step.got.Node.Children(), []*codenode.Node{child.Node}) {
				t.Errorf("%s(%q) must list the child", step.name, row.code)
			}
		}
	}
}

func TestTrimmedCode_KeepsTheNodeUnlessTheTrimChangesIt(t *testing.T) {
	kept := RTCode{Node: textNode("a;"), Type: CodeS}
	if trimmed := trimmedCode(kept); trimmed.Node != kept.Node {
		t.Errorf("nothing to trim: the node must stay listed, got %q", trimmed.Src())
	}
	padded := RTCode{Node: codenode.Wrap(" ", textNode("a"), " "), Type: CodeS}
	trimmed := trimmedCode(padded)
	if trimmed.Src() != "a" || trimmed.Node.Children() != nil || trimmed.Type != CodeS {
		t.Errorf("a changed trim must join as a text node of the trimmed print, got %q with %d children", trimmed.Src(),
			len(trimmed.Node.Children()))
	}
	if trimmed := trimmedCode(RTCode{Node: textNode("  "), Type: CodeS}); !trimmed.IsEmpty() {
		t.Errorf("a blank print must trim to an empty code, got %q", trimmed.Src())
	}
}

func TestCodeForWalker_NodeInNodeModePrintedInTextMode(t *testing.T) {
	node := RTCode{Node: codenode.Wrap("if (a) {", textNode("b"), "}"), Type: CodeS}
	nodeMode := &EmitContext{walker: &Walker{options: FamilyOptions{returnsNodes: true}}}
	if got := nodeMode.codeForWalker(node); got.Node != node.Node {
		t.Errorf("node mode must keep the node, got %+v", got)
	}
	for name, ctx := range map[string]*EmitContext{"text mode": {walker: &Walker{}}, "no walker": {}} {
		got := ctx.codeForWalker(node)
		if got.Node != nil || got.Code != "if (a) {b}" || got.Type != CodeS {
			t.Errorf("%s must print the node, got %+v", name, got)
		}
	}
}
