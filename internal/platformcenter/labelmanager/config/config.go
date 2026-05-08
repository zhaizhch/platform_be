// Package config provides runtime configuration for the label manager module.
// It contains functions to retrieve runtime-specific configuration values
// that are loaded from external configuration files (e.g., configmap).
// All functions provide fallback to default values from the api package constants.
package config

import (
	"gitlab.bjuci.io/platform-be/internal/common/config"
	"gitlab.bjuci.io/platform-be/internal/common/util"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/labelmanager/api"
)

// GetServicePort returns the main service port for Label Studio UI.
// Falls back to api.CustomBackendServicePort if not configured.
func GetServicePort() int {
	cfg := config.GetConfig()
	if cfg == nil || cfg.LabelManager.Ports.Service == 0 {
		return api.CustomBackendServicePort
	}
	return cfg.LabelManager.Ports.Service
}

// GetAgentPort returns the agent service port for AI annotation and export functionality.
// Falls back to api.CustomBackendAgentPort if not configured.
func GetAgentPort() int {
	cfg := config.GetConfig()
	if cfg == nil || cfg.LabelManager.Ports.Agent == 0 {
		return api.CustomBackendAgentPort
	}
	return cfg.LabelManager.Ports.Agent
}

// GetStartupTimeoutSeconds returns the startup timeout in seconds.
// Falls back to api.CustomBackendStartupTimeoutSec if not configured.
func GetStartupTimeoutSeconds() int {
	cfg := config.GetConfig()
	if cfg == nil || cfg.LabelManager.Timeout.StartupSeconds == 0 {
		return api.CustomBackendStartupTimeoutSec
	}
	return cfg.LabelManager.Timeout.StartupSeconds
}

// GetInferPath returns the inference path for Label Studio.
// Falls back to api.CustomBackendInferPath if not configured.
func GetInferPath() string {
	cfg := config.GetConfig()
	if cfg == nil || cfg.LabelManager.Paths.Infer == "" {
		return api.CustomBackendInferPath
	}
	return cfg.LabelManager.Paths.Infer
}

// GetMountPath returns the mount path for shared development storage.
// Falls back to api.ShareDevMountPath if not configured.
func GetMountPath() string {
	cfg := config.GetConfig()
	if cfg == nil || cfg.LabelManager.Paths.Mount == "" {
		return api.ShareDevMountPath
	}
	return cfg.LabelManager.Paths.Mount
}

// GetDataPath returns the Label Studio data path.
// Falls back to api.LabelStudioDataPath if not configured.
func GetDataPath() string {
	cfg := config.GetConfig()
	if cfg == nil || cfg.LabelManager.Paths.Data == "" {
		return api.LabelStudioDataPath
	}
	return cfg.LabelManager.Paths.Data
}

// GetLabelStudioRuntimeName returns the runtime name for Label Studio based on normalized architecture.
// Normalizes the arch string and looks up the configured runtime name.
// Falls back to API constants if not configured.
func GetLabelStudioRuntimeName(arch string) string {
	cfg := config.GetConfig()

	// Normalize architecture
	normalizedArch := util.NormalizeArch(arch)

	// Dictionary lookup
	runtimeMap := map[string]string{
		api.ArchAMD64: cfg.LabelManager.Runtime.LabelStudio.AMD64,
		api.ArchARM64: cfg.LabelManager.Runtime.LabelStudio.ARM64,
	}

	// Return configured value
	if runtimeName, exists := runtimeMap[normalizedArch]; exists && runtimeName != "" {
		return runtimeName
	}

	return api.RuntimeNameLabelStudioAMD64
}
