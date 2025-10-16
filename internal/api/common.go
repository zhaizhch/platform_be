package api

import (
	"os"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

var platformID types.UUID

const (
	PLATFORM_ID_ENV = "PLATFORM_ID"
)

// GetPlatformID return platform ID of UUID format
func GetPlatformID() types.UUID {
	if platformID.IsEmpty() {
		platformIDStr := os.Getenv(PLATFORM_ID_ENV)
		if platformIDStr == "" {
			// use the hard-coded ID now
			platformIDStr = PlatformEntityID
		}

		var err error
		platformID, err = types.ParseUUID(platformIDStr)
		if err != nil {
			panic("failed to parse platform id")
		}
	}
	return platformID
}
