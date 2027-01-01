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
			// `contains: undefined` asks for an `undefined` entry, an optional one for nothing.
			if isOptional && isUnset(typeChecker, option) {
				continue
			}
			hasContains = hasContains || option.Name == "contains"
			if isOptional {
				options.wide.note(typeChecker, "`"+option.Name+"`", typeChecker.GetTypeOfSymbol(option))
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
