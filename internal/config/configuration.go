package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"io"
	"os"
	"path/filepath"
)

// Validate validates configuration.
func (c Configuration) Validate() error {
	// TODO
	return nil

	// validate := validator.New()
	// validate.SetTagName("validate")
	// return validate.Struct(c)
}

// String to string
func (c Configuration) String() string {
	if content, err := json.Marshal(c); err == nil {
		return string(content)
	}
	return fmt.Sprintf("<Configuration>")
}

// ParseConfigs read group of config files in yaml
func (c *Configuration) ParseConfigs(pathPattern string) {
	matches, err := filepath.Glob(pathPattern)
	if err != nil {
		logrus.Panicf("list the config files(%v) failed. error: %v", pathPattern, err)
	}

	var mergedBuf bytes.Buffer
	for _, configFile := range matches {
		reader, newErr := os.Open(configFile)
		if newErr != nil {
			logrus.Panicf("open config file(%s) failed. error: %v", configFile, newErr)
		}

		nBytes, copyErr := io.Copy(&mergedBuf, reader)
		if copyErr != nil {
			logrus.Panicf("read config file(%s) failed. error: %v", configFile, copyErr)
		}

		mergedBuf.WriteString("\n")

		logrus.Infof("config file %v detected, %d bytes read", configFile, nBytes)
	}

	err = c.parseConfigFromBytes(&mergedBuf)
	if err != nil {
		logrus.Panicf("parse merged config file failed. error: %v", err)
	}
	configInstance = c
}

// ParseConfigFromBytes parse config from bytes input.
func (c *Configuration) parseConfigFromBytes(content *bytes.Buffer) error {
	var err error
	config := &Configuration{}

	viper.SetConfigType("yaml")

	err = viper.ReadConfig(content)
	if err != nil {
		return err
	}

	err = viper.Unmarshal(config)
	if err != nil {
		return err
	}

	err = config.Validate()
	if err != nil {
		return err
	}

	*c = *config
	return nil
}

var configInstance *Configuration

// GetConfig get config instance
func GetConfig() *Configuration {
	return configInstance
}
