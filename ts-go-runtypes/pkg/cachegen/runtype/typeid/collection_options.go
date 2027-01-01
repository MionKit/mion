package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
)

// slotOptions hold a type, so a sentinel of their own carries them and an id must not get them twice.
var slotOptions = []string{"contains", "patternProperties", "propertyNames"}

// containsCounts ride the `contains` sentinel.
var containsCounts = []string{"minContains", "maxContains"}

// collectionOptions sorts the options of a collection format: a slot reads some, the params reader the rest.
type collectionOptions struct {
	bySlot   []string
	hasOwn   bool
	mistakes []string
	wide     wideParams
}

func readCollectionOptions(typeChecker *checker.Checker, optionsType *checker.Type) collectionOptions {
	options := collectionOptions{}
	if optionsType == nil || optionsType.Flags()&(checker.TypeFlagsObject|checker.TypeFlagsIntersection) == 0 {
		// Not one bag: the params reader refuses it.
		options.hasOwn = true
		return options
	}
	hasContains := false
	var counts []string
	for _, option := range typeChecker.GetPropertiesOfType(optionsType) {
		isOptional := option.Flags&ast.SymbolFlagsOptional != 0
		switch {
		case slices.Contains(slotOptions, option.Name):
			options.bySlot = append(options.bySlot, option.Name)
			isContains := option.Name == "contains"
			// `contains: undefined` asks for an `undefined` entry, any other unset option for nothing.
			if (isOptional || !isContains) && isUnset(typeChecker, option) {
				continue
			}
			hasContains = hasContains || isContains
			optionType := typeChecker.GetTypeOfSymbol(option)
			if isOptional || !isContains && mayBeUndefined(optionType) || option.Name == "patternProperties" && optionType.Flags()&checker.TypeFlagsUnion != 0 {
				options.wide.note(typeChecker, "`"+option.Name+"`", optionType)
			} else if option.Name == "patternProperties" {
				options.notePatterns(typeChecker, optionType)
			}
		case slices.Contains(containsCounts, option.Name):
			options.bySlot = append(options.bySlot, option.Name)
			if !isUnset(typeChecker, option) {
				counts = append(counts, option.Name)
			}
		default:
			options.hasOwn = true
		}
	}
	if !hasContains {
		// Sorted: the message is part of the id.
		slices.Sort(counts)
		for _, count := range counts {
			options.mistakes = append(options.mistakes, "`"+count+"` needs `contains`")
		}
	}
	return options
}

// notePatterns refuses an optional pattern: its rule may be there or not.
func (options *collectionOptions) notePatterns(typeChecker *checker.Checker, patterns *checker.Type) {
	for _, pattern := range typeChecker.GetPropertiesOfType(patterns) {
		if pattern.Flags&ast.SymbolFlagsOptional != 0 {
			options.wide.note(typeChecker, "`"+pattern.Name+"` in `patternProperties`", typeChecker.GetTypeOfSymbol(pattern))
		}
	}
}

func mayBeUndefined(optionType *checker.Type) bool {
	return optionType.Flags()&checker.TypeFlagsUnion != 0 &&
		slices.ContainsFunc(optionType.AsUnionOrIntersectionType().Types(), func(part *checker.Type) bool {
			return part.Flags()&checker.TypeFlagsUndefined != 0
		})
}
