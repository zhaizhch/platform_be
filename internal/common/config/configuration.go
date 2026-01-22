package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/filewatcher"

	"github.com/fsnotify/fsnotify"
	"github.com/jinzhu/copier"
	"github.com/spf13/viper"
	"go.uber.org/zap"
)

// Validate validates configuration.
func (c *Configuration) Validate() error {
	// TODO - move to validator
	// validate := validator.New()
	// validate.SetTagName("validate")
	// return validate.Struct(c)
	return nil
}

// String to string
func (c *Configuration) String() string {
	if content, err := json.Marshal(c); err == nil {
		return string(content)
	}
	return "<Configuration>"
}

// ParseConfigs read group of config files in yaml
func ParseConfigs(pathPattern string) {
	matches, err := filepath.Glob(pathPattern)
	zap.S().Infof("%s", pathPattern)
	if err != nil {
		zap.S().Panicf("ParseConfigs - failed to get config files(%v) with error: %v", pathPattern, err)
	}

	// Use a fresh viper instance to merge multiple YAML files properly.
	v := viper.New()
	v.SetConfigType("yaml")

	// Accept environment variables overriding.
	v.AutomaticEnv()
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.SetEnvPrefix("CONFIG")

	for _, configFile := range matches {
		if strings.HasPrefix(configFile, ".") {
			zap.S().Infof("ParseConfigs - ignored %s", configFile)
			continue
		}

		zap.S().Infof("ParseConfigs - loading config file %s", configFile)

		f, newErr := os.Open(configFile) // #nosec G304 -- config file path is validated
		if newErr != nil {
			zap.S().Panicf("ParseConfigs - open config file(%s) failed with error: %v", configFile, newErr)
		}

		if err := v.MergeConfig(f); err != nil {
			_ = f.Close()
			zap.S().Panicf("ParseConfigs - merge config file(%s) failed with error: %v", configFile, err)
		}
		_ = f.Close()

		zap.S().Infof("ParseConfigs - config file %v merged", configFile)
	}

	config := &Configuration{}
	if err := v.Unmarshal(config); err != nil {
		zap.S().Panicf("ParseConfigs - parse merged config failed with error: %v", err)
	}

	if err := config.Validate(); err != nil {
		zap.S().Panicf("ParseConfigs - config validate failed with error: %v", err)
	}

	configInstance.Lock()
	err = copier.CopyWithOption(configInstance.configuration, config, copier.Option{DeepCopy: true})
	if err != nil {
		configInstance.Unlock()
		panic("ParseConfigs - copy config failed with error: " + err.Error())
	}
	configInstance.Unlock()
}

var configInstance = Config{
	configuration: &Configuration{},
}

// GetConfig get config instance
func GetConfig() *Configuration {
	configInstance.Lock()
	defer configInstance.Unlock()
	return configInstance.configuration
}

// WatchConfig listen the changes of the configuration file
func WatchConfig(path string, stopCh chan os.Signal) {
	dirPath := path
	for strings.Contains(strings.Split(dirPath, "/")[len(strings.Split(dirPath, "/"))-1], "*") {
		dirPath = filepath.Dir(dirPath)
	}
	fileWatcher, err := filewatcher.NewFileWatcher(dirPath)
	if err != nil {
		zap.S().Errorf("failed to create filewatcher for %s: %v", path, err)
		return
	}

	eventCh := fileWatcher.Events()
	errCh := fileWatcher.Errors()
	for {
		select {
		case event, ok := <-eventCh:
			if !ok {
				return
			}
			zap.S().Infof("watch %s event: %v", dirPath, event)
			if event.Op&fsnotify.Write == fsnotify.Write || event.Op&fsnotify.Create == fsnotify.Create {
				ParseConfigs(path)
			}
		case err, ok := <-errCh:
			if !ok {
				return
			}
			zap.S().Infof("watch %s error: %v", path, err)
		case <-stopCh:
			return
		}
	}
}
