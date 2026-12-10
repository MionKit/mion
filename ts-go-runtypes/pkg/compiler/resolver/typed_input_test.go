package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/operations"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/program"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/resolver"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

const typedInputDTS = `declare module '@mionjs/run-types' {
  export type InjectTypeFnArgs<T, Fn extends string> = string & {readonly __rtInjectTypeFnArgsBrand?: T; readonly __rtInjectTypeFnArgsFn?: Fn};
  export type CompTimeFnArgs<T> = T & {readonly __rtCompTimeFnArgsBrand?: never};
  export interface ValidateOptions {
    rejectCircularRefs?: boolean;
    checkUnknowns?: boolean;
    checkUnionUnknowns?: boolean;
    numberMode?: 'isFinite' | 'typeof' | 'notNaN';
    typedInput?: boolean;
  }
  export interface ParseOptions extends Omit<ValidateOptions, 'typedInput'> { strategy?: 'clone' | 'mutate' | 'compact' }
  export function createValidateFn<T>(val?: T, options?: CompTimeFnArgs<ValidateOptions>, id?: InjectTypeFnArgs<T, 'validate'>): (v: T) => boolean;
  export function createGetValidationErrorsFn<T>(val?: T, options?: CompTimeFnArgs<ValidateOptions>, id?: InjectTypeFnArgs<T, 'validationErrors'>): (v: T) => unknown[];
  export function createParseFn<T>(val?: T, options?: CompTimeFnArgs<ParseOptions>, id?: InjectTypeFnArgs<T, 'parseClone'>): (v: unknown) => T;
}
`

func wantOpFnId(t *testing.T, opName string, rejectCircular bool, optionNames ...string) string {
	t.Helper()
	op, ok := operations.ByName(opName)
	if !ok {
		t.Fatalf("%s op not registered", opName)
	}
	return operations.FnHashFor(op, optionNames, "", rejectCircular)
}

func TestTypedInput_StaticForm(t *testing.T) {
	const code = `import {createValidateFn, createGetValidationErrorsFn, createParseFn} from '@mionjs/run-types';
interface User { name: string; age: number }
createValidateFn<User>();
createValidateFn<User>(undefined, {typedInput: false});
createValidateFn<User>(undefined, {typedInput: true});
createValidateFn<User>(undefined, {typedInput: true, numberMode: 'typeof'});
createValidateFn<User>(undefined, {typedInput: true, checkUnknowns: true});
createValidateFn<User>(undefined, {typedInput: true, rejectCircularRefs: true});
createGetValidationErrorsFn<User>();
createGetValidationErrorsFn<User>(undefined, {typedInput: true});
createGetValidationErrorsFn<User>(undefined, {typedInput: true, checkUnknowns: true});
createParseFn<User>(undefined, {typedInput: true} as any);
`
	r := setupInline(t, map[string]string{"runtypes.d.ts": typedInputDTS, "call.ts": code})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if len(resp.Sites) != 10 {
		t.Fatalf("expected 10 Sites, got %d", len(resp.Sites))
	}
	want := []string{
		wantOpFnId(t, "validate", false),
		wantOpFnId(t, "validate", false),
		wantOpFnId(t, "validate", false, constants.TypedInputOption),
		wantOpFnId(t, "validate", false, "numberTypeof", constants.TypedInputOption),
		wantOpFnId(t, "validateStrict", false, constants.TypedInputOption),
		wantOpFnId(t, "validate", true, constants.TypedInputOption),
		wantOpFnId(t, "validationErrors", false),
		wantOpFnId(t, "validationErrors", false, constants.TypedInputOption),
		wantOpFnId(t, "validationErrorsStrict", false, constants.TypedInputOption),
		wantOpFnId(t, "parseClone", false),
	}
	for i, site := range resp.Sites {
		if site.FnId != want[i] {
			t.Errorf("Site[%d].FnId = %q, want %q", i, site.FnId, want[i])
		}
		if site.ID != resp.Sites[0].ID {
			t.Errorf("Site[%d].ID = %q, want %q (typedInput must not alter typeId)", i, site.ID, resp.Sites[0].ID)
		}
	}
}

func TestTypedInput_ValueForm(t *testing.T) {
	const code = `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
interface User { name: string; age: number }
declare const user: User;
createValidateFn(user, {typedInput: true});
createGetValidationErrorsFn(user, {typedInput: true});
`
	r := setupInline(t, map[string]string{"runtypes.d.ts": typedInputDTS, "call.ts": code})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if len(resp.Sites) != 2 {
		t.Fatalf("expected 2 Sites, got %d", len(resp.Sites))
	}
	if resp.Sites[0].FnId != wantOpFnId(t, "validate", false, constants.TypedInputOption) {
		t.Errorf("validate value form FnId = %q", resp.Sites[0].FnId)
	}
	if resp.Sites[1].FnId != wantOpFnId(t, "validationErrors", false, constants.TypedInputOption) {
		t.Errorf("validationErrors value form FnId = %q", resp.Sites[1].FnId)
	}
}

func TestTypedInput_FormEquivalence(t *testing.T) {
	const code = `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
interface User { name: string; age: number }
declare const user: User;
createValidateFn<User>(undefined, {typedInput: true});
createValidateFn(user, {typedInput: true});
createGetValidationErrorsFn<User>(undefined, {typedInput: true});
createGetValidationErrorsFn(user, {typedInput: true});
`
	r := setupInline(t, map[string]string{"runtypes.d.ts": typedInputDTS, "call.ts": code})
	resp := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}})
	if resp.Error != "" {
		t.Fatalf("scanFiles: %s", resp.Error)
	}
	if len(resp.Sites) != 4 {
		t.Fatalf("expected 4 Sites, got %d", len(resp.Sites))
	}
	if resp.Sites[0].ID != resp.Sites[1].ID || resp.Sites[0].FnId != resp.Sites[1].FnId {
		t.Errorf("validate static vs value mismatch: %+v vs %+v", resp.Sites[0], resp.Sites[1])
	}
	if resp.Sites[2].ID != resp.Sites[3].ID || resp.Sites[2].FnId != resp.Sites[3].FnId {
		t.Errorf("validationErrors static vs value mismatch: %+v vs %+v", resp.Sites[2], resp.Sites[3])
	}
}

func TestTypedInput_EmitsTypedParamsAndChildPropagation(t *testing.T) {
	const code = `import {createValidateFn, createGetValidationErrorsFn} from '@mionjs/run-types';
interface Address { city: string }
interface Order { address: Address; tags: string[] }
createValidateFn<Order>(undefined, {typedInput: true});
createGetValidationErrorsFn<Order>(undefined, {typedInput: true});
`
	r := setupInlineWith(t, map[string]string{"runtypes.d.ts": typedInputDTS, "call.ts": code},
		func(_ *program.Options, ro *resolver.Options) {
			ro.EmitMode = constants.EmitTS
		})
	scan := r.Dispatch(protocol.Request{Op: protocol.OpScanFiles, Files: []string{"call.ts"}, IncludeEntryModules: true})
	if scan.Error != "" {
		t.Fatalf("scanFiles: %s", scan.Error)
	}
	orderID := scan.Sites[0].ID
	valTypedHash := wantOpFnId(t, "validate", false, constants.TypedInputOption)
	verrTypedHash := wantOpFnId(t, "validationErrors", false, constants.TypedInputOption)

	valEntry := scan.EntryModules[valTypedHash+"_"+orderID]
	if valEntry == "" {
		t.Fatalf("missing typedInput validate entry %s_%s", valTypedHash, orderID)
	}
	if !strings.Contains(valEntry, "(v: T_"+orderID+") => boolean") {
		t.Errorf("expected typed outer validate signature, got:\n%s", valEntry)
	}
	if !strings.Contains(valEntry, "function "+valTypedHash+"_"+orderID+"(v: T_"+orderID+"): boolean") {
		t.Errorf("expected typed inner validate signature, got:\n%s", valEntry)
	}
	if !strings.Contains(valEntry, "utl.getRT<(v: T_") || !strings.Contains(valEntry, "=> boolean>('"+valTypedHash+"_") {
		t.Errorf("expected nested Address child to use typedInput variant lookup, got:\n%s", valEntry)
	}
	if strings.Contains(valEntry, "(v: any)") {
		t.Errorf("typedInput validate entry must not box v as any:\n%s", valEntry)
	}

	verrEntry := scan.EntryModules[verrTypedHash+"_"+orderID]
	if verrEntry == "" {
		t.Fatalf("missing typedInput validationErrors entry %s_%s", verrTypedHash, orderID)
	}
	if !strings.Contains(verrEntry, "(v: T_"+orderID+", pth?: RTValidationErrorPathSegment[], er?: RTValidationError[]) => RTValidationError[]") {
		t.Errorf("expected typed outer validationErrors signature, got:\n%s", verrEntry)
	}
	if !strings.Contains(verrEntry, "function "+verrTypedHash+"_"+orderID+"(v: T_"+orderID+",") {
		t.Errorf("expected typed inner validationErrors signature, got:\n%s", verrEntry)
	}
}
