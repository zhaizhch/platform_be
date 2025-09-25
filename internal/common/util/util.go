package util

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"golang.org/x/crypto/bcrypt"
)

const BCRYPT_COST = 12

// FetchJobUUIDFromName func TODO: change parse method later
func FetchJobUUIDFromName(name string) (types.JobID, error) {
	length := len(name)
	index := strings.Index(name, "-")
	if index+15 >= length-1 || index == length-1 {
		return types.JobID{}, fmt.Errorf("incorrect job name<%v> format", name)
	}

	return types.ParseUUID(name[index+16 : length])
}

func EncodeMd5(source string) string {
	h := md5.New()
	h.Write([]byte(source))
	return hex.EncodeToString(h.Sum(nil))
}

func BcryptHash(source string) (string, error) {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(source), BCRYPT_COST)
	if err != nil {
		return "", fmt.Errorf("failed to hash source string, error: %v", err)
	}
	return string(hashedBytes), nil
}

func VerifyBcryptHashedString(hashString, inputString string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashString), []byte(inputString))
}

// DerefString 获取字符串指针的值，如果指针为nil则返回空字符串
func DerefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DerefInt64 获取int64指针的值，如果指针为nil则返回0
func DerefInt64(i *int64) int64 {
	if i == nil {
		return 0
	}
	return *i
}
