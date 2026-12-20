package typefunctions

import (
	"slices"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions/codenode"
)

// TestJoinStatementCodes_SameTextAsTheStringJoin: the node join prints what joinStatements printed on text and lists
// exactly the non-empty parts.
func TestJoinStatementCodes_SameTextAsTheStringJoin(t *testing.T) {
	cases := []struct {
		parts []string
		want  string
	}{
		{[]string{"a", "b"}, "a;b"},
		{[]string{"a;", "b"}, "a;b"},
		{[]string{"a}", "b"}, "a};b"},
		{[]string{"", "a", "", "b", ""}, "a;b"},
		{[]string{"a;", "b;", "c"}, "a;b;c"},
	}
	for _, row := range cases {
		parts := textCodes(row.parts)
		joined := joinStatementCodes(CodeE, parts...)
		if got := joined.Src(); got != row.want {
			t.Errorf("joinStatementCodes(%q) = %q, want %q", row.parts, got, row.want)
		}
		if joined.Type != CodeE {
			t.Errorf("joinStatementCodes(%q) type = %s, want the caller's E", row.parts, joined.Type)
		}
		var want []*codenode.Node
		for _, part := range parts {
			if !part.IsEmpty() {
				want = append(want, part.Node)
			}
		}
		if !slices.Equal(joined.Node.Children(), want) {
			t.Errorf("joinStatementCodes(%q) lists %d children, want the %d non-empty parts in order", row.parts,
				len(joined.Node.Children()), len(want))
		}
	}
}

func TestJoinStatementCodes_LoneAndEmptyParts(t *testing.T) {
	lone := RTCode{Node: textNode("a"), Type: CodeS}
	if joined := joinStatementCodes(CodeE, RTCode{Type: CodeS}, lone, RTCode{}); joined.Node != lone.Node || joined.Type != CodeE {
		t.Errorf("a lone part must come back as is with the caller's type, got %+v", joined)
	}
	if joined := joinStatementCodes(CodeS, RTCode{}, RTCode{}); !joined.IsEmpty() || joined.Type != CodeS {
		t.Errorf("all empty parts must join to an empty code, got %+v", joined)
	}
	if joined := joinStatementCodes(CodeS); !joined.IsEmpty() {
		t.Errorf("no parts must join to an empty code, got %+v", joined)
	}
}

// TestStatementEndCodes_SameTextAsTheStringSteps: the node steps add the `;` the string steps add, and add no node
// when they add no text.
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
