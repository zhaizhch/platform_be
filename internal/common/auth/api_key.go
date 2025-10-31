package auth

import (
	"strconv"

	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
)

// ValidTimeApikeyDefault 默认的API Key有效时间，单位为秒，默认30天
const ValidTimeApikeyDefault = 30 * 24 * 60 * 60

// GetValidSeconds 解析有效时间字符串，返回对应的秒数
func GetValidSeconds(validTime string) (int, error) {
	if len(validTime) < 2 {
		return 0, errors.NewRPCErrorf(codes.InvalidParams, "invalid format for valid time")
	}
	validSeconds := 0
	endChar := validTime[len(validTime)-1]
	number, err := strconv.Atoi(validTime[:len(validTime)-1])
	if err != nil {
		return 0, errors.NewRPCErrorf(codes.InvalidParams, "fail to parse valid time with err '%s'", err.Error())
	}
	switch endChar {
	case 'd', 'D':
		validSeconds = number * 60 * 60 * 24
	case 'h', 'H':
		validSeconds = number * 60 * 60
	case 'm', 'M':
		validSeconds = number * 60
	default:
		return 0, errors.NewRPCErrorf(codes.InvalidParams, "invalid format for valid time")
	}
	return validSeconds, nil
}
