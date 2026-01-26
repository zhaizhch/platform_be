// Package util contains utility functions for various common tasks.
package util

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/env"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"

	"golang.org/x/crypto/bcrypt"
	aead "golang.org/x/crypto/chacha20poly1305"
	"gorm.io/datatypes"
)

// bcryptCost is the cost of bcrypt for bcrypt hash
const bcryptCost = 12

// FetchJobUUIDFromName fetches the job UUID from the job name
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
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(source), bcryptCost)
	if err != nil {
		return "", fmt.Errorf("failed to hash source string, error: %w", err)
	}
	return string(hashedBytes), nil
}

// VerifyBcryptHashedString verify the input string with the hashed string
func VerifyBcryptHashedString(hashString, inputString string) error {
	return bcrypt.CompareHashAndPassword([]byte(hashString), []byte(inputString))
}

// DecodeIncomingPassword decode the password
func DecodeIncomingPassword(s string) (string, error) {
	if s == "" {
		return "", nil
	}
	decoded, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return "", fmt.Errorf("failed to decode incoming password: %w", err)
	}
	return string(decoded), nil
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

// CreateServiceHeader 创建一个用于服务间调用的通用Header
// 包含服务token和管理模式标识，方便代码重用
func CreateServiceHeader() *common.Header {
	return &common.Header{
		Token: env.GetServiceTokenWithPrefix(),
		Context: &common.Context{
			InManagementMode: true,
		},
	}
}

// CreateServiceHeaderWithTrace 创建一个带有 trace 信息的 service header
// 优先从 header 参数获取 trace 信息（包括 Id 和 Debug），如果没有则从 context 获取 trace 信息
// 这是一个通用函数，用于统一服务间调用的 header 构建逻辑，确保链路追踪信息正确传递
//
// 参数:
//   - ctx: 上下文，用于从 context 获取 trace 信息
//   - header: 可选的原始 header，如果提供且包含 trace 信息，则优先使用
//
// 返回:
//   - *common.Header: 带有 service token 和 trace 信息的 header
func CreateServiceHeaderWithTrace(ctx context.Context, header *common.Header) *common.Header {
	serviceHeader := CreateServiceHeader()

	// 优先从 header 参数获取 trace 信息（包括 Id 和 Debug）
	if header != nil && header.Trace != nil {
		if serviceHeader.Trace == nil {
			serviceHeader.Trace = &common.Trace{}
		}
		serviceHeader.Trace.Id = header.Trace.Id
		serviceHeader.Trace.Debug = header.Trace.Debug
	} else if traceInfo, ok := trace.GetTraceInfo(ctx); ok {
		// 如果 header 中没有 trace 信息，则从 context 获取
		if serviceHeader.Trace == nil {
			serviceHeader.Trace = &common.Trace{}
		}
		serviceHeader.Trace.Id = traceInfo.ID
	}

	return serviceHeader
}

// NormalizePath 规范化绝对路径
// 确保路径格式一致，统一使用正斜杠，保留开头的斜杠（如果是绝对路径）
// 例如: /public/platform-assets/models/xxx
func NormalizePath(path string) string {
	if path == "" {
		return ""
	}
	// 使用 filepath.Clean 清理路径
	cleaned := filepath.Clean(path)
	// 统一使用正斜杠
	cleaned = strings.ReplaceAll(cleaned, "\\", "/")
	// 保留开头的斜杠（如果是绝对路径）
	// filepath.Clean 可能会去掉开头的斜杠，如果是绝对路径需要恢复
	if strings.HasPrefix(path, "/") && !strings.HasPrefix(cleaned, "/") {
		cleaned = "/" + cleaned
	}
	return cleaned
}

// NormalizeRelativePath 规范化相对路径
// 确保路径格式一致，去掉多余的斜杠，去掉开头的斜杠
// 例如: models/xxx 或 model_storage/xxx
func NormalizeRelativePath(path string) string {
	if path == "" {
		return ""
	}
	// 使用 filepath.Clean 清理路径
	cleaned := filepath.Clean(path)
	// 统一使用正斜杠
	cleaned = strings.ReplaceAll(cleaned, "\\", "/")
	// 去掉开头的斜杠（相对路径不应该以斜杠开头）
	cleaned = strings.TrimPrefix(cleaned, "/")
	return cleaned
}

// ConvertIntStringToSlice 将以逗号分隔的int64数字组成的string转换为[]int64
func ConvertIntStringToSlice(intStr string) []int64 {
	strSlice := strings.Split(intStr, ",")
	intSlice := make([]int64, 0, len(strSlice))
	for _, strID := range strSlice {
		if id, err := strconv.ParseInt(strID, 10, 64); err == nil {
			intSlice = append(intSlice, id)
		}
	}
	return intSlice
}

// FirstNonEmpty 返回第一个非空字符串，如果全部为空则返回空字符串
func FirstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// NormalizeArch 将系统架构名称标准化为Go风格的架构名称
// x86_64 -> amd64
// aarch64 -> arm64
// 其他保持不变
func NormalizeArch(arch string) string {
	switch strings.ToLower(arch) {
	case "x86_64", "x86-64", "x64":
		return "amd64"
	case "aarch64":
		return "arm64"
	default:
		return arch
	}
}
