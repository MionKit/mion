package resolver_test

import (
	"strings"
	"testing"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/diagnostics"
)

const partialHeader = `type DeepPartial<T> = {[K in keyof T]?: DeepPartial<T[K]>};
interface Day extends Date {readonly __brand: 'x'}
declare class Meeting extends Date {label: string}
type Brand = {readonly __brand: 'x'};
namespace Own {export interface Date {getTime: string}}
`

// partialBuiltins is each built-in, and what the message calls it.
var partialBuiltins = map[string]string{
	"Date":                                   "Date",
	"URL":                                    "URL",
	"Map<string, Date>":                      "Map<string, Date>",
	"ReadonlySet<string>":                    "ReadonlySet<string>",
	"Temporal.PlainDate":                     "PlainDate",
	"Day":                                    "Day",
	"Date & Brand":                           "Date & Brand",
	"string[] & Brand":                       "string[] & Brand",
	"TF.Date<{min: '2020-01-01'}>":           "Date<{ min: \"2020-01-01\"; }, never>",
	"Meeting":                                "Meeting",
	"TF.FormattedSet<Set<1>, {minItems: 1}>": "FormattedSet<Set<1>, { minItems: 1; }>",
}

func TestPartialBuiltin_IsRefused(t *testing.T) {
	for _, wrap := range []string{"Partial<X>", "{deep: Partial<X>[]}", "{deep: DeepPartial<X>}", "Partial<X> | string", "Readonly<Partial<X>>", "Partial<X> & Brand", "Readonly<Partial<X> & Brand>", "Partial<X> & {a: 1n}"} {
		builtins := map[string]string{}
		var typeTexts []string
		for builtin, name := range partialBuiltins {
			typeText := strings.Replace(wrap, "X", builtin, 1)
			builtins[typeText] = name
			typeTexts = append(typeTexts, typeText)
		}
		eachTypeCall(t, partialHeader, diagnostics.CodePartialOfBuiltin, typeTexts, func(t *testing.T, typeText string, messages []string) {
			if len(messages) != 1 || !strings.HasSuffix(messages[0], builtins[typeText]) || strings.HasPrefix(typeText, "{deep") != strings.HasPrefix(messages[0], "`deep") {
				t.Errorf("%s: want one message about `%s`, got %q", typeText, builtins[typeText], messages)
			}
		})
	}
}

func TestPartialBuiltin_EachArmIsReported(t *testing.T) {
	eachTypeCall(t, partialHeader, diagnostics.CodePartialOfBuiltin, []string{
		"Partial<Date> | DeepPartial<Date>", "Partial<Date> | Partial<URL>", "Partial<Date | URL>",
	}, func(t *testing.T, typeText string, messages []string) {
		if len(messages) != 2 {
			t.Errorf("%s: want a message per arm, got %q", typeText, messages)
		}
	})
}

func TestPartialBuiltin_AcceptedTypes(t *testing.T) {
	eachTypeCall(t, partialHeader, diagnostics.CodePartialOfBuiltin, []string{
		"Readonly<Date>", "Required<Date>", "Required<Partial<Date>>", "{at?: Date}", "Partial<{at: Date}>", "Partial<Pick<Date, 'getTime'>>",
		"Partial<string[]>", "Partial<Own.Date>", "Partial<RegExp>", "Partial<Promise<string>>", "Partial<Uint8Array>", "{run: (at: Partial<Date>) => void}",
	}, requireNoJoin)
}
