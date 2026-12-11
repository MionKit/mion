package resolver

import (
	"github.com/mionkit/mion/ts-go-runtypes/pkg/cachegen/typefunctions"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/compiler/entrymodules"
)

// GeneratedEntry is one entry of a generated module, with the marker call sites whose function reaches it.
type GeneratedEntry struct {
	Key       string
	Kind      entrymodules.Kind
	FamilyTag string
	TypeID    string
	TypeName  string
	Reached   []typefunctions.ReachingSite
}

// GeneratedModules maps each module the last generate wrote (its name under types/, no extension) to its entries.
// Recorded under target scriptc only: `mion compile` reads it to report a scriptc finding at the calls that demanded the code.
func (sess *Session) GeneratedModules() map[string][]GeneratedEntry {
	return sess.generatedModules
}

func (sess *Session) recordGeneratedModules(graph entrymodules.Graph, rtOpts typefunctions.RenderOpts) {
	if !sess.opts.Target.IsScriptc() {
		return
	}
	reached := typefunctions.ReachingSites(graph, rtOpts.RootedSites)
	grouping := sess.moduleGrouping()
	modules := make(map[string][]GeneratedEntry, len(graph))
	for key, entry := range graph {
		generated := GeneratedEntry{Key: key, Kind: entry.Kind, FamilyTag: entry.FamilyTag, Reached: reached[key]}
		if entry.Kind == entrymodules.KindTypeFn {
			generated.TypeID = typefunctions.EntryTypeID(entry)
			if node := sess.cache.NodeByID(generated.TypeID); node != nil {
				generated.TypeName = node.TypeName
			}
		}
		module := entrymodules.ModuleOf(entry, grouping)
		modules[module] = append(modules[module], generated)
	}
	sess.generatedModules = modules
}
