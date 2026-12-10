package resolver_test

import (
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const scriptcCastUserType = `export interface User { id: number; name: string; active?: boolean }`

func scanScriptcCast(t *testing.T, body string) protocol.Site {
	t.Helper()
	session := setupInline(t, map[string]string{
		"index.ts": `import {createScriptcCastFn} from '@mionjs/run-types';
` + scriptcCastUserType + "\n" + body + "\n",
	})
	resp := session.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"index.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if len(resp.Sites) != 1 {
		t.Fatalf("expected 1 site, got %d", len(resp.Sites))
	}
	return resp.Sites[0]
}

func TestScriptcCast_Static(t *testing.T) {
	site := scanScriptcCast(t, `export const toUser = createScriptcCastFn<User>();`)
	if site.FnId != operations.PlainHash("scriptcCast") {
		t.Errorf("FnHash = %q, want %q", site.FnId, operations.PlainHash("scriptcCast"))
	}
	assertHashID(t, site.ID)
}

func TestScriptcCast_Reflection(t *testing.T) {
	site := scanScriptcCast(t, `const sample: User = {id: 1, name: 'Ada'};
export const toUser = createScriptcCastFn(sample);`)
	if site.FnId != operations.PlainHash("scriptcCast") {
		t.Errorf("FnHash = %q, want %q", site.FnId, operations.PlainHash("scriptcCast"))
	}
	assertHashID(t, site.ID)
}

func TestScriptcCast_FormEquivalence(t *testing.T) {
	staticSite := scanScriptcCast(t, `export const toUser = createScriptcCastFn<User>();`)
	valueSite := scanScriptcCast(t, `const sample: User = {id: 1, name: 'Ada'};
export const toUser = createScriptcCastFn(sample);`)
	if staticSite.ID != valueSite.ID {
		t.Errorf("static ID %q != reflection ID %q", staticSite.ID, valueSite.ID)
	}
	if staticSite.FnId != valueSite.FnId {
		t.Errorf("static FnHash %q != reflection FnHash %q", staticSite.FnId, valueSite.FnId)
	}
}
