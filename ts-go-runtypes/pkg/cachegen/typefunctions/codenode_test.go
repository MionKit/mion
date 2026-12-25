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
		children := joined.Node.Children()
		listed := 0
		for _, part := range parts {
			if part.IsEmpty() {
				continue
			}
			if listed >= len(children) || (children[listed] != part.Node && !slices.Contains(children[listed].Children(), part.Node)) {
				t.Errorf("joinStatementCodes(%q) does not list %q at %d", row, part.Node.Src(), listed)
			}
			listed++
		}
		if listed != len(children) {
			t.Errorf("joinStatementCodes(%q) lists %d children, want the %d non-empty parts", row, len(children), listed)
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

func TestFullStopCode_EndsAStatementOnce(t *testing.T) {
	for code, want := range map[string]string{"": "", "a": "a;", "a;": "a;", "a}": "a}"} {
		child := RTCode{Node: textNode(code), Type: CodeS}
		got := fullStopCode(child)
		if got.Node.Src() != want || got.Type != CodeS {
			t.Errorf("fullStopCode(%q) = %q of type %s, want %q of the child's type S", code, got.Node.Src(), got.Type, want)
		}
		if want == code && got.Node != child.Node {
			t.Errorf("fullStopCode(%q) adds nothing, so it must return the child itself", code)
		}
		if want != code && !slices.Equal(got.Node.Children(), []*codenode.Node{child.Node}) {
			t.Errorf("fullStopCode(%q) must list the child", code)
		}
	}
}

func textCodes(parts []string) []RTCode {
	codes := make([]RTCode, len(parts))
	for i, part := range parts {
		codes[i] = RTCode{Node: textNode(part), Type: CodeS}
	}
	return codes
}
