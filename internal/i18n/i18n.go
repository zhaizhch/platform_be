// Package i18n for localization
package i18n

import (
	"encoding/json"
	"fmt"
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
	switch lang {
	case "en":
		return enLocalizer
	case "zh":
		return zhLocalizer
	default:
		return enLocalizer
	}
}

// loadLocaleFiles load each local file
func loadLocaleFiles() {
	// Determine the directory of this source file so we can build an absolute
	// path to the locales directory. This avoids issues when tests run from
	// different working directories.
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		zap.S().Warn("failed to determine caller for i18n locale path")
		return
	}
	baseDir := filepath.Dir(filename)
	localesDir := filepath.Join(baseDir, Root)

	// load domain specific locale files
	domains := []string{"project", "quota", "image"}
	for _, local := range SupportedLocals {
		for _, d := range domains {
			path := filepath.Join(localesDir, fmt.Sprintf("%s.%s.json", d, local))
			if _, err := bundle.LoadMessageFile(path); err != nil {
				zap.S().Warnw("failed to load locale file", "path", path, "err", err)
				// continue loading other files instead of aborting
				continue
			}
		}
	}
	zhLocalizer = goi18n.NewLocalizer(bundle, "zh")
	enLocalizer = goi18n.NewLocalizer(bundle, "en")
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
