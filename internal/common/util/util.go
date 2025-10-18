// Package util contains utility functions for various common tasks.
//
//nolint:revive // util is a meaningful package name for common utilities
package util

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"golang.org/x/crypto/bcrypt"
	aead "golang.org/x/crypto/chacha20poly1305"
	"gorm.io/datatypes"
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

// EncodeSha256 encode the source string to sha256
func EncodeSha256(source string) string {
	h := sha256.New()
	h.Write([]byte(source))
	return hex.EncodeToString(h.Sum(nil))
}

// EncodeMd5 encode the source string to md5 (deprecated: use EncodeSha256 instead)
// Deprecated: MD5 is cryptographically weak. Use EncodeSha256 for new code.
func EncodeMd5(source string) string {
	return EncodeSha256(source)
}

// BcryptHash hash the source string with bcrypt
func BcryptHash(source string) (string, error) {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(source), BCRYPT_COST)
	if err != nil {
		return "", fmt.Errorf("failed to hash source string, error: %w", err)
	}
	return string(hashedBytes), nil
}

// VerifyBcryptHashedString verify the input string with the hashed string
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

// ConvertToJSON 将任意对象转换为datatypes.JSON格式
func ConvertToJSON(obj interface{}) (datatypes.JSON, error) {
	if obj == nil {
		return datatypes.JSON(nil), nil
	}

	jsonBytes, err := json.Marshal(obj)
	if err != nil {
		return datatypes.JSON(nil), err
	}

	return jsonBytes, nil
}

// EncryptAesCTR return aes Encrypted ciphertext
func EncryptAesCTR(plaintext, key []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	// IV长度必须等于block大小（16字节）
	iv := make([]byte, aes.BlockSize)
	if _, err := io.ReadFull(rand.Reader, iv); err != nil {
		return "", err
	}

	stream := cipher.NewCTR(block, iv)
	ciphertext := make([]byte, len(plaintext))
	stream.XORKeyStream(ciphertext, plaintext)

	// 将IV和密文拼接返回
	iv = append(iv, ciphertext...)
	return base64.StdEncoding.EncodeToString(iv), nil
}

// DecryptAesCTR return aes decrypted plaintext.
func DecryptAesCTR(ciphertext string, key []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	cipherBytes, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}

	if len(cipherBytes) < aes.BlockSize {
		return "", fmt.Errorf("密文过短")
	}

	iv := cipherBytes[:aes.BlockSize]
	cipherBytes = cipherBytes[aes.BlockSize:]

	stream := cipher.NewCTR(block, iv)
	plaintext := make([]byte, len(cipherBytes))
	stream.XORKeyStream(plaintext, cipherBytes)

	return string(plaintext), nil
}

// EncryptAeadCTR aead对称加密
func EncryptAeadCTR(plaintext string, key []byte) (cipher string, base64Nonce string, err error) {
	// 创建AEAD实例
	cipherAead, err := aead.New(key)
	if err != nil {
		return "", "", err
	}

	// 生成随机nonce(12字节)
	nonce := make([]byte, cipherAead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", "", err
	}

	ciphertext := cipherAead.Seal(nil, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(ciphertext), base64.StdEncoding.EncodeToString(nonce), nil
}

// DecryptAeadCTR aead解密
func DecryptAeadCTR(ciphertext, nonce string, key []byte) (string, error) {
	// 创建AEAD实例
	cipherAead, err := aead.New(key)
	if err != nil {
		panic(err)
	}

	cipherBytes, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil {
		return "", err
	}

	nonceBytes, err := base64.StdEncoding.DecodeString(nonce)
	if err != nil {
		return "", err
	}

	dst, err := cipherAead.Open(nil, nonceBytes, cipherBytes, nil)
	if err != nil {
		return "", err
	}

	return string(dst), nil
}

// SafeIntToUint32 安全地将int转换为uint32，避免溢出
func SafeIntToUint32(i int) uint32 {
	if i < 0 {
		return 0
	}
	if i > int(^uint32(0)) {
		return ^uint32(0) // 返回uint32的最大值
	}
	return uint32(i)
}

// SafeInt64ToUint32 安全地将int64转换为uint32，避免溢出
func SafeInt64ToUint32(i int64) uint32 {
	if i < 0 {
		return 0
	}
	if i > int64(^uint32(0)) {
		return ^uint32(0) // 返回uint32的最大值
	}
	return uint32(i)
}

// SafeIntToInt32 安全地将int转换为int32，避免溢出
func SafeIntToInt32(i int) int32 {
	if i < int(^int32(0)>>1) {
		return ^int32(0) >> 1 // 返回int32的最小值
	}
	if i > int(int32(^uint32(0)>>1)) {
		return int32(^uint32(0) >> 1) // 返回int32的最大值
	}
	return int32(i)
}
