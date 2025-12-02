// Package i18n for localization
package i18n

import (
	"encoding/json"
	"fmt"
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
	for _, local := range SupportedLocals {
		path := fmt.Sprintf("%s/active.%s.json", Root, local)
		_, err := bundle.LoadMessageFile(path)
		if err != nil {
			zap.S().Warnw("failed to load active locale file", err)
			return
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
