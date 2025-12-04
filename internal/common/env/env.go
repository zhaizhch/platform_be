// Package env provides environment variable related functions.
package env

import (
	"os"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/auth"
)

// namespace is user working namespace
var namespace = "ai"

// GetServiceToken 从环境变量获取service token
// 优先从 SERVICE_TOKEN 环境变量获取，如果不存在则从 PLATFORM_SERVICE_TOKEN 获取
// 如果都不存在，返回空字符串
func GetServiceToken() string {
	// 优先从 SERVICE_TOKEN 环境变量获取
	if token := os.Getenv("SERVICE_TOKEN"); token != "" {
		return token
	}

	// 如果 SERVICE_TOKEN 不存在，尝试从 PLATFORM_SERVICE_TOKEN 获取
	if token := os.Getenv("PLATFORM_SERVICE_TOKEN"); token != "" {
		return token
	}

	return ""
}

// GetServiceTokenWithPrefix 从环境变量获取service token，并添加Bearer前缀
// 如果token已经包含Bearer/Basic 前缀，则直接返回
// 否则默认添加 "Bearer " 前缀
func GetServiceTokenWithPrefix() string {
	token := GetServiceToken()
	if token == "" {
		return ""
	}

	// 如果token已经包含Basic / Bearer 前缀，直接返回
	if strings.HasPrefix(strings.ToLower(token), strings.ToLower(auth.AuthzBearer)+" ") ||
		strings.HasPrefix(strings.ToLower(token), strings.ToLower(auth.AuthzUserPass)+" ") {
		return token
	}

	// 默认添加Bearer前缀
	return auth.AuthzBearer + " " + token
}

// GetEnvOrDefault 获取环境变量值，如果不存在则返回默认值
func GetEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// GetEnv 获取环境变量值，如果不存在返回空字符串
func GetEnv(key string) string {
	return os.Getenv(key)
}

// GetEnvRequired 获取必需的环境变量，如果不存在则panic
func GetEnvRequired(key string) string {
	value := os.Getenv(key)
	if value == "" {
		panic("required environment variable " + key + " is not set")
	}
	return value
}

// GetEnvAipilotAEADKey 获取必需的环境变量`AIPILOT_AEAD_KEY`，如果不存在则panic
func GetEnvAipilotAEADKey() string {
	return GetEnv("AIPILOT_AEAD_KEY")
}

// GetNamespace 获取必需的环境变量`POD_NAMESPACE`，如果不存在则使用默认值"ai"
func GetNamespace() string {
	return GetEnvOrDefault("POD_NAMESPACE", namespace)
}
