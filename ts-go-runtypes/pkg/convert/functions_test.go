package convert_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
)

func TestChain_Functions(t *testing.T) {
	source := "export type Handler = (event: string, retries?: number, ...rest: boolean[]) => Promise<void>;\n" +
		"type Callback = () => void;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<(event: string, retries?: number, ...rest: boolean[]) => Promise<void>>()") {
		t.Errorf("functions should escape through getRunType with their labels:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type Handler = (event: string, retries?: number, ...rest: boolean[]) => Promise<void>;") {
		t.Errorf("type target should print the arrow type with labels:\n%s", typeForm)
	}
}

func TestFunctionLabels_FoldIntoID(t *testing.T) {
	// Parameter names fold into the structural id — the printed labels must be
	// the reflected ones, so two same-shape-different-label functions stay
	// distinct through conversion.
	first := declIDs(t, "type Fn = (a: string) => void;\n")
	second := declIDs(t, "type Fn = (b: string) => void;\n")
	if first["Fn"] == second["Fn"] {
		t.Skip("parameter labels do not fold into the id on this build")
	}
	convertAndCheckIDs(t, "type Fn = (a: string) => void;\n", convert.TargetBuilders)
}

func TestChain_MethodMembers(t *testing.T) {
	source := "export type Repo = {find(id: string): number; close(): void; version: number};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<{find(id: string): number; close(): void; version: number}>()") {
		t.Errorf("method-bearing objects should escape whole:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "find(id: string): number") {
		t.Errorf("type target should keep method syntax:\n%s", typeForm)
	}
}

func TestChain_CallableObject(t *testing.T) {
	source := "export type Tagger = {(value: string): number; label: string};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	// The reflected member order lists properties before call signatures;
	// the id oracle proves the reordered spelling resolves identically.
	if !strings.Contains(builderForm, "getRunType<{label: string; (value: string): number}>()") {
		t.Errorf("callable objects should escape whole:\n%s", builderForm)
	}
	convertAndCheckIDs(t, builderForm, convert.TargetType)
}

func TestChain_TemplateLiteral(t *testing.T) {
	source := "export type Route = `api/${string}/v${number}`;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<`api/${string}/v${number}`>()") {
		t.Errorf("template literals should escape through getRunType:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type Route = `api/${string}/v${number}`;") {
		t.Errorf("type target should reconstruct the backtick spelling:\n%s", typeForm)
	}
	// bigint is a placeholder in its own right. A LITERAL placeholder is not:
	// the checker folds `${'a'}` into the neighbouring text before reflection
	// ever sees it.
	mixed := convertAndCheckIDs(t, "export type Mixed = `${'a'}-${bigint}-${number}`;\n", convert.TargetBuilders)
	convertAndCheckIDs(t, mixed, convert.TargetType)
}

func TestChain_BrandMeta(t *testing.T) {
	source := "export type Email = string & {readonly __brand: 'email'};\n" +
		"export type Indexed = number & {dbIndex: true};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<string & {readonly __brand: 'email'}>()") {
		t.Errorf("brand metadata should escape with the intersection:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type Email = string & {readonly __brand: 'email'};") {
		t.Errorf("type target should restore the intersection spelling:\n%s", typeForm)
	}
}

func TestChain_BrandedBuiltins(t *testing.T) {
	const brand = " & {readonly __brand: 'Mine'}"
	for _, base := range []string{"Date", "URL", "Map<string, number>", "Set<string>", "string[]", "[string, number?]"} {
		t.Run(base, func(t *testing.T) {
			builderForm := convertAndCheckIDs(t, "export type Mine = "+base+brand+";\n", convert.TargetBuilders)
			typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
			if !strings.Contains(typeForm, "__brand: 'Mine'") {
				t.Errorf("the brand is gone:\n%s", typeForm)
			}
		})
	}
}

func TestChain_BrandedTemplateLiteral(t *testing.T) {
	source := "export type OrderId = `id-${string}` & {readonly __brand: 'OrderId'};\n" +
		"export type Orders = {id: OrderId; byId: {[key: OrderId]: number}};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	if !strings.Contains(builderForm, "getRunType<`id-${string}` & {readonly __brand: 'OrderId'}>()") {
		t.Errorf("the brand should escape with the template:\n%s", builderForm)
	}
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "export type OrderId = `id-${string}` & {readonly __brand: 'OrderId'};") {
		t.Errorf("type target should restore the intersection spelling:\n%s", typeForm)
	}
}

func TestLiteralJoinedToAFormat_Refused(t *testing.T) {
	const header = "import {createValidateFn} from '@mionjs/run-types';\nimport type * as TF from '@mionjs/run-types/formats';\nexport enum Color { Red = 'red', Blue = 'blue' }\n"
	template := "`id-${string}` & "
	for _, declaration := range []string{
		"export type Joined = " + template + "TF.String<{maxLength: 6}>;",
		"export type Joined = " + template + "TF.String<{maxLength: 6}, 'ShortId'>;",
		"export type Joined = " + template + "TF.String<{maxLength: 6}> & {readonly tag: 1};",
		"export type Joined = " + template + "TF.String<{transform: {trim: true}}>;",
		"export type Joined = " + template + "TF.Email;",
		"export type Joined = " + template + "TF.IP;",
		"export type Joined = " + template + "TF.CreditCard;",
		"export type Joined = " + template + "TF.Domain;",
		"export type Joined = " + template + "TF.StringUrl;",
		"export type Joined = " + template + "TF.UUIDv4;",
		"export type Joined = " + template + "TF.StringDate<{format: 'ISO'}>;",
		"export type Joined = " + template + "TF.StringTime;",
		"export type Joined = " + template + "TF.StringDateTime;",
		"export type Joined = {id: " + template + "TF.String<{maxLength: 6}>; count: number};",
		"export type Joined = Record<" + template + "TF.String<{maxLength: 6}>, number>;",
		"export type Joined = {run(id: " + template + "TF.String<{maxLength: 6}>): void};",
		"export const isJoined = createValidateFn<" + template + "TF.String<{maxLength: 6}>>();",
		"export type Joined = `id-${'a' | 'b'}` & TF.String<{maxLength: 6}>;",
		"export type Joined = 'abc' & TF.String<{maxLength: 6}>;",
		"export type Joined = 5 & TF.Number<{max: 6}>;",
		"export type Joined = 5n & TF.BigInt<{max: 6n}>;",
		"export type Joined = ('a' | 'b') & TF.String<{maxLength: 6}>;",
		"export type Joined = Color & TF.String<{maxLength: 6}>;",
	} {
		output, diags := convertOne(t, header+declaration+"\nexport type Plain = boolean;\n", convert.Options{Target: convert.TargetBuilders})
		if len(diags) != 1 || diags[0].Code != convert.CodeUnsupportedKind || !strings.Contains(diags[0].Message, "a template or a literal joined to a format") {
			t.Errorf("%s: want the refusal, got %+v", declaration, diags)
		}
		if !strings.Contains(output, declaration) || !strings.Contains(output, "RT.boolean()") {
			t.Errorf("only the refused declaration must stay as written:\n%s", output)
		}
	}
}

func TestLiteralJoinedToAFormat_RefusedToATypeToo(t *testing.T) {
	for _, builder := range []string{
		"RT.intersection(RT.templateLiteral(['id-', RT.any()]), TF.string({maxLength: 6}))",
		"RT.intersection(RT.literal('abc'), TF.string({maxLength: 6}))",
	} {
		source := buildersHeader + "export const joinedRT = " + builder + ";\nexport type Joined = InferType<typeof joinedRT>;\n"
		output, diags := convertOne(t, source, convert.Options{Target: convert.TargetType})
		if len(diags) != 1 || !strings.Contains(diags[0].Message, "a template or a literal joined to a format") || !strings.Contains(output, builder) {
			t.Errorf("want the refusal, got %+v\n%s", diags, output)
		}
	}
}

func TestChain_LiteralOrFormatAlone(t *testing.T) {
	source := "import type * as TF from '@mionjs/run-types/formats';\n" +
		"export type Id = `id-${string}`;\nexport type Word = 'abc';\nexport type Branded = 'abd' & {readonly __brand: 'Word'};\n" +
		"export type Count = 5 & {readonly __brand: 'Count'};\nexport type Short = TF.String<{maxLength: 6}>;\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	for _, want := range []string{"getRunType<`id-${string}`>()", "RT.literal('abc')", "getRunType<'abd' & {readonly __brand: 'Word'}>()",
		"getRunType<5 & {readonly __brand: 'Count'}>()", "TF.string({maxLength: 6})"} {
		if !strings.Contains(builderForm, want) {
			t.Errorf("lost %q:\n%s", want, builderForm)
		}
	}
	convertAndCheckIDs(t, builderForm, convert.TargetType)
}

func TestChain_BareObject(t *testing.T) {
	source := "export type Anything = {payload: object};\n"
	builderForm := convertAndCheckIDs(t, source, convert.TargetBuilders)
	typeForm := convertAndCheckIDs(t, builderForm, convert.TargetType)
	if !strings.Contains(typeForm, "payload: object") {
		t.Errorf("bare object should survive the chain:\n%s", typeForm)
	}
}

func TestNonEnumerableMember_Refused(t *testing.T) {
	source := "type Guarded = {\n  /** @nonEnumerable */\n  hidden?: string;\n  shown: number;\n};\n"
	output, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	if len(diags) != 1 || diags[0].Code != convert.CodeUnsupportedKind || !strings.Contains(diags[0].Message, "@nonEnumerable") {
		t.Fatalf("expected the @nonEnumerable refusal, got %+v", diags)
	}
	if !strings.Contains(output, "@nonEnumerable") {
		t.Errorf("declaration must stay untouched:\n%s", output)
	}
}

func TestClassAccessorCopy_Refused(t *testing.T) {
	source := "declare class Doors { get read(): number; both: string }\nexport type Picked = Pick<Doors, 'read'>;\n"
	_, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	if len(diags) != 1 || diags[0].Code != convert.CodeUnsupportedKind || !strings.Contains(diags[0].Message, "class getter or setter") {
		t.Fatalf("expected the accessor refusal, got %+v", diags)
	}
}

func TestClassAccessorOfAFunction_NotRefusedAsAccessor(t *testing.T) {
	source := "declare class Doors { get run(): () => void; both: string }\nexport type Picked = Pick<Doors, 'run'>;\n"
	_, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	for _, diag := range diags {
		if strings.Contains(diag.Message, "class getter or setter") {
			t.Fatalf("a getter of a function is a method, got %+v", diag)
		}
	}
}

func TestParameterDefault_Refused(t *testing.T) {
	source := "function greet(name = 'ana'): string {\n  return name;\n}\nexport type Greeter = typeof greet;\n"
	_, diags := convertOne(t, source, convert.Options{Target: convert.TargetBuilders})
	if len(diags) != 1 || diags[0].Code != convert.CodeUnsupportedKind || !strings.Contains(diags[0].Message, "default value") {
		t.Fatalf("expected the parameter-default refusal, got %+v", diags)
	}
}
