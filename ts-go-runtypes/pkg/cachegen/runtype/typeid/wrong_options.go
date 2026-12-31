package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// WrongOptions are the options of one format mion does not know or cannot read: where each is, and one message for each.
type WrongOptions struct {
	paths   map[string]bool
	Reasons []string
}

// FindWrongOptions finds nothing without a list: a user's own format takes any option.
func FindWrongOptions(typeChecker *checker.Checker, optionsType *checker.Type, known schemadoc.FormatParams) WrongOptions {
	found := WrongOptions{paths: map[string]bool{}}
	found.collect(typeChecker, optionsType, known, "")
	// The message is part of the id, so it must not change with the order the options are written in.
	slices.Sort(found.Reasons)
	return found
}

func (found *WrongOptions) collect(typeChecker *checker.Checker, optionsType *checker.Type, known schemadoc.FormatParams, parent string) {
	if known == nil || optionsType == nil || optionsType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 || isListOrRegExp(typeChecker, optionsType) {
		return
	}
	for _, option := range typeChecker.GetPropertiesOfType(optionsType) {
		// A pattern carries a brand of its own.
		if strings.HasPrefix(option.Name, lateBoundNamePrefix) || isUnset(typeChecker, option) {
			continue
		}
		param, isKnown := known[option.Name]
		if !isKnown {
			found.add(parent+option.Name, known.UnknownReason(parent, option.Name))
			continue
		}
		if optionType := typeChecker.GetTypeOfSymbol(option); !takes(typeChecker, param, optionType) {
			found.add(parent+option.Name, "`"+parent+option.Name+"` must be "+param.Wants()+", not `"+typeChecker.TypeToString(optionType)+"`")
			continue
		}
		found.collect(typeChecker, typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(option)), param.Params, parent+option.Name+".")
	}
}

func (found *WrongOptions) add(path, reason string) {
	found.paths[path] = true
	found.Reasons = append(found.Reasons, reason)
}

// oneTypeFlags are the types this check judges: a union, a generic or `never` is no exact value, which has its own message.
const oneTypeFlags = checker.TypeFlagsStringLike | checker.TypeFlagsNumberLike | checker.TypeFlagsBigIntLike | checker.TypeFlagsBooleanLike |
	checker.TypeFlagsESSymbolLike | checker.TypeFlagsNull | checker.TypeFlagsVoid | checker.TypeFlagsObject

func takes(typeChecker *checker.Checker, param schemadoc.FormatParam, optionType *checker.Type) bool {
	flags := optionType.Flags()
	if flags&oneTypeFlags == 0 || flags&checker.TypeFlagsUnion != 0 && flags&checker.TypeFlagsBoolean == 0 {
		return true
	}
	isText := flags&checker.TypeFlagsStringLike != 0
	if value, isLiteral := stringLiteralOf(optionType); isLiteral && param.Values != nil && !slices.Contains(param.Values, value) {
		return false
	}
	switch param.Type {
	case schemadoc.OptionsParam:
		return flags&checker.TypeFlagsObject != 0 && !checker.IsTupleType(optionType) && !typeChecker.IsArrayType(optionType) &&
			len(typeChecker.GetSignaturesOfType(optionType, checker.SignatureKindCall)) == 0
	case schemadoc.TextParam:
		return isText
	case schemadoc.NumberParam:
		return flags&checker.TypeFlagsNumberLike != 0
	case schemadoc.BigintParam:
		return flags&checker.TypeFlagsBigIntLike != 0
	case schemadoc.BoolParam:
		return flags&checker.TypeFlagsBooleanLike != 0
	case schemadoc.TextsParam:
		return isListOfTexts(typeChecker, optionType)
	case schemadoc.TextOrTextsParam:
		return isText || isListOfTexts(typeChecker, optionType)
	case schemadoc.NumberOrTextParam:
		return isText || flags&checker.TypeFlagsNumberLike != 0
	case schemadoc.AnyParam:
		return true
	}
	panic("unreachable")
}

func isListOfTexts(typeChecker *checker.Checker, listType *checker.Type) bool {
	if !checker.IsTupleType(listType) && !typeChecker.IsArrayType(listType) {
		return false
	}
	return !slices.ContainsFunc(typeChecker.GetTypeArguments(listType), func(item *checker.Type) bool {
		return !takes(typeChecker, schemadoc.FormatParam{Type: schemadoc.TextParam}, item)
	})
}

// isUnset matches `undefined`, and `exec?: never`, which only keeps a RegExp out of a pattern.
func isUnset(typeChecker *checker.Checker, option *ast.Symbol) bool {
	optionType := typeChecker.GetTypeOfSymbol(option)
	return optionType != nil && optionType.Flags()&checker.TypeFlagsUndefined != 0
}

// isListOrRegExp: neither has options, and its methods are not mistakes.
func isListOrRegExp(typeChecker *checker.Checker, optionsType *checker.Type) bool {
	if checker.IsTupleType(optionsType) || typeChecker.IsArrayType(optionsType) {
		return true
	}
	exec := typeChecker.GetTypeOfPropertyOfType(optionsType, "exec")
	return exec != nil && len(typeChecker.GetSignaturesOfType(exec, checker.SignatureKindCall)) > 0
}

// OptionMistakes is one message for all the option mistakes of one format or call.
func OptionMistakes(name string, mistakes []string) string {
	text := "`" + name + "`: " + mistakes[0]
	for _, mistake := range mistakes[1:] {
		if !strings.HasSuffix(text, "?") {
			text += "."
		}
		text += " Also: " + mistake
	}
	return text
}
