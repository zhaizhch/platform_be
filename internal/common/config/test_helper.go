//go:build test

package config

// SetConfigForTest replaces the global configuration instance during tests and returns a restore function.
func SetConfigForTest(cfg *Configuration) func() {
	configInstance.Lock()
	old := configInstance.configuration
	configInstance.configuration = cfg
	configInstance.Unlock()
	return func() {
		configInstance.Lock()
		configInstance.configuration = old
		configInstance.Unlock()
	}
}
