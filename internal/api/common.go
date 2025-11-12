// Package api provides common API functions for the platform.
package api

import (
	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/types"
)

// platformID is the platform ID of UUID format
var platformID types.UUID

// GetPlatformID return platform ID of UUID format
func GetPlatformID() types.UUID {
	if platformID.IsEmpty() {
		platformIDStr := env.GetEnv("PLATFORM_ID")

		if platformIDStr == "" {
			// use the hard-coded ID now
			platformIDStr = types.PlatformEntityID
		}

		var err error
		platformID, err = types.ParseUUID(platformIDStr)
		if err != nil {
			panic("failed to parse platform id")
		}
	}
	return platformID
}
