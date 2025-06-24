package authn

import (
	"errors"
	"strconv"
)

func GetValidSeconds(validTime string) (int, error) {
	validSeconds := 0
	endChar := validTime[len(validTime)-1]
	number, err := strconv.Atoi(validTime[:len(validTime)-1])
	if err != nil {
		return 0, errors.New("invalid format for valid time")
	}

	switch endChar {
	case 'd':
		fallthrough
	case 'D':
		validSeconds = number * 60 * 60 * 24
	case 'h':
		fallthrough
	case 'H':
		validSeconds = number * 60 * 60
	case 'm':
		fallthrough
	case 'M':
		validSeconds = number * 60
	default:
		return 0, errors.New("invalid format for valid time")
	}

	return validSeconds, nil
}
