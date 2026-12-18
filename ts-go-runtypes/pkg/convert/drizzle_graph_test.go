package convert

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// TestSpecFromGraph_MissingReferencesActionsRefuses: an actions slot that resolves to nothing refuses, never panics.
func TestSpecFromGraph_MissingReferencesActionsRefuses(t *testing.T) {
	prop := func(name string, child *reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindPropertySignature, Name: name, Child: child}
	}
	object := func(props ...*reflection.RunType) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindObjectLiteral, Children: props}
	}
	literal := func(value string) *reflection.RunType {
		return &reflection.RunType{Kind: reflection.KindLiteral, Literal: value}
	}
	target := &reflection.RunType{Kind: reflection.KindTupleMember, Child: object(prop("table", literal("users")), prop("column", literal("id")))}
	references := &reflection.RunType{Kind: reflection.KindTuple, Children: []*reflection.RunType{target, {Kind: reflection.KindRef, ID: "missing"}}}
	spec := object(prop("fn", literal("integer")), prop("config", object(prop("references", references))))
	root := object(prop(sentinelTable, literal("users")), prop("name", literal("users")),
		prop("columns", object(prop("id", object(prop(sentinelColSpec, spec))))))
	resolved := &resolvedDecl{Node: root, Resolve: func(string) *reflection.RunType { return nil }}
	_, diag := specFromGraph(resolved, &declaration{Name: "UsersTable"}, nil, "pgTable", &drizzleFileInfo{}, drizzleDeps{})
	if diag == nil || !strings.Contains(diag.Message, "malformed references prop") {
		t.Fatalf("want the malformed references refusal, got %v", diag)
	}
}
