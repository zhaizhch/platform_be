// Package dataplane holds constants shared between Infercenter (HTTPRoute) and InferProxy (ext_proc).
package dataplane

// App auth mode string values (custom_backend.auth_mode, AuthorizeAppService response, HTTPRoute label logic).
const (
	AppAuthModePlatform    = "platform"
	AppAuthModePassthrough = "passthrough"
)

// ForwardedPrefixHeader tells the backend the externally visible path prefix (RFC 7239 / de-facto X-Forwarded-Prefix).
const ForwardedPrefixHeader = "X-Forwarded-Prefix"

// AppBypassPathPrefixesHeader carries the APP service auth bypass allowlist as comma-separated path prefixes.
// Matching happens on APP-native path (after /apps/... rewrite semantics).
const AppBypassPathPrefixesHeader = "X-Aipilot-App-" + "Auth-Bypass-Path-Prefixes"
