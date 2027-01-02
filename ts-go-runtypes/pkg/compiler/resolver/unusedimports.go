package resolver

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/tsimports"
)

// unusedImportReplacements drops the imported names that only code others replaces still used: a written TypeScript
// source is type checked again, maybe with `noUnusedLocals`.
func (sess *Session) unusedImportReplacements(files []string, others []protocol.Replacement) ([]protocol.Replacement, error) {
	var out []protocol.Replacement
	for _, file := range files {
		fileAbs := sess.absPath(file)
		var spans [][2]int
		for _, other := range others {
			if other.Start < other.End && sameTransformPath(other.File, file, fileAbs) {
				spans = append(spans, [2]int{other.Start, other.End})
			}
		}
		sourceFile, err := sess.sourceFile(file)
		if err != nil {
			return nil, err
		}
		for _, edit := range tsimports.DropLeftUnused(sourceFile, sess.checker, spans) {
			out = append(out, protocol.Replacement{File: file, Start: edit.Start, End: edit.End, Text: edit.Text})
		}
	}
	return out, nil
}
