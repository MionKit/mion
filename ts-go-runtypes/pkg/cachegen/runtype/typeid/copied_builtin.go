package typeid

import (
	"slices"

	"github.com/microsoft/typescript-go/shim/ast"
	"github.com/microsoft/typescript-go/shim/checker"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
)

// readMapped is what a mapped type is read as, or itself when it changes what it was made from. Its members decide, never its name.
// refused is set for `Partial` of a built-in that is data. read is then that built-in.
func readMapped(typeChecker *checker.Checker, environment Environment, mapped *checker.Type) (read *checker.Type, refused *reflection.FormatAnnotation) {
	written := checkerModifiersType(typeChecker, mapped)
	read = written
	if written.Flags()&checker.TypeFlagsIntersection != 0 {
		// `Readonly<Partial<Date> & Brand>` is a partial too.
		if members, isNew := readEach(typeChecker, written.AsUnionOrIntersectionType().Types(), func(typeChecker *checker.Checker, member *checker.Type) *checker.Type {
			if inner, source := refusedCopy(typeChecker, member); inner != nil {
				refused, member = inner, source
			}
			return member
		}); isNew {
			read = checkerIntersectionType(typeChecker, members)
		}
	}
	// One read per layer, or `Omit<Omit<...>>` takes twice as long with each.
	if isMapped(written) {
		read, refused = readMapped(typeChecker, environment, written)
	} else {
		read = Readable(typeChecker, environment, read)
	}
	if !isBuiltin(typeChecker, environment, read) {
		if copiesPrimitive(typeChecker, mapped, read) {
			return read, nil
		}
		return mapped, nil
	}
	copies := memberCopies{typeChecker: typeChecker, known: map[*checker.Type]bool{}, isData: holdsBuiltin(typeChecker, joinedWithBase(typeChecker, read), isDataBuiltin)}
	switch {
	case !copies.ofMembers(mapped, read, false):
		return mapped, nil
	case !copies.isData || !copies.addsOptional:
		return read, nil
	// `Readonly<Partial<Date>>` is the same mistake as `Partial<Date>`, so it gets the same message.
	case refused == nil:
		refused = reflection.RefusedPartial(typeChecker.TypeToString(mapped), typeChecker.TypeToString(written))
	}
	return read, refused
}

// refusedCopy refuses `Partial` of a built-in that is data. source is the built-in.
func refusedCopy(typeChecker *checker.Checker, tsType *checker.Type) (refused *reflection.FormatAnnotation, source *checker.Type) {
	if !isMapped(tsType) {
		return nil, nil
	}
	if source, refused = readMapped(typeChecker, nil, tsType); refused == nil {
		return nil, nil
	}
	return refused, source
}

func isMapped(tsType *checker.Type) bool {
	return tsType.Flags()&checker.TypeFlagsObject != 0 && tsType.ObjectFlags()&checker.ObjectFlagsMapped != 0
}

// isBuiltin counts a branded or extended built-in, and what is not data because the platform declares it.
func isBuiltin(typeChecker *checker.Checker, environment Environment, tsType *checker.Type) bool {
	if brandedPrimitive(typeChecker, tsType) != nil {
		return false
	}
	if holdsBuiltin(typeChecker, joinedWithBase(typeChecker, tsType), isMetadataBase) {
		return true
	}
	_, isPlatform := platformDeclaredGlobalOf(environment, tsType)
	return isPlatform
}

// memberCopies compares a mapped type with its source, member by member, also inside a deep one.
type memberCopies struct {
	typeChecker *checker.Checker
	// known answers true for a type still being compared, so one that holds itself ends.
	known map[*checker.Type]bool
	// isData false compares a member's own members by key only: nothing reads them, and the DOM's types hold each other.
	isData       bool
	addsOptional bool
}

// ofMembers wants every public key, no other key, and a copy of the value under each.
func (copies *memberCopies) ofMembers(mapped, source *checker.Type, keysOnly bool) bool {
	if answer, isKnown := copies.known[mapped]; isKnown {
		return answer
	}
	copies.known[mapped] = true
	copies.known[mapped] = copies.compare(mapped, source, keysOnly)
	return copies.known[mapped]
}

func (copies *memberCopies) compare(mapped, source *checker.Type, keysOnly bool) bool {
	// Mapped, `any` gets an index signature of its own.
	if keysOnly && source.Flags()&checker.TypeFlagsAny != 0 {
		return true
	}
	members := slices.DeleteFunc(slices.Clone(copies.typeChecker.GetPropertiesOfType(source)), isOutsideKeyof)
	if len(copies.typeChecker.GetPropertiesOfType(mapped)) != len(members) {
		return false
	}
	for _, member := range members {
		copied := checker.Checker_getPropertyOfType(copies.typeChecker, mapped, member.Name)
		if copied == nil {
			return false
		}
		if keysOnly {
			continue
		}
		copiedType, memberType := copies.typeChecker.GetTypeOfSymbol(copied), copies.typeChecker.GetTypeOfSymbol(member)
		isOptional, wasOptional := copied.Flags&ast.SymbolFlagsOptional != 0, member.Flags&ast.SymbolFlagsOptional != 0
		if isOptional || wasOptional {
			copiedType, memberType = OptionalChildType(copies.typeChecker, copiedType), OptionalChildType(copies.typeChecker, memberType)
		}
		copies.addsOptional = copies.addsOptional || isOptional && !wasOptional
		if !copies.ofValue(copiedType, memberType) {
			return false
		}
	}
	return slices.EqualFunc(copies.typeChecker.GetIndexInfosOfType(mapped), copies.typeChecker.GetIndexInfosOfType(source), func(copied, info *checker.IndexInfo) bool {
		return copied.KeyType() == info.KeyType() && (keysOnly || copies.ofItem(copied.ValueType(), info.ValueType()))
	})
}

func (copies *memberCopies) ofValue(copied, member *checker.Type) bool {
	if copied == member {
		return true
	}
	// Each part pairs with one of its own, so no part of a union gets lost.
	left := slices.Clone(member.Distributed())
	for _, part := range copied.Distributed() {
		index := slices.IndexFunc(left, func(memberPart *checker.Type) bool { return copies.ofPart(part, memberPart) })
		if index < 0 {
			return false
		}
		left = slices.Delete(left, index, index+1)
	}
	return len(left) == 0
}

// ofItem allows an added `undefined` next to optional members only: `Partial` of a list gives both.
func (copies *memberCopies) ofItem(copied, item *checker.Type) bool {
	return copies.ofValue(copied, item) || (copies.addsOptional || !copies.isData) && copies.ofValue(OptionalChildType(copies.typeChecker, copied), item)
}

// ofPart compares lists by their items: TypeScript maps a list to a list.
func (copies *memberCopies) ofPart(part, member *checker.Type) bool {
	isList := func(tsType *checker.Type) bool { return checker.Checker_isArrayOrTupleType(copies.typeChecker, tsType) }
	switch {
	case part == member:
		return true
	case isMapped(part) && copies.ofPart(copies.madeFrom(part, member), member):
		return copies.ofMembers(part, member, !copies.isData)
	case isList(part) && isList(member) && checker.IsTupleType(part) == checker.IsTupleType(member):
		return slices.EqualFunc(copies.typeChecker.GetTypeArguments(part), copies.typeChecker.GetTypeArguments(member), copies.ofItem)
	}
	// A type written out in place is a new one each time.
	return checker.Checker_isTypeIdenticalTo(copies.typeChecker, part, member)
}

// madeFrom skips the layers between: in `Required<Partial<X>>` only the outer one decides what is optional.
func (copies *memberCopies) madeFrom(part, member *checker.Type) *checker.Type {
	for part = checkerModifiersType(copies.typeChecker, part); part != member && isMapped(part); {
		part = checkerModifiersType(copies.typeChecker, part)
	}
	return part
}

// isOutsideKeyof: `keyof` leaves out private, protected and `#` members, so no mapped type copies them.
func isOutsideKeyof(member *ast.Symbol) bool {
	return isNonPublic(member) || checker.IsPrivateIdentifierSymbol(member)
}
