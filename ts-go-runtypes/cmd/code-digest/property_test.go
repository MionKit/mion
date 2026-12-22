package main

import (
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/microsoft/typescript-go/shim/core"
	"github.com/mionkit/mion/ts-go-runtypes/pkg/testfixtures"
)

// RAW_CODE in scripts/ci/lanes.mjs: paths the lanes hash raw, some holding deliberately broken code.
var notTokenHashed = regexp.MustCompile(`fixture|testdata|__snapshots__|(^|/)(_deps|node_modules|third_party)/|^packages/private-examples/|^packages/private-drizzle-example-app/src/server/|^container/pre-publish-e2e/(build|lint)-all\.mjs$|\.generated\.(ts|go)$`)

// Only what the go lane hashes, so a file this test reads always re-runs it; the JS oracle test sweeps the rest.
var goLanePaths = []string{"ts-go-runtypes/", "packages/run-types/src/"}

func repoCodeFiles(t *testing.T) (string, []string) {
	t.Helper()
	// git lists and the test reads packages/run-types/src from the real repo, outside the module.
	if err := testfixtures.DeclareInputs("packages/run-types/src"); err != nil {
		t.Fatal(err)
	}
	root, err := filepath.Abs(testfixtures.RepoRoot())
	if err != nil {
		t.Fatal(err)
	}
	listed, err := exec.Command("git", append([]string{"-C", root, "ls-files", "--"}, goLanePaths...)...).Output()
	if err != nil {
		t.Skipf("no git checkout: %v", err)
	}
	var files []string
	for _, file := range strings.Split(strings.TrimSpace(string(listed)), "\n") {
		if language(file) != "" && !notTokenHashed.MatchString(file) {
			files = append(files, file)
		}
	}
	if len(files) < 500 {
		t.Fatalf("only %d code files under %v: the sweep lost its corpus", len(files), goLanePaths)
	}
	return root, files
}

// tokenRanges lists every code token's [start, end); a comment can go before any start without touching a literal.
func tokenRanges(t *testing.T, filePath, text string) [][2]int {
	t.Helper()
	var ranges [][2]int
	hook := func(start, end int) { ranges = append(ranges, [2]int{start, end}) }
	var out strings.Builder
	if language(filePath) == "go" {
		if err := goTokens(text, &out, hook); err != nil {
			t.Fatalf("%s: %v", filePath, err)
		}
		return ranges
	}
	kind := core.ScriptKindTS
	if language(filePath) == "js" {
		kind = core.ScriptKindJS
	}
	if err := tsWalk(filePath, text, kind, &out, hook); err != nil {
		t.Fatalf("%s: %v", filePath, err)
	}
	return ranges
}

func insideCode(ranges [][2]int, offset int) bool {
	at := sort.Search(len(ranges), func(i int) bool { return ranges[i][1] > offset })
	return at < len(ranges) && ranges[at][0] <= offset
}

func atLineStart(text string, offset int) bool {
	lineStart := strings.LastIndexByte(text[:offset], '\n') + 1
	return strings.TrimSpace(text[lineStart:offset]) == ""
}

// insertNoise puts block comments before random tokens, and line comments and blank lines before tokens that start a line.
func insertNoise(rng *rand.Rand, text string, starts []int) string {
	picked := map[int]string{}
	for range 1 + rng.Intn(8) {
		offset := starts[rng.Intn(len(starts))]
		// A line holding a directive marker counts as code, so noise there is a real change.
		if onDirectiveLine(text, offset) {
			continue
		}
		switch {
		case atLineStart(text, offset) && rng.Intn(2) == 0:
			picked[offset] = "// noise " + strings.Repeat("x", rng.Intn(5)) + "\n\n"
		default:
			picked[offset] = "/* noise\n */ "
			if !atLineStart(text, offset) {
				// Without the leading space, `a/b` would become a line comment.
				picked[offset] = " /* noise */ "
			}
		}
	}
	offsets := make([]int, 0, len(picked))
	for offset := range picked {
		offsets = append(offsets, offset)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(offsets)))
	for _, offset := range offsets {
		text = text[:offset] + picked[offset] + text[offset:]
	}
	return text
}

func onDirectiveLine(text string, offset int) bool {
	lineStart := strings.LastIndexByte(text[:offset], '\n') + 1
	lineEnd := strings.IndexByte(text[offset:], '\n')
	if lineEnd == -1 {
		lineEnd = len(text) - offset
	}
	line := text[lineStart : offset+lineEnd]
	return len(directiveLines(line, tsDirectives)) > 0 || len(directiveLines(line, goDirectives)) > 0
}

var identifier = regexp.MustCompile(`\b[A-Za-z_][A-Za-z0-9_]{2,}\b`)

// Every repo file must digest without a raw fallback, so the lanes really skip comment-only commits.
func TestDigest_EveryRepoFileDigests(t *testing.T) {
	root, files := repoCodeFiles(t)
	var fellBack []string
	for _, file := range files {
		text, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			continue
		}
		if _, ok := digest(file, string(text)); !ok {
			fellBack = append(fellBack, file)
		}
	}
	if len(fellBack) > 0 {
		t.Fatalf("%d repo files fall back to raw hashing (fix the file, or teach code-digest its syntax):\n%s", len(fellBack), strings.Join(fellBack, "\n"))
	}
}

func TestInsertNoise_AfterADivision(t *testing.T) {
	for file, text := range map[string]string{"a.go": "package a\n\nvar x = b/c + d\n", "a.ts": "const x = b/c + d;\n"} {
		before, _ := digest(file, text)
		noisy := insertNoise(rand.New(rand.NewSource(1)), text, []int{strings.Index(text, "c + d")})
		if after, ok := digest(file, noisy); !ok || after != before || noisy == text {
			t.Errorf("%s: the noise is not a comment alone:\n%s", file, noisy)
		}
	}
}

// Seeded sweep over real repo files: noise keeps the digest, a renamed identifier moves it.
// Replay a reported seed with MION_FUZZ_SEED.
func TestFuzz_NoiseKeepsTheDigest(t *testing.T) {
	if testing.Short() {
		t.Skip("randomized sweep skipped under -short")
	}
	seed, origin, err := testfixtures.FuzzSeed("code-digest")
	if err != nil {
		t.Fatal(err)
	}
	t.Log(origin)
	rng := rand.New(rand.NewSource(seed))
	root, files := repoCodeFiles(t)
	for range 300 {
		file := files[rng.Intn(len(files))]
		raw, err := os.ReadFile(filepath.Join(root, file))
		if err != nil {
			continue
		}
		text := string(raw)
		before, ok := digest(file, text)
		if !ok {
			continue
		}
		ranges := tokenRanges(t, file, text)
		if len(ranges) == 0 {
			continue
		}
		starts := make([]int, len(ranges))
		for i, span := range ranges {
			starts[i] = span[0]
		}
		noisy := insertNoise(rng, text, starts)
		if after, ok := digest(file, noisy); !ok || after != before {
			t.Fatalf("seed %d: comments or blank lines moved the digest of %s (fallback=%v)\n--- noisy ---\n%s", seed, file, !ok, noisy)
		}
		names := identifier.FindAllStringIndex(text, -1)
		if len(names) == 0 {
			continue
		}
		name := names[rng.Intn(len(names))]
		renamed := text[:name[1]] + "Q" + text[name[1]:]
		// A name inside a comment is noise too, so only a name inside a code token must move it.
		if after, ok := digest(file, renamed); ok && after == before && insideCode(ranges, name[0]) {
			t.Fatalf("seed %d: renaming %q at %d in %s kept the digest", seed, text[name[0]:name[1]], name[0], file)
		}
	}
}
