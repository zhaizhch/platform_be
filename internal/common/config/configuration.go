package config

import (
	"bytes"
	"encoding/json"
	"io"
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
		zap.S().Panicf("list the config files(%v) failed. error: %v", pathPattern, err)
	}

	var mergedBuf bytes.Buffer
	for _, configFile := range matches {
		if strings.HasPrefix(configFile, ".") {
			zap.S().Infof("ignore %s", configFile)
			continue
		}
		zap.S().Infof("AAAAAAAAA: %s", configFile)
		reader, newErr := os.Open(configFile) // #nosec G304 -- config file path is validated
		if newErr != nil {
			zap.S().Panicf("open config file(%s) failed. error: %v", configFile, newErr)
		}

		nBytes, copyErr := io.Copy(&mergedBuf, reader)
		if copyErr != nil {
			zap.S().Panicf("read config file(%s) failed. error: %v", configFile, copyErr)
		}

		mergedBuf.WriteString("\n")

		zap.S().Infof("config file %v detected, %d bytes read", configFile, nBytes)
	}

	config, err := parseConfigFromBytes(&mergedBuf)
	if err != nil {
		zap.S().Panicf("parse merged config file failed. error: %v", err)
	}
	configInstance.Lock()
	err = copier.CopyWithOption(configInstance.configuration, config, copier.Option{DeepCopy: true})
	if err != nil {
		panic("copy config failed. error: " + err.Error())
	}
	configInstance.Unlock()
}

// ParseConfigFromBytes parse config from bytes input.
func parseConfigFromBytes(content *bytes.Buffer) (*Configuration, error) {
	var err error
	config := &Configuration{}

	viper.SetConfigType("yaml")

	// Accept environment variables overridding, e.g. CONFIG_DB_MASTER_USER for master database user.
	viper.AutomaticEnv()
	viper.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	viper.SetEnvPrefix("CONFIG")

	err = viper.ReadConfig(content)
	if err != nil {
		return nil, err
	}

	err = viper.Unmarshal(config)
	if err != nil {
		return nil, err
	}

	err = config.Validate()
	if err != nil {
		return nil, err
	}

	return config, nil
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
