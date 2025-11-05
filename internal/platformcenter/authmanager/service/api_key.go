package service

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	nativeerr "errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"gitlab.bjuci.io/platform-be/internal/common/auth"
	"gitlab.bjuci.io/platform-be/internal/common/codes"
	"gitlab.bjuci.io/platform-be/internal/common/errors"
	"gitlab.bjuci.io/platform-be/internal/common/trace"
	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/dbmodel"
	pbcommon "gitlab.bjuci.io/platform-be/proto/aipilot/v2/common"
	pb "gitlab.bjuci.io/platform-be/proto/aipilot/v2/platformcenter/authmanager"

	"go.uber.org/zap"
	"gorm.io/gorm"
)

// Key 定义API Key的相关数据
var Key []byte

// KeyCipherBlock 定义AES加密的cipher block
var KeyCipherBlock cipher.Block

// KeyPath 定义AES Key的文件路径
const (
	KeyPath = "./secrets/encryption.key"
	AESKey  = "ENCRYPTION_KEY"
)

func init() {
	err := ReadAESKey(AESKey, true)
	if err != nil {
		zap.S().Errorf("fail to read AES key from env, try to read from file path: %s", KeyPath)
		// 如果环境变量中读取失败，则尝试在文件中读取
		err = ReadAESKey(KeyPath, false)
		if err != nil {
			zap.S().Errorf("fail to read AES key from file path: %s, error: %s", KeyPath, err.Error())
		}
	}
	zap.S().Info("Successfully read AES key")
}

// APIKeyInterface 定义APIKey的对外接口
type APIKeyInterface interface {
	ValidateAPIKey(ctx context.Context, key string) (KeyData, error)
	GenerateAPIKey(ctx context.Context, userName string, userID int64, request *pb.GetTokenRequest) (KeyData, error)
	RefreshAPIKey(ctx context.Context, keyRefreshData KeyRefreshData) (string, int64, error)
	ListAPIKeys(ctx context.Context, userID int64, paging *pbcommon.PagingRequest) (int64, []*api.APIKey, error)
	QueryAPIKeyWithID(ctx context.Context, keyID types.UUID) (KeyData, error)
	DeleteAPIKey(ctx context.Context, keyID types.UUID) error
	GenerateTaskAPIKey(ctx context.Context,
		userName string,
		userID int64,
		request *pb.CreateTaskAPIKeyRequest,
	) (KeyData, error)
	QueryTaskAPIKey(ctx context.Context, taskID types.UUID) (KeyData, error)
	DelTaskAPIKey(ctx context.Context, taskID types.UUID) error
}

// APIKeyService 定义APIKey的服务实现
type APIKeyService struct {
	db         *gorm.DB
	apiKeyImpl dbmodel.APIKeyInterface
}

// NewAPIKeyService 创建APIKeyService实例
func NewAPIKeyService(db *gorm.DB) APIKeyInterface {
	return &APIKeyService{
		db:         db,
		apiKeyImpl: dbmodel.NewAPIKeyDBModel(),
	}
}

// ReadAESKey 统一从文件或环境变量读取AES256 key
// fromEnv: true表示从环境变量读取，false表示从文件读取
// source: 环境变量名或文件路径
func ReadAESKey(source string, fromEnv bool) error { //nolint // complexity
	var keyBytes []byte
	var err error
	if fromEnv { //nolint // complexity
		keyStr := os.Getenv(source)
		parts := strings.Fields(keyStr)
		for _, part := range parts {
			num, err := strconv.Atoi(part)
			if err != nil {
				errStr := "invalid key format in env"
				zap.S().Errorf(errStr)
				return nativeerr.New(errStr)
			}
			if num < 0 || num > 255 {
				errStr := fmt.Sprintf("invalid key format. Number %d is out of byte range (0-255)", num)
				zap.S().Errorf(errStr)
				return nativeerr.New(errStr)
			}
			keyBytes = append(keyBytes, byte(num))
		}
	} else {
		file, err := os.Open(source) //nolint:gosec // file path is from config
		if err != nil {
			zap.S().Errorf("fail to open file, error: %s", err.Error())
			return err
		}
		defer func(file *os.File) {
			err = file.Close()
			if err != nil {
				zap.S().Errorf("fail to close file, error: %s", err.Error())
			}
		}(file)

		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := scanner.Text()
			parts := strings.Fields(line)
			for _, part := range parts {
				num, err := strconv.Atoi(part)
				if err != nil {
					errStr := "invalid key file format"
					zap.S().Errorf(errStr)
					return nativeerr.New(errStr)
				}
				if num < 0 || num > 255 {
					errStr := fmt.Sprintf("invalid key file format. Number %d is out of byte range (0-255)", num)
					zap.S().Errorf(errStr)
					return nativeerr.New(errStr)
				}
				keyBytes = append(keyBytes, byte(num))
			}
		}
		if err := scanner.Err(); err != nil {
			errStr := fmt.Sprintf("fail to scan key file, error: %s", err.Error())
			zap.S().Errorf(errStr)
			return nativeerr.New(errStr)
		}
	}

	if len(keyBytes) != 32 {
		errStr := fmt.Sprintf("the key in %s is not with valid len 32, its len is %d", source, len(keyBytes))
		zap.S().Errorf(errStr)
		return nativeerr.New(errStr)
	}

	Key = keyBytes
	KeyCipherBlock, err = aes.NewCipher(Key)
	if err != nil {
		errStr := fmt.Sprintf("fail to get the key's cipher block with error <%v>", err)
		zap.S().Errorf(errStr)
		return nativeerr.New(errStr)
	}
	return nil
}

// createAPIKey
//   - 当taskID为空时，根据userName和validSeconds为用户生成APIKey
//     返回的格式为： key_id#b64-encrypted-data"b64-iv"expireTime
//     b64-encrypted-data的内容为 B64(AES256(user_id#expireTime))
//   - 当taskID不为空时，根据taskID userID和validSeconds为task生成task APIKey
//     返回的格式为： key_id#task_id#b64-encrypted-data"b64-iv"expireTime
//     b64-encrypted-data的内容为 B64(AES256(user_id#task_id#expireTime))

func createAPIKey(ctx context.Context,
	keyID types.UUID,
	userName string,
	userID int64,
	validSeconds int,
	taskID string,
) (string, error) {
	// 生成随机的初始化向量iv
	iv, err := generateRandomBytes(aes.BlockSize)
	if err != nil {
		logger := trace.GetLogger(ctx)
		logger.Errorf("fail to generate random bytes, err: %s", err.Error())
		return "", err
	}
	// B64编码iv
	encodediv := base64.StdEncoding.EncodeToString(iv)

	// 根据有效期，计算过期时间
	expireTime := time.Now().Unix() + int64(validSeconds)

	// 组装API Key的明文
	plainText := ""
	if taskID == "" {
		// user_id#expireTime#user_id
		plainText += userName + "#" + strconv.FormatInt(expireTime, 10) + "#" + strconv.FormatInt(userID, 10)
	} else {
		// user_id#task_id#expireTime#user_id
		plainText += userName + "#" + taskID + "#" + strconv.FormatInt(expireTime, 10) + "#" + strconv.FormatInt(userID, 10)
	}

	// 填充数据
	byteText := pkcs7Padding([]byte(plainText), KeyCipherBlock.BlockSize())

	// 创建加密模式，使用CBC
	mode := cipher.NewCBCEncrypter(KeyCipherBlock, iv)

	// 加密
	cipherText := make([]byte, len(byteText))
	mode.CryptBlocks(cipherText, byteText)

	// B64编码密文
	encodedText := base64.StdEncoding.EncodeToString(cipherText)

	keyData := ""
	if taskID == "" {
		// 返回 key_id#b64-encrypted-data"b64-iv"expireTime
		keyData += keyID.String() + "#" + encodedText
		keyData += "\"" + encodediv + "\"" + strconv.FormatInt(expireTime, 10)
	} else {
		// 返回key_id#task_id#b64-encrypted-data"b64-iv"expireTime
		keyData += keyID.String() + "#" + taskID + "#" + encodedText
		keyData += "\"" + encodediv + "\"" + strconv.FormatInt(expireTime, 10)
	}

	return keyData, nil
}

// decryptAPIKey 解密API key 或 Task API Key
// b64CiperText的格式为：key_id#b64-encrypted-data 或 key_id#task_id#b64-encrypted-data
// Task API Key 返回的格式为：user_id#task_id#expireTime
// 默认API Key返回格式为：user_id#expireTime
func decryptAPIKey(ctx context.Context, b64CiperText string, b64iv string) (string, error) {
	log := trace.GetLogger(ctx)
	// 根据key的分段确定是哪种类型的key
	splitStrs := strings.Split(b64CiperText, "#")
	isTaskAPIKey := len(splitStrs) == 3
	isNormalAPIKey := len(splitStrs) == 2
	if !isTaskAPIKey && !isNormalAPIKey {
		errStr := "invalid APIKey format"

		log.Error(errStr)

		return "", nativeerr.New(errStr)
	}

	// b64 解码 iv
	iv, err := base64.StdEncoding.DecodeString(b64iv)
	if err != nil {
		log.Errorf("fails to decode the iv, error: %s", err.Error())

		return "", fmt.Errorf("fail to get iv from the key")
	}

	// 获得加密的部分
	keyEncrpt := ""
	if isTaskAPIKey {
		keyEncrpt = splitStrs[2]
	} else {
		keyEncrpt = splitStrs[1]
	}

	// b64 解码 密文
	cipherText, err := base64.StdEncoding.DecodeString(keyEncrpt)
	if err != nil {
		log.Errorf("fails to decode the encrypted key, error: %s", err.Error())

		return "", fmt.Errorf("fail to decode encrypted text")
	}

	block, err := aes.NewCipher(Key)
	if err != nil {
		log.Errorf("fails to generate new cipher, error: %s", err.Error())
		return "", err
	}

	// 创建解密模式
	mode := cipher.NewCBCDecrypter(block, iv)

	// 解密
	plainText := make([]byte, len(cipherText))
	mode.CryptBlocks(plainText, cipherText)

	// 去除填充
	plainText, err = pkcs7UnPadding(plainText)
	if err != nil {
		log.Errorf("fails to unpadding, error: %s", err.Error())

		return "", err
	}

	return string(plainText), nil
}

// validateTaskAPIKey 验证Task API Key的有效性
func (s *APIKeyService) validateTaskAPIKey(ctx context.Context, key string) (KeyData, error) {
	log := trace.GetLogger(ctx)
	splitStrs := strings.Split(key, "#")

	keyID := splitStrs[0]
	taskID := splitStrs[1]
	// 查询该key是否存在

	taskAPIKey, err := s.apiKeyImpl.SelectTaskKey(s.db, types.MustParseUUID(taskID))
	if err != nil {
		return KeyData{}, errors.NewRPCError(codes.FailedQueryAPIKey, err.Error())
	}

	// 检查key的内容是否与数据库中的相同
	if taskAPIKey.Key != splitStrs[2] {
		log.Errorf("the key is inconsistent with the key in DB")
		return KeyData{}, errors.NewRPCErrorf(codes.FailedValidateKey,
			"the key(%v) is inconsistent with the key in DB", key)
	}

	// 检查key_id的内容是否与数据库中的相同
	if taskAPIKey.KeyID.String() != keyID {
		log.Errorf(
			"the key id is inconsistent with the key id in DB")
		return KeyData{}, errors.NewRPCErrorf(codes.FailedValidateKey,
			"the keyID(%v) is inconsistent with the keyID in DB", key)
	}

	iv := taskAPIKey.Iv
	keydata, err := decryptAPIKey(ctx, key, iv)
	if err != nil {
		return KeyData{}, errors.NewRPCErrorf(codes.FailedValidateKey,
			"fail to decrypt the key(%v), error: %s", key, err)
	}

	// keydata的格式为： user_name#task_id#expireTime#user_id
	splitStrs = strings.Split(keydata, "#")
	userName := splitStrs[0]
	userIDStr := splitStrs[3]
	expireTime, _ := strconv.ParseInt(splitStrs[2], 10, 64)

	if expireTime < time.Now().Unix() {
		log.Errorf(
			"the key has expired, expire time: %v", expireTime)
		return KeyData{}, errors.NewRPCError(codes.ExpiredKey, "the key has expired")
	}

	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		log.Errorf("fail to parse userID from string %s, error: %s", userIDStr, err.Error())
		return KeyData{}, errors.NewRPCErrorf(codes.FailedValidateKey,
			"fail to parse userID from string %s, error: %s", userIDStr, err.Error())
	}
	return KeyData{
		KeyID:      types.MustParseUUID(keyID),
		Key:        key,
		UserName:   userName,
		UserID:     userID,
		ExpireTime: expireTime,
	}, nil
}

// validateTaskAPIKey 验证API Key的有效性
func (s *APIKeyService) validateAPIKey(ctx context.Context, key string) (KeyData, error) {
	log := trace.GetLogger(ctx)
	splitStrs := strings.Split(key, "#")

	keyID := splitStrs[0]
	// 查询该key是否存在
	APIKey, err := s.apiKeyImpl.SelectAPIKey(s.db, types.MustParseUUID(keyID))
	if err != nil {
		return KeyData{}, errors.NewRPCError(codes.FailedValidateKey, "don't find the key in DB")
	}
	// 查询key的内容是否与数据库中的相同
	if APIKey.Key != splitStrs[1] {
		log.Errorf(
			"the key is inconsistent with the key in DB")
		return KeyData{}, errors.NewRPCError(codes.FailedValidateKey, "the key is inconsistent with the key in DB")
	}

	iv := APIKey.Iv
	keydata, err := decryptAPIKey(ctx, key, iv)
	if err != nil {
		return KeyData{}, errors.NewRPCErrorf(codes.FailedValidateKey,
			"fail to decrypt the key(%v), error: %s", key, err)
	}

	// keydata的格式为： user_name#expireTime#user_id
	splitStrs = strings.Split(keydata, "#")
	userName := splitStrs[0]
	userIDStr := splitStrs[2]
	userID, err := strconv.ParseInt(userIDStr, 10, 64)
	if err != nil {
		log.Errorf("fail to parse userID from string %s, error: %s", userIDStr, err.Error())
		return KeyData{}, errors.NewRPCErrorf(codes.FailedValidateKey,
			"fail to parse userID from string %s, error: %s", userIDStr, err.Error())
	}
	expireTime, _ := strconv.ParseInt(splitStrs[1], 10, 64)

	if expireTime < time.Now().Unix() {
		log.Errorf(
			"the key has expired, expire time: %v", expireTime)

		return KeyData{}, errors.NewRPCError(codes.ExpiredKey, "the key has expired")
	}

	return KeyData{
		KeyID:      types.MustParseUUID(keyID),
		Key:        key,
		UserName:   userName,
		UserID:     userID,
		ExpireTime: expireTime,
	}, nil
}

// ValidateAPIKey 验证APIkey的有效性
func (s *APIKeyService) ValidateAPIKey(ctx context.Context, key string) (KeyData, error) {
	log := trace.GetLogger(ctx)
	// 检查Key的格式是否有效
	splitStrs := strings.Split(key, "#")
	isTaskAPIKey := len(splitStrs) == 3
	isNormalAPIKey := len(splitStrs) == 2
	if !isTaskAPIKey && !isNormalAPIKey {
		log.Errorf("the key format is invalid")
		return KeyData{}, errors.NewRPCError(codes.FailedValidateKey, "The key format is invalid")
	}

	if isTaskAPIKey {
		return s.validateTaskAPIKey(ctx, key)
	}
	return s.validateAPIKey(ctx, key)
}

// GenerateAPIKey service端为用户生成API Key的入口
func (s *APIKeyService) GenerateAPIKey(ctx context.Context,
	userName string,
	userID int64,
	request *pb.GetTokenRequest,
) (KeyData, error) {
	log := trace.GetLogger(ctx)
	validSeconds := 0
	if request.ValidPeriod != "" {
		seconds, errInfo := auth.GetValidSeconds(request.ValidPeriod)
		if errInfo != nil {
			log.Errorf("fail to get valid seconds from %s, error: %s", request.ValidPeriod, errInfo.Error())

			return KeyData{}, errInfo
		}
		validSeconds = seconds
	} else {
		validSeconds = auth.ValidTimeApikeyDefault
	}

	keyID := types.NewUUID()
	// 根据提供的用户名和过期时间获取加密的APIkey，返回的字符串包含Key和相关的数据
	keyData, err := createAPIKey(ctx, keyID, userName, userID, validSeconds, "")
	if err != nil {
		return KeyData{}, errors.NewRPCErrorf(codes.FailedGenerateAPIKey,
			"fail to generate API key, error: %s", err.Error())
	}

	// 获取返回的字符串中的key及其他数据
	splitStrs := strings.Split(keyData, "\"")
	keyForUser := splitStrs[0]
	iv := splitStrs[1]
	expireTime, _ := strconv.ParseInt(splitStrs[2], 10, 64)

	// 获取去除掉keyID部分的加密部分
	splitStrs = strings.Split(keyForUser, "#")
	keyEcrpPart := splitStrs[1]

	err = s.apiKeyImpl.InsertAPIKey(s.db, &api.APIKey{
		BaseModel: types.BaseModel{
			ID: keyID,
		},
		UserName:    userName,
		UserID:      userID,
		Key:         keyEcrpPart,
		Iv:          iv,
		ExpireTime:  expireTime,
		Description: request.Description,
		ValidPeriod: strconv.Itoa(validSeconds),
	})
	if err != nil {
		return KeyData{}, errors.NewRPCErrorf(codes.FailOnDBOperations, "create api ket error: %v", err)
	}

	return KeyData{
		KeyID:      keyID,
		Key:        keyForUser, // 为用户返回的Key由两部分组成，格式为key_id#key
		UserName:   userName,
		UserID:     userID,
		ExpireTime: expireTime,
	}, nil
}

// RefreshAPIKey service端根据提供的Key来刷新APIKey的入口
func (s *APIKeyService) RefreshAPIKey(ctx context.Context, keyRefreshData KeyRefreshData) (string, int64, error) {
	log := trace.GetLogger(ctx)
	validSeconds := 0
	if keyRefreshData.ValidTime != "" {
		seconds, errInfo := auth.GetValidSeconds(keyRefreshData.ValidTime)
		if errInfo != nil {
			log.Errorf(
				"fail to get valid seconds from %s, error: %s", keyRefreshData.ValidTime, errInfo.Error())

			return "", 0, errInfo
		}
		validSeconds = seconds
	} else {
		validSeconds = auth.ValidTimeApikeyDefault
	}

	keyID := keyRefreshData.KeyID
	// 根据提供的用户名和过期时间获取加密的APIkey，返回的字符串包含Key和相关的数据
	newKeyData, err := createAPIKey(ctx, keyID, keyRefreshData.UserName, keyRefreshData.UserID, validSeconds, "")
	if err != nil {
		return "", 0, errors.NewRPCErrorf(codes.FailedGenerateAPIKey, "failed create api key: %v", err)
	}

	// 获取返回的字符串中的key及其他数据
	splitStrs := strings.Split(newKeyData, "\"")
	keyForUser := splitStrs[0]
	iv := splitStrs[1]
	expireTime, _ := strconv.ParseInt(splitStrs[2], 10, 64)

	// 获取去除掉keyID部分的加密部分
	splitStrs = strings.Split(keyForUser, "#")
	keyEcrpPart := splitStrs[1]

	err = s.apiKeyImpl.UpdAPIKey(s.db, keyRefreshData.KeyID, &api.APIKey{
		BaseModel: types.BaseModel{
			ID: keyID,
		},
		Key:         keyEcrpPart,
		Iv:          iv,
		ExpireTime:  expireTime,
		ValidPeriod: strconv.Itoa(validSeconds),
	})
	if err != nil {
		return "", 0, errors.NewRPCErrorf(codes.FailOnDBOperations, "update api key error: %v", err)
	}

	return keyForUser, expireTime, nil
}

// ListAPIKeys service端列出用户所有APIKey的入口
func (s *APIKeyService) ListAPIKeys(ctx context.Context,
	userID int64,
	paging *pbcommon.PagingRequest,
) (int64, []*api.APIKey, error) {
	total, apiKeys, err := s.apiKeyImpl.ListAPIKeys(s.db, userID, types.Paging{
		Page:     paging.Page,
		PageSize: paging.PageSize,
		Sort:     paging.Sort,
		Order:    paging.Order,
	})
	if err != nil {
		logger := trace.GetLogger(ctx)
		logger.Errorf("list api keys error: %v", err)
		return 0, nil, errors.NewRPCErrorf(codes.FailOnDBOperations, "list api keys error: %v", err)
	}
	return total, apiKeys, nil
}

// QueryAPIKeyWithID service端根据提供的KeyID来查询APIKey的入口
func (s *APIKeyService) QueryAPIKeyWithID(ctx context.Context, keyID types.UUID) (KeyData, error) {
	log := trace.GetLogger(ctx)
	// 查询该key是否存在
	APIKey, err := s.apiKeyImpl.SelectAPIKey(s.db, keyID)
	if err != nil {
		log.Errorf("fail to query api key with id %s, error: %s", keyID, err.Error())
		return KeyData{}, errors.NewRPCError(codes.FailedQueryAPIKey, err.Error())
	}

	return KeyData{
		KeyID:      APIKey.ID,
		Key:        fmt.Sprintf("%s#%s", APIKey.ID.String(), APIKey.Key),
		UserName:   APIKey.UserName,
		UserID:     APIKey.UserID,
		ExpireTime: APIKey.ExpireTime,
	}, nil
}

// DeleteAPIKey service端根据提供的KeyID来删除APIKey的入口
func (s *APIKeyService) DeleteAPIKey(ctx context.Context, keyID types.UUID) error {
	log := trace.GetLogger(ctx)
	if err := s.apiKeyImpl.DeleteAPIKey(s.db, keyID); err != nil {
		log.Errorf("fail to delete api key %s, error: %s", keyID, err.Error())
		return errors.NewRPCErrorf(codes.FailedDeleteAPIKey, "delete api key error: %v", err)
	}
	return nil
}

// GenerateTaskAPIKey service端为Task生成API Key的入口
func (s *APIKeyService) GenerateTaskAPIKey(ctx context.Context,
	userName string,
	userID int64,
	request *pb.CreateTaskAPIKeyRequest,
) (KeyData, error) {
	log := trace.GetLogger(ctx)
	validSeconds := 0
	if request.ValidPeriod != "" {
		seconds, errInfo := auth.GetValidSeconds(request.ValidPeriod)
		if errInfo != nil {
			log.Errorf(
				"fail to get valid seconds from %s, error: %s", request.ValidPeriod, errInfo.Error())

			return KeyData{}, errInfo
		}
		validSeconds = seconds
	} else {
		validSeconds = auth.ValidTimeApikeyDefault
	}
	taskAPIKey, _ := s.apiKeyImpl.SelectTaskKey(s.db, types.MustParseUUID(request.TaskId))
	if taskAPIKey != nil && taskAPIKey.UserName != userName {
		log.Errorf(
			"the task's username %s is different with its key's username %s",
			taskAPIKey.UserName, userName)

		// 该错误出现时，代表service端逻辑出现问题
		return KeyData{}, errors.NewRPCErrorf(codes.TaskKeyExistForOtherUser,
			"the task's username %s is different with its key's username %s", taskAPIKey.UserName, userName)
	}

	keyID := types.NewUUID()
	// 根据提供的用户名、taskID和过期时间获取加密的APIkey，返回的字符串包含Key和相关的数据
	keyData, err := createAPIKey(ctx, keyID, userName, userID, validSeconds, request.TaskId)
	if err != nil {
		log.Errorf("fail to generate API key, error: %s", err.Error())
		return KeyData{}, errors.NewRPCErrorf(
			codes.FailedGenerateAPIKey, "fail to generate API key, error: %s", err.Error())
	}

	// 获取返回的字符串中的key及其他数据
	// keyData格式为：key_id#task_id#b64-encrypted-data"b64-iv"expireTime
	splitStrs := strings.Split(keyData, "\"")
	keyForUser := splitStrs[0]
	iv := splitStrs[1]
	expireTime, _ := strconv.ParseInt(splitStrs[2], 10, 64)

	// 获取去除掉keyID部分的加密部分
	splitStrs = strings.Split(keyForUser, "#")
	keyEcrpPart := splitStrs[2]

	err = s.apiKeyImpl.InsertOrUpdTaskKey(s.db, &api.TaskAPIKey{
		BaseModel: types.BaseModel{
			ID: types.MustParseUUID(request.TaskId),
		},
		KeyID:      keyID,
		UserName:   userName,
		UserID:     userID,
		Key:        keyEcrpPart,
		Iv:         iv,
		ExpireTime: expireTime,
	})
	if err != nil {
		log.Errorf("fail to create or update task key, error: %s", err.Error())
		return KeyData{}, errors.NewRPCErrorf(codes.FailOnDBOperations,
			"fail to create or update task key, error: %s", err.Error())
	}

	// 为用户返回的Key由两部分组成，格式为key_id#key
	return KeyData{
		KeyID:      keyID,
		Key:        keyForUser,
		UserName:   userName,
		UserID:     userID,
		ExpireTime: expireTime,
	}, nil
}

// QueryTaskAPIKey service端根据提供的taskID来查询Task APIKey的入口
func (s *APIKeyService) QueryTaskAPIKey(ctx context.Context, taskID types.UUID) (KeyData, error) {
	log := trace.GetLogger(ctx)
	// 调用下层的model层执行查询
	taskAPIKey, err := s.apiKeyImpl.SelectTaskKey(s.db, taskID)
	if err != nil {
		log.Errorf("fail to query task api key for task %s, error: %s", taskID, err.Error())
		return KeyData{}, errors.NewRPCError(codes.FailedQueryAPIKey, err.Error())
	}
	keyForUser := fmt.Sprintf("%s#%s#%s", taskAPIKey.KeyID.String(), taskAPIKey.ID.String(), taskAPIKey.Key)
	return KeyData{
		KeyID:      taskAPIKey.KeyID,
		Key:        keyForUser,
		ExpireTime: taskAPIKey.ExpireTime,
		UserName:   taskAPIKey.UserName,
		UserID:     taskAPIKey.UserID,
	}, nil
}

// DelTaskAPIKey service端根据提供的taskID来删除Task APIKey的入口
func (s *APIKeyService) DelTaskAPIKey(ctx context.Context, taskID types.UUID) error {
	log := trace.GetLogger(ctx)
	err := s.apiKeyImpl.DeleteTaskKey(s.db, taskID)
	if err != nil {
		log.Errorf("fail to delete task api key for task %s, error: %s", taskID, err.Error())
		return errors.NewRPCErrorf(codes.FailedDeleteAPIKey, "delete api key error: %v", err)
	}
	return nil
}
