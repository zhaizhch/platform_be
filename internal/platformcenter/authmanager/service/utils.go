package service

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"sort"

	"gitlab.bjuci.io/platform-be/internal/common/types"
	"gitlab.bjuci.io/platform-be/internal/platformcenter/authmanager/api"

	"go.uber.org/zap"
)

// KeyData 用于存储生成Key时所需的信息
type KeyData struct {
	KeyID      types.UUID
	Key        string
	UserName   string
	UserID     int64
	ExpireTime int64
}

// KeyRefreshData 用于存储刷新Key时所需的信息
type KeyRefreshData struct {
	KeyID     types.UUID
	UserName  string
	UserID    int64
	ValidTime string
}

// generateRandomBytes 根据提供的长度，生成随机字节序列
func generateRandomBytes(size int) ([]byte, error) {
	bytes := make([]byte, size)
	_, err := rand.Read(bytes)
	if err != nil {
		return nil, err
	}
	return bytes, nil
}

// pkcs7Padding,填充数据（PKCS7）
func pkcs7Padding(data []byte, blockSize int) []byte {
	padding := blockSize - len(data)%blockSize
	if padding > 0 {
		padText := bytes.Repeat([]byte{byte(padding)}, padding)
		return append(data, padText...)
	}
	return data
}

// pkcs7UnPadding,去除填充数据（PKCS7）
func pkcs7UnPadding(data []byte) ([]byte, error) {
	length := len(data)
	if length == 0 {
		return nil, fmt.Errorf("data is empty")
	}

	padding := int(data[length-1])
	if padding > length {
		zap.S().Debugf("data is %v data len %v data padding %v", data, length, padding)
		return nil, fmt.Errorf("invalid padding")
	}

	return data[:length-padding], nil
}

func sortRolesExact(roles []*api.Role) {
	rolePriorityMap := map[string]int{
		// platform类型
		"Admin":                    1,
		"PlatformReportingAnalyst": 2,
		"User":                     3,

		// organization类型
		"OrganizationAdmin":            4,
		"OrganizationReportingAnalyst": 5,
		"OrganizationNormalUser":       6,

		// project类型
		"ProjectAdmin":            7,
		"ProjectReportingAnalyst": 8,
		"ProjectNormalUser":       9,

		// queue类型
		"QueuePrivilegedUser": 10,
		"QueueUser":           11,
	}

	sort.Slice(roles, func(i, j int) bool {
		roleI := roles[i]
		roleJ := roles[j]

		priorityI := rolePriorityMap[roleI.Name]
		priorityJ := rolePriorityMap[roleJ.Name]

		return priorityI < priorityJ
	})
}
