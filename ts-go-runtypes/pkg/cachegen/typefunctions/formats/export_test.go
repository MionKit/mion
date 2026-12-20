package formats

// SetErrorKeyHook makes the push writer call hook with each key until restore runs. One global: no parallel tests.
func SetErrorKeyHook(hook func(key string)) (restore func()) {
	errorKeyHook = hook
	return func() { errorKeyHook = nil }
}

// ErrorKeySamples returns the params sets that reach every branch of the format's validation errors.
func ErrorKeySamples(name string) []map[string]any {
	return errorKeySamples[name]
}
