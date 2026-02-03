// Package i18n for localization
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"go.uber.org/zap"
	"golang.org/x/text/language"
)

const (
	// Root path for language files
	Root            = "locales"
	noLocaleFileErr = "Missing locale language file"
	// DefaultLanguage the fallback language used when none provided
	DefaultLanguage = "en"
)

// SupportedLocals supported local language
var SupportedLocals = []string{
	"en",
	"zh",
}

var (
	bundle      *goi18n.Bundle
	zhLocalizer *goi18n.Localizer
	enLocalizer *goi18n.Localizer
	once        sync.Once
)

func init() {
	once.Do(func() {
		bundle = goi18n.NewBundle(language.English)
		bundle.RegisterUnmarshalFunc("json", json.Unmarshal)

		// load language files
		loadLocaleFiles()
	})
}

// getLocalizer get local language
func getLocalizer(lang string) *goi18n.Localizer {
	tags, _, _ := language.ParseAcceptLanguage(lang) // e.g. zh-CN, en-US;q=0.9, en;q=0.8, *;q=0.5
	for i := range tags {
		base, _ := tags[i].Base()
		switch base.String() {
		case "en":
			return enLocalizer
		case "zh":
			return zhLocalizer
		}
	}
	return enLocalizer
}

// loadLocaleFiles load each local file
func loadLocaleFiles() {
	localesDir := findLocalesDir()
	if localesDir == "" {
		zap.S().Warn("failed to locate i18n locales directory")
		return
	}

	zap.S().Infof("loading i18n locales from: %s", localesDir)
	for _, local := range SupportedLocals {
		path := filepath.Join(localesDir, fmt.Sprintf("active.%s.json", local))
		_, err := bundle.LoadMessageFile(path)
		if err != nil {
			zap.S().Warnw("failed to load active locale file", "path", path, "err", err)
			return
		}
	}
	zhLocalizer = goi18n.NewLocalizer(bundle, "zh")
	enLocalizer = goi18n.NewLocalizer(bundle, "en")
}

func findLocalesDir() string {
	// 1. Try environment variable override
	if envPath := os.Getenv("PLATFORM_I18N_DIR"); envPath != "" {
		if isLocalesDir(envPath) {
			return envPath
		}
	}

	// 2. Try relative to executable (Production)
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		for _, rel := range []string{"locales", "../locales"} {
			path := filepath.Join(exeDir, rel)
			if isLocalesDir(path) {
				return path
			}
		}
	}

	// 3. Try relative to current source file (UT/Development fallback)
	_, filename, _, ok := runtime.Caller(0)
	if ok {
		baseDir := filepath.Dir(filename)
		// Locales is now in the project root, which is two levels up from internal/i18n
		path := filepath.Join(baseDir, "..", "..", "locales")
		if isLocalesDir(path) {
			return path
		}
	}

	// 4. Try current working directory
	if isLocalesDir("locales") {
		return "locales"
	}

	return ""
}

func isLocalesDir(path string) bool {
	// Check if the directory exists and contains at least one expected file
	if info, err := os.Stat(path); err != nil || !info.IsDir() {
		return false
	}
	// Check for a representative file
	testFile := filepath.Join(path, "active.en.json")
	if _, err := os.Stat(testFile); err == nil {
		return true
	}
	return false
}

// T translate sentences without parameter
func T(lang, messageID string) string {
	local := getLocalizer(lang)
	if local == nil {
		return noLocaleFileErr
	}
	msg, err := local.Localize(&goi18n.LocalizeConfig{
		MessageID: messageID,
	})
	if err != nil {
		zap.S().Warnf("Error localizing message %s: %s", messageID, err.Error())
		return messageID
	}

	return msg
}

// TWithData translate sentences with parameter
func TWithData(lang, messageID string, templateData map[string]interface{}) string {
	local := getLocalizer(lang)
	if local == nil {
		return noLocaleFileErr
	}
	msg, err := local.Localize(&goi18n.LocalizeConfig{
		MessageID:    messageID,
		TemplateData: templateData,
	})
	if err != nil {
		zap.S().Warnf("Error localizing message %s: %s", messageID, err.Error())
		return messageID
	}

	return msg
}

// TPlural translate sentences with plural
func TPlural(lang, messageID string, count interface{}, templateData map[string]interface{}) string {
	local := getLocalizer(lang)
	if local == nil {
		return noLocaleFileErr
	}
	if templateData == nil {
		templateData = make(map[string]interface{})
	}

	// set count into data
	templateData["Count"] = count

	msg, err := local.Localize(&goi18n.LocalizeConfig{
		MessageID:    messageID,
		PluralCount:  count,
		TemplateData: templateData,
	})
	if err != nil {
		zap.S().Warnf("Error localizing message %s: %s", messageID, err.Error())
		return messageID
	}

	return msg
}
