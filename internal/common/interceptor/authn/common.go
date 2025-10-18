package authn

import (
	"errors"
	"strconv"
)

// GetValidSeconds converts a time string (e.g., "30m", "2h", "1d") to seconds.
func GetValidSeconds(validTime string) (int, error) {
	validSeconds := 0
	endChar := validTime[len(validTime)-1]
	number, err := strconv.Atoi(validTime[:len(validTime)-1])
	if err != nil {
		return 0, errors.New("invalid format for valid time")
	}

	switch endChar {
	case 'd', 'D':
		validSeconds = number * 60 * 60 * 24
	case 'h', 'H':
		validSeconds = number * 60 * 60
	case 'm', 'M':
		validSeconds = number * 60
	default:
		return 0, errors.New("invalid format for valid time")
	}

	return validSeconds, nil
}
