// Package scriptcbuild runs the strict scriptc build behind `mion compile --target scriptc` and reports each scriptc
// finding as a mion diagnostic at the code the user wrote: a project file through its rewrite map, a generated module
// at every marker call whose function runs it.
package scriptcbuild

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Envelope is scriptc's `--print diagnostics` output, schema "scriptc-diagnostics" version 1.
type Envelope struct {
	Schema        string    `json:"schema"`
	SchemaVersion int       `json:"schemaVersion"`
	Success       bool      `json:"success"`
	Phase         string    `json:"phase"`
	Diagnostics   []Finding `json:"diagnostics"`
}

// Finding is one scriptc diagnostic; lines and columns are 1-based.
type Finding struct {
	Code      string `json:"code"`
	Severity  string `json:"severity"`
	Message   string `json:"message"`
	Hint      string `json:"hint"`
	File      string `json:"file"`
	Line      int    `json:"line"`
	Column    int    `json:"column"`
	EndLine   int    `json:"endLine"`
	EndColumn int    `json:"endColumn"`
}

const (
	envelopeSchema  = "scriptc-diagnostics"
	envelopeVersion = 1
)

// FindBinary resolves the scriptc executable: the flag when given, else node_modules/.bin/scriptc searched upward
// from cwd, then PATH.
func FindBinary(cwd, flagValue string) (string, error) {
	if flagValue != "" {
		path := flagValue
		if !filepath.IsAbs(path) {
			path = filepath.Join(cwd, path)
		}
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("scriptc binary %s not found (--scriptc)", path)
		}
		return path, nil
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		candidate := filepath.Join(dir, "node_modules", ".bin", "scriptc")
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
		if filepath.Dir(dir) == dir {
			break
		}
	}
	if path, err := exec.LookPath("scriptc"); err == nil {
		return path, nil
	}
	return "", fmt.Errorf("scriptc not found: searched node_modules/.bin/scriptc upward from %s, then PATH; install scriptc or pass --scriptc PATH", cwd)
}

// Result is one scriptc run: Envelope is nil when stdout held none, Output then carries what scriptc printed.
type Result struct {
	Envelope *Envelope
	Status   int
	Output   string
}

// Run builds entry strict and static-only into out (scriptc's own default when empty) and reads its diagnostics.
func Run(binary, entry, out, cwd string) (Result, error) {
	args := []string{"build", "--strict", "--tier", "static-only", "--print", "diagnostics", entry}
	if out != "" {
		args = append(args, "-o", out)
	}
	command := exec.Command(binary, args...)
	command.Dir = cwd
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	runErr := command.Run()
	status := 0
	if runErr != nil {
		var exitErr *exec.ExitError
		if !errors.As(runErr, &exitErr) {
			return Result{}, fmt.Errorf("running %s: %w", binary, runErr)
		}
		status = exitErr.ExitCode()
	}
	envelope, ok := ParseEnvelope(stdout.Bytes())
	if !ok {
		return Result{Status: status, Output: strings.TrimSpace(stderr.String() + "\n" + stdout.String())}, nil
	}
	return Result{Envelope: envelope, Status: status}, nil
}

// ParseEnvelope reads stdout as the diagnostics envelope; false for anything else.
func ParseEnvelope(stdout []byte) (*Envelope, bool) {
	var envelope Envelope
	if err := json.Unmarshal(bytes.TrimSpace(stdout), &envelope); err != nil {
		return nil, false
	}
	if envelope.Schema != envelopeSchema || envelope.SchemaVersion != envelopeVersion {
		return nil, false
	}
	return &envelope, true
}
