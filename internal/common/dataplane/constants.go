// Package dataplane holds constants and helpers shared between Infercenter (HTTPRoute) and InferProxy (ext_proc),
// including APP hostname derivation from Dataplane.Endpoint and serving task id.
package dataplane

// App auth mode string values (custom_backend.auth_mode, AuthorizeAppService response, HTTPRoute label logic).
const (
	AppAuthModePlatform    = "platform"
	AppAuthModePassthrough = "passthrough"
)

// AppBypassPathPrefixesHeader carries the APP service auth bypass allowlist as comma-separated path prefixes.
// Matching happens on APP-native path (after normalizing /apps/... gateway semantics).
const AppBypassPathPrefixesHeader = "X-Aipilot-App-" + "Auth-Bypass-Path-Prefixes"

// AppTaskIDHeader is set by the gateway for APP HTTPRoutes so ext_proc can resolve the task when :path no longer contains /apps/... (strip-prefix rewrite).
const AppTaskIDHeader = "X-Aipilot-App-Task-Id"

// GatewayStripPrefixHeader is "true" or "false", matching custom_backend.gateway_strip_prefix for the matched route (platform entry only).
const GatewayStripPrefixHeader = "X-Aipilot-Gateway-Strip-Prefix"
