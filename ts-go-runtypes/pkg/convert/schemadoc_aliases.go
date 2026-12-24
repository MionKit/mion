package convert

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/reflection"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/schemadoc"
)

// Thin aliases over pkg/schemadoc, which holds THE format-family roster and keyword-rendering
// helpers so the runtime document renderer and the type/builders printers cannot drift. Call sites
// keep their historical names; the schemadoc names are the canonical ones.

type formatFamily = schemadoc.FormatFamily

func leafFormat(annotation *reflection.FormatAnnotation) (formatFamily, map[string]any, bool) {
	return schemadoc.LeafFormat(annotation)
}

func structuralAnnotationParams(node *reflection.RunType) map[string]any {
	return schemadoc.StructuralAnnotationParams(node)
}

func hasStructuralPayload(node *reflection.RunType) bool { return schemadoc.HasStructuralPayload(node) }

func isStructuralAnnotation(annotation *reflection.FormatAnnotation) bool {
	return schemadoc.IsStructuralAnnotation(annotation)
}

func structuralParamsPubliclySpellable(annotation *reflection.FormatAnnotation) bool {
	return schemadoc.StructuralParamsPubliclySpellable(annotation)
}

func printFormatParams(params map[string]any, bigintValues bool) (string, bool) {
	return schemadoc.PrintFormatParams(params, bigintValues)
}

func paramValueText(value any, bigintValues bool) (string, bool) {
	return schemadoc.ParamValueText(value, bigintValues)
}

func sortArms(arms []string) []string { return schemadoc.SortArms(arms) }

func isRegExpNode(node *reflection.RunType) bool { return schemadoc.IsRegExpNode(node) }

func literalValueText(node *reflection.RunType) (string, bool) {
	return schemadoc.LiteralValueText(node)
}

func quoteSingle(value string) string { return schemadoc.QuoteSingle(value) }
