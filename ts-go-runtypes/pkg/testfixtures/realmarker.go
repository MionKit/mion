// Package testfixtures hosts the shared TypeScript fixtures for the Go test suites, plus RealMarkerPackage: the real
// `@mionjs/run-types` as virtual-filesystem overlay entries, so tests resolve it as a consumer install does and no stand-in can drift.
package testfixtures

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/mionkit/mion/ts-go-runtypes/pkg/constants"
	"sync"
)

// TemporalDTS is the canonical minimal `Temporal` ambient namespace, for fixtures that USE Temporal types; ONE embedded file, so no test mirrors it.
// The marker package itself degrades gracefully without it (guarded fallbacks in formats/datetime/temporalFormats.ts).
//
//go:embed temporal.d.ts
var TemporalDTS string

// MarkerPackagePrefix is the directory every RealMarkerPackage key lives under.
const MarkerPackagePrefix = "node_modules/@mionjs/run-types/"

var (
	markerOnce  sync.Once
	markerFiles map[string]string
	markerErr   error

	markerSrcOnce  sync.Once
	markerSrcFiles map[string]string
	markerSrcErr   error

	shippedOnce  sync.Once
	shippedFiles map[string]string
	shippedErr   error
)

// artifactDirSegment picks the pure-fn artifact files out of the dist walk.
const artifactDirSegment = string(filepath.Separator) + constants.PureFnArtifactDir + string(filepath.Separator)

// RealMarkerPackage returns the real `@mionjs/run-types` under MarkerPackagePrefix as its tarball installs it.
// Overlay it under a test cwd WITHOUT program roots; errors when the dist is unbuilt.
func RealMarkerPackage() (map[string]string, error) {
	// The rest of the dist is the package's own runtime, which a consumer's build never reads.
	markerOnce.Do(func() {
		markerFiles, markerErr = readMarkerPackage(func(path string) bool {
			return strings.HasSuffix(path, ".d.ts") || strings.Contains(path, artifactDirSegment)
		}, false)
	})
	return markerFiles, markerErr
}

// ShippedMarkerPackage is the whole tarball a scriptc build reads: the dist with its `.js`, and the `src` `.ts`
// the `scriptc` conditions point at.
func ShippedMarkerPackage() (map[string]string, error) {
	shippedOnce.Do(func() {
		shippedFiles, shippedErr = readMarkerPackage(func(path string) bool {
			return !strings.HasSuffix(path, ".map") && !strings.HasSuffix(path, ".tsbuildinfo")
		}, true)
	})
	return shippedFiles, shippedErr
}

// readMarkerPackage reads the manifest, the dist files keep picks and, withSource, every shipped `src` `.ts`.
func readMarkerPackage(keep func(path string) bool, withSource bool) (map[string]string, error) {
	pkgRoot := Repo("packages/run-types")
	files := map[string]string{}
	packageJSON, err := os.ReadFile(filepath.Join(pkgRoot, "package.json"))
	if err != nil {
		return nil, fmt.Errorf("testfixtures: reading the marker package.json: %w", err)
	}
	published, stripErr := withoutSourceCondition(packageJSON)
	if stripErr != nil {
		return nil, fmt.Errorf("testfixtures: rewriting the marker package.json as published: %w", stripErr)
	}
	files[MarkerPackagePrefix+"package.json"] = published
	distRoot := filepath.Join(pkgRoot, "dist")
	walkErr := readTree(files, pkgRoot, "dist", keep)
	if walkErr != nil {
		return nil, fmt.Errorf("testfixtures: reading the marker dist under %s (unbuilt? run `pnpm run check:builds`): %w", distRoot, walkErr)
	}
	if withSource {
		if err := readTree(files, pkgRoot, "src", func(path string) bool {
			return strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".spec.ts") && !strings.HasSuffix(path, ".test.ts")
		}); err != nil {
			return nil, fmt.Errorf("testfixtures: reading the marker src: %w", err)
		}
	}
	if len(files) < 2 {
		return nil, fmt.Errorf("testfixtures: no .d.ts files under %s — build the marker dist with `pnpm run check:builds`", distRoot)
	}
	return files, nil
}

// readTree adds each file under pkgRoot/dir that keep picks, keyed `<MarkerPackagePrefix><dir>/<path>`.
func readTree(files map[string]string, pkgRoot, dir string, keep func(path string) bool) error {
	root := filepath.Join(pkgRoot, dir)
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !keep(path) {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		files[MarkerPackagePrefix+dir+"/"+filepath.ToSlash(rel)] = string(content)
		return nil
	})
}

// withoutSourceCondition is scripts/lib/publish-manifest.mjs's twin: `source` dropped from `exports` and `imports` only.
func withoutSourceCondition(manifest []byte) (string, error) {
	var decoded map[string]any
	if err := json.Unmarshal(manifest, &decoded); err != nil {
		return "", err
	}
	for _, key := range []string{"exports", "imports"} {
		if value, ok := decoded[key]; ok {
			decoded[key] = dropSourceKeys(value)
		}
	}
	stripped, err := json.Marshal(decoded)
	if err != nil {
		return "", err
	}
	return string(stripped), nil
}

func dropSourceKeys(node any) any {
	switch typed := node.(type) {
	case map[string]any:
		out := make(map[string]any, len(typed))
		for key, value := range typed {
			if key == "source" {
				continue
			}
			out[key] = dropSourceKeys(value)
		}
		return out
	case []any:
		for i, value := range typed {
			typed[i] = dropSourceKeys(value)
		}
		return typed
	default:
		return node
	}
}

// RealMarkerSources returns the marker package's own `src/**/*.ts` under MarkerPackagePrefix. Layer it OVER RealMarkerPackage for the
// WORKSPACE shape, where a sibling resolves through the `source` condition; opt-in, because a consumer install has none of it.
func RealMarkerSources() (map[string]string, error) {
	markerSrcOnce.Do(func() { markerSrcFiles, markerSrcErr = readMarkerSources() })
	return markerSrcFiles, markerSrcErr
}

func readMarkerSources() (map[string]string, error) {
	srcRoot := Repo("packages/run-types/src")
	files := map[string]string{}
	walkErr := filepath.WalkDir(srcRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".ts") || strings.HasSuffix(path, ".spec.ts") || strings.HasSuffix(path, ".test.ts") {
			return nil
		}
		rel, relErr := filepath.Rel(srcRoot, path)
		if relErr != nil {
			return relErr
		}
		content, readErr := os.ReadFile(path)
		if readErr != nil {
			return readErr
		}
		files[MarkerPackagePrefix+"src/"+filepath.ToSlash(rel)] = string(content)
		return nil
	})
	if walkErr != nil {
		return nil, fmt.Errorf("testfixtures: reading the marker sources under %s: %w", srcRoot, walkErr)
	}
	return files, nil
}
