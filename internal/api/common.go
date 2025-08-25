package api

import (
	"fmt"
	"os"

	"gitlab.bjuci.io/platform-be/internal/common/types"
)

var platformID types.UUID

const (
	PLATFORM_ID_ENV = "PLATFORM_ID"
)

func GetPlatformID() (types.UUID, error) {
	platformIDStr := os.Getenv(PLATFORM_ID_ENV)
	if platformIDStr == "" {
		return types.UUID{}, fmt.Errorf("platform id environment variable %s must be set", PLATFORM_QUEUE_NAME)
	}

	var err error
	platformID, err = types.ParseUUID(platformIDStr)
	if err != nil {
		return types.UUID{}, fmt.Errorf("failed to parse platform id %s: %s", platformIDStr, err.Error())
	}

	return platformID, nil
}
