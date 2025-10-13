// Package passwd general functions
package passwd

import (
	"crypto/rand"
	"encoding/base64"

	"gitlab.bjuci.io/platform-be/internal/common/util"
)

// GenerateAndEncryptPassword 生成密码进行aead加密
func GenerateAndEncryptPassword(aeadkey []byte) (cipher string, once string, err error) {
	plainBytes := make([]byte, 32)
	if _, err = rand.Read(plainBytes); err != nil {
		return "", "", err
	}

	plain := base64.RawURLEncoding.EncodeToString(plainBytes) // 可读、无特殊符号
	return util.EncryptAeadCTR(plain, aeadkey)                // 用前面提到的 AEAD
}
