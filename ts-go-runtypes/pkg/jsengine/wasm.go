//go:build js && wasm

package jsengine

import (
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"
)

// HookGlobalName is the synchronous host callback the playground installs: request-line JSON in, response-line JSON out,
// the exact stdio sidecar contract minus the process. When present BOTH ops route through it, so the browser generates the
// same deterministic samples as a native build.
const HookGlobalName = "__tsRunTypesJsEngine"

// hostEngine answers pattern jobs through the WASM host itself: no subprocess, no sidecar bundle.
// Single-threaded by construction (the WASM twin runs SingleThreaded), so nothing locks.
type hostEngine struct {
	nextID int
	// sessionKey mirrors sidecarEngine.sessionKey: the random run key unpinned generation mixes in, fresh per module instantiation.
	sessionKey uint32
}

// NewHostEngine returns the WASM engine: the host hook when installed, else direct host RegExp (validation only, generation needs randexp).
func NewHostEngine() Engine {
	return &hostEngine{sessionKey: newSessionKey()}
}

func (engine *hostEngine) TestPattern(source, flags string, samples []string) (TestResult, error) {
	if hook, ok := engineHook(); ok {
		result, err := engine.callHook(hook, sidecarJob{Op: "validate", Source: source, Flags: flags, Samples: samples})
		if err == nil {
			return TestResult{CompileError: result.CompileError, TimedOut: result.TimedOut, Offenders: result.Offenders}, nil
		}
		// A broken hook must never make validation worse than having no hook at all.
	}
	regExp, compileError := compileHostRegExp(source, flags)
	if compileError != "" {
		return TestResult{CompileError: compileError}, nil
	}
	var offenders []string
	for _, sample := range samples {
		// `g`/`y` make `.test` start where the last match ended.
		regExp.Set("lastIndex", 0)
		if !regExp.Call("test", sample).Bool() {
			offenders = append(offenders, sample)
		}
	}
	return TestResult{Offenders: offenders}, nil
}

func (engine *hostEngine) GeneratePattern(req GenerateRequest) (GenerateResult, error) {
	hook, ok := engineHook()
	if !ok {
		return GenerateResult{GenerateError: "sample generation is not available here (no " + HookGlobalName + " host hook installed)"}, nil
	}
	result, err := engine.callHook(hook, generateJobFor(req, resolveRunKey(req, engine.sessionKey)))
	if err != nil {
		// Degrade like an ungeneratable pattern, not like a missing runtime: the host itself is alive and validating.
		return GenerateResult{GenerateError: "host hook failed: " + err.Error()}, nil
	}
	return GenerateResult{CompileError: result.CompileError, GenerateError: result.GenerateError, TimedOut: result.TimedOut, Values: result.Values}, nil
}

func (engine *hostEngine) CheckRewrites(code string, samples []string) (RewriteResult, error) {
	hook, ok := engineHook()
	if !ok {
		return RewriteResult{}, errors.New("no " + HookGlobalName + " host hook installed")
	}
	result, err := engine.callHook(hook, sidecarJob{Op: "rewrite", Source: code, Samples: samples})
	return RewriteResult{TimedOut: result.TimedOut, Broken: result.Broken}, err
}

func engineHook() (js.Value, bool) {
	hook := js.Global().Get(HookGlobalName)
	if hook.Type() == js.TypeFunction {
		return hook, true
	}
	return js.Value{}, false
}

// callHook drives one job through the host hook; a throwing hook surfaces as an error, never a crash.
func (engine *hostEngine) callHook(hook js.Value, job sidecarJob) (result sidecarResult, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result, err = sidecarResult{}, fmt.Errorf("hook: %v", recovered)
		}
	}()
	engine.nextID++
	job.ID = engine.nextID
	request, err := json.Marshal(map[string]any{"v": 1, "jobs": []sidecarJob{job}})
	if err != nil {
		return sidecarResult{}, fmt.Errorf("hook request marshal: %w", err)
	}
	responseLine := hook.Invoke(string(request))
	if responseLine.Type() != js.TypeString {
		return sidecarResult{}, errors.New("hook: response is not a string")
	}
	var response sidecarResponse
	if err := json.Unmarshal([]byte(responseLine.String()), &response); err != nil {
		return sidecarResult{}, fmt.Errorf("hook response parse: %w", err)
	}
	if response.Error != "" {
		return sidecarResult{}, errors.New("hook: " + response.Error)
	}
	if len(response.Results) != 1 || response.Results[0].ID != job.ID {
		return sidecarResult{}, errors.New("hook: response does not match the request")
	}
	if response.Results[0].Error != "" {
		return sidecarResult{}, errors.New("hook: " + response.Results[0].Error)
	}
	return response.Results[0], nil
}

// compileHostRegExp constructs the host RegExp, turning the thrown SyntaxError (a syscall/js panic) into a CompileError message.
func compileHostRegExp(source, flags string) (regExp js.Value, compileError string) {
	defer func() {
		if recovered := recover(); recovered != nil {
			if jsErr, ok := recovered.(js.Error); ok {
				compileError = jsErr.Value.Get("message").String()
				return
			}
			compileError = fmt.Sprint(recovered)
		}
	}()
	regExp = js.Global().Get("RegExp").New(source, flags)
	return regExp, ""
}
