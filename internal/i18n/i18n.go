// Package i18n for localization
package i18n

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"go.uber.org/zap"
	"golang.org/x/text/language"
)

const (
	// DefaultLocal language: en
	DefaultLocal = "en"
	// Root path for language files
	Root = "locales"
)

// SupportedLocals supported local language
var SupportedLocals = []string{
	"en",
	"zh",
}

var (
	bundle    *goi18n.Bundle
	localizer *goi18n.Localizer
	once      sync.Once
)

func init() {
	once.Do(func() {
		bundle = goi18n.NewBundle(language.English)
		bundle.RegisterUnmarshalFunc("json", json.Unmarshal)

		// load language files
		loadLocaleFiles()
	})
}

// loadSystemLanguage get language
func loadSystemLanguage() string {
	// Implements the following locale priority order: LC_ALL, LC_MESSAGES, LANG
	langStr := os.Getenv("LC_ALL")
	if langStr == "" {
		langStr = os.Getenv("LC_MESSAGES")
	}
	if langStr == "" {
		langStr = os.Getenv("LANG")
	}

	if langStr == "" {
		zap.S().Infof(
			"Couldn't find the LC_ALL, LC_MESSAGES or LANG environment variables, defaulting to en")
		return DefaultLocal
	}

	pieces := strings.Split(langStr, ".")
	if len(pieces) != 2 {
		zap.S().Infof("Unexpected system language (%s), defaulting to en", langStr)
		return DefaultLocal
	}

	title := strings.Split(pieces[0], "_")
	if len(title) != 2 {
		zap.S().Infof("Unexpected system language (%s), defaulting to en", langStr)
		return DefaultLocal
	}

	supported := false
	for _, local := range SupportedLocals {
		if local == title[0] {
			supported = true
			break
		}
	}
	if !supported {
		zap.S().Infof("Unsupported system language (%s), defaulting to en", langStr)
		return DefaultLocal
	}

	return title[0]
}

// loadLocaleFiles load each local file
func loadLocaleFiles() {
	lang := loadSystemLanguage()
	for _, local := range SupportedLocals {
		path := fmt.Sprintf("%s/active.%s.json", Root, local)
		bundle.MustLoadMessageFile(path)
	}
	localizer = goi18n.NewLocalizer(bundle, lang)
}

// T translate sentences without parameter
func T(messageID string) string {
	msg, err := localizer.Localize(&goi18n.LocalizeConfig{
		MessageID: messageID,
	})
	if err != nil {
		zap.S().Warnf("Error localizing message %s: %s", messageID, err.Error())
		return messageID
	}

	return msg
}

// TWithData translate sentences with parameter
func TWithData(messageID string, templateData map[string]interface{}) string {
	msg, err := localizer.Localize(&goi18n.LocalizeConfig{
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
func TPlural(messageID string, count interface{}, templateData map[string]interface{}) string {
	if templateData == nil {
		templateData = make(map[string]interface{})
	}

	// set count into data
	templateData["Count"] = count

	msg, err := localizer.Localize(&goi18n.LocalizeConfig{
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
