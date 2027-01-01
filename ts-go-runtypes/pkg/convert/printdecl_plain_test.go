package convert_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/microsoft/typescript-go/shim/tspath"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/convert"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// brandedSource holds one member per format family and every user-metadata placement.
const brandedSource = `import * as TF from '@mionjs/run-types/formats';
import * as TFT from '@mionjs/run-types/formats/temporal';
export type Formats = {
  stringFormat: TF.String<{maxLength: 5}>; lowercase: TF.Lowercase; tupleParam: TF.String<{mockSamples: ['a', 'b']}>;
  numberFormat: TF.Number<{min: 1}>; bigintFormat: TF.BigInt<{min: 1n}>;
  email: TF.Email; ip: TF.IP; creditCard: TF.CreditCard; domain: TF.Domain; url: TF.StringUrl;
  date: TF.StringDate; time: TF.StringTime; dateTime: TF.StringDateTime;
  nativeDate: TF.Date<{min: '2020-01-01'}>; nativeUrl: TF.Url;
  uuid: TF.UUID; uuidv4: TF.UUIDv4; uuidv7: TF.UUIDv7;
  instant: TFT.Instant<{min: '2020-01-01T00:00:00Z'}>; zoned: TFT.ZonedDateTime<{min: '2020-01-01T00:00:00Z[UTC]'}>;
  plainDate: TFT.PlainDate<{min: '2020-01-01'}>; plainTime: TFT.PlainTime<{min: '08:00'}>;
  plainDateTime: TFT.PlainDateTime<{min: '2020-01-01T00:00'}>; yearMonth: TFT.PlainYearMonth<{min: '2020-01'}>;
  emails: TF.Email[];
  list: TF.FormattedArray<string[], {minItems: 1}>; obj: TF.FormattedObject<{a: string}, {minProperties: 1}>;
  set: TF.FormattedSet<Set<string>, {minItems: 1}>; map: TF.FormattedMap<Map<string, number>, {minItems: 1}>;
  nominal: TF.String<{maxLength: 9}, 'UserId'>;
};
export type Meta = {
  id: string & {__brand?: 'UserId'};
  weight: number & {unit?: ['kg']};
  role: ('admin' | 'member') & {__role?: true};
  tags: (string & {__tag?: 1})[];
  born: Date & {__born?: 1};
  seen: Map<string, Date> & {__seen?: 1};
  pair: [string, Date] & {__pair?: 1};
  code: ` + "`id-${string}`" + ` & {__code?: 1};
};
`

var structuralFamilies = []string{"formattedArray", "formattedObject", "formattedMap", "formattedSet"}

func joinModules(modules map[string]string) string {
	var texts []string
	for _, text := range modules {
		texts = append(texts, text)
	}
	return strings.Join(texts, "\n")
}

func TestTypeModulePrinter_DropsEveryBrandAndMetadata(t *testing.T) {
	_, modules := typeModules(t, brandedSource, "Formats", "Meta")
	all := joinModules(modules)
	for _, brand := range []string{"TF.", "TFT.", "TypeFormat", "Formatted", "&", "__brand", "UserId", "unit?", "__role", "__tag", "__code", "__born", "__seen", "__pair"} {
		if strings.Contains(all, brand) {
			t.Errorf("a type module holds %q:\n%s", brand, all)
		}
	}
	for _, want := range []string{"email: string", "bigintFormat: bigint", "numberFormat: number", "nativeDate: Date",
		"plainDate: Temporal.PlainDate", "tupleParam: string", "nominal: string", "id: string", "weight: number",
		"'admin' | 'member'", "`id-${string}`", "Set<string>", "Map<string, number>", "a: string",
		"born: Date", "Map<string, Date>", "[string, Date]"} {
		if !strings.Contains(all, want) {
			t.Errorf("type modules miss %q:\n%s", want, all)
		}
	}
	stringArrays := 0
	for _, text := range modules {
		if text == "string[]" {
			stringArrays++
		}
	}
	if stringArrays != 3 {
		t.Errorf("emails, list and tags each print a plain string[] module, got %d:\n%s", stringArrays, all)
	}
}

// Also fails when a new format family has no member in brandedSource.
func TestTypeModulePrinter_UserFacingPrintersKeepBrands(t *testing.T) {
	prog, session, cwd := setupConvert(t, fuzzSources(brandedSource))
	defer session.Close()
	sourceFile := prog.SourceFile(tspath.ResolvePath(cwd, "main.ts"))
	typeChecker := session.Checker()
	resolve := session.Cache().NodeByID
	covered := map[string]bool{}
	var declTexts []string
	for _, statement := range sourceFile.Statements.Nodes {
		if statement.Kind != ast.KindTypeAliasDeclaration {
			continue
		}
		root := session.Cache().SerializeTopLevel(checker.Checker_getDeclaredTypeOfSymbol(typeChecker, typeChecker.GetSymbolAtLocation(statement.Name())))
		declPrinted, err := convert.NewDeclPrinter(resolve).Print(root, nil)
		if err != nil {
			t.Fatalf("decl print: %v", err)
		}
		declTexts = append(declTexts, declPrinted.Text)
		reflection.WalkGraphResolved(root, func(ref *reflection.RunType) *reflection.RunType { return resolve(ref.ID) },
			func(node *reflection.RunType) reflection.WalkAction {
				if node.FormatAnnotation == nil {
					return reflection.WalkContinue
				}
				covered[node.FormatAnnotation.Name] = true
				if node.FormatAnnotation.IsStructural() {
					return reflection.WalkContinue
				}
				sourceText, err := convert.SourceText(node, convert.TargetType)
				if err != nil {
					t.Fatalf("source print %s: %v", node.ID, err)
				}
				if !strings.Contains(sourceText, "TF") && !strings.Contains(sourceText, "TypeFormat") {
					t.Errorf("source type of %s lost its brand, got %q", node.FormatAnnotation.Name, sourceText)
				}
				return reflection.WalkContinue
			})
	}
	for _, name := range append(slices.Collect(maps.Keys(schemadoc.FormatFamilies)), structuralFamilies...) {
		if !covered[name] {
			t.Errorf("brandedSource has no member of format family %q", name)
		}
	}
	allDecls := strings.Join(declTexts, "\n")
	for _, want := range []string{"TypeFormat<string, 'email'", "TF.String<{mockSamples", "TFT.PlainDate", "'UserId'",
		"TF.FormattedArray<", "TF.FormattedObject<", "TF.FormattedSet<", "TF.FormattedMap<",
		"string & {__brand?: 'UserId'}", "`id-${string}` & {__code?: 1}", "{unit?: ['kg']}"} {
		if !strings.Contains(allDecls, want) {
			t.Errorf("declarations lost %q:\n%s", want, allDecls)
		}
	}
}
