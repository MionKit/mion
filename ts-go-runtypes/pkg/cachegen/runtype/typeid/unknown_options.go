package typeid

import (
	"slices"
	"strings"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// UnknownOptions are the options of one format mion does not know: where each is, and one message for each.
type UnknownOptions struct {
	paths   map[string]bool
	Reasons []string
}

// FindUnknownOptions finds nothing without a list: a user's own format takes any option.
func FindUnknownOptions(typeChecker *checker.Checker, optionsType *checker.Type, known schemadoc.FormatParams) UnknownOptions {
	found := UnknownOptions{paths: map[string]bool{}}
	if known != nil {
		found.collect(typeChecker, optionsType, known, "")
	}
	// The message is part of the id, so it must not change with the order the options are written in.
	slices.Sort(found.Reasons)
	return found
}

func (found *UnknownOptions) collect(typeChecker *checker.Checker, optionsType *checker.Type, known schemadoc.FormatParams, parent string) {
	if optionsType == nil || optionsType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 || isListOrRegExp(typeChecker, optionsType) {
		return
	}
	for _, option := range typeChecker.GetPropertiesOfType(optionsType) {
		// A pattern carries a brand of its own.
		if strings.HasPrefix(option.Name, lateBoundNamePrefix) || isUnset(typeChecker, option) {
			continue
		}
		param, isKnown := known[option.Name]
		if !isKnown {
			found.paths[parent+option.Name] = true
			found.Reasons = append(found.Reasons, known.UnknownReason(parent, option.Name))
			continue
		}
		if param.Params != nil {
			found.collect(typeChecker, typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(option)), param.Params, parent+option.Name+".")
		}
	}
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
