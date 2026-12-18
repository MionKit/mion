package resolver

import (
	"fmt"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/metastrip"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/protocol"
)

// stripReplacements lists the metadata strips of the project files, minus each one another replacement rewrites whole.
func (sess *Session) stripReplacements(files []string, others []protocol.Replacement) ([]protocol.Replacement, error) {
	stripper := metastrip.New(sess.Program.TS, sess.checker)
	var out []protocol.Replacement
	for _, file := range files {
		sourceFile, err := sess.sourceFile(file)
		if err != nil {
			return nil, err
		}
		if !metastrip.IsProjectSource(sess.Program.TS, sourceFile) {
			continue
		}
		fileAbs := sess.absPath(file)
		var sameFile []protocol.Replacement
		for _, other := range others {
			if sameTransformPath(other.File, file, fileAbs) {
				sameFile = append(sameFile, other)
			}
		}
		strips, err := stripper.Replacements(sourceFile, file)
		if err != nil {
			return nil, err
		}
		kept, err := uncoveredStrips(file, strips, sameFile)
		if err != nil {
			return nil, err
		}
		out = append(out, kept...)
	}
	return out, nil
}

// uncoveredStrips drops each strip a rewrite of the same file covers whole; a partial overlap has no safe merge.
func uncoveredStrips(file string, strips, rewrites []protocol.Replacement) ([]protocol.Replacement, error) {
	var out []protocol.Replacement
strips:
	for _, strip := range strips {
		for _, rewrite := range rewrites {
			if rewrite.End <= strip.Start || strip.End <= rewrite.Start {
				continue
			}
			if rewrite.Start <= strip.Start && strip.End <= rewrite.End && rewrite.Start != rewrite.End {
				continue strips
			}
			return nil, fmt.Errorf("transform: %s: the metadata strip at %d-%d overlaps a rewrite at %d-%d", file, strip.Start, strip.End, rewrite.Start, rewrite.End)
		}
		out = append(out, strip)
	}
	return out, nil
}
