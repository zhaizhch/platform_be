package util

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"go.uber.org/zap"
	"gopkg.in/yaml.v3"
)

// SplitTrainID 截取字符串
func SplitTrainID(fullName string, mod string) string {
	// train-1234567890-pod-1234567890
	var result string
	index := strings.Index(fullName, mod)
	if index != -1 {
		// 如果找到了 -，则提取第一个 - 之前的部分
		result = fullName[:index]
	} else {
		// 如果没有找到 -，则返回原字符串
		result = fullName
	}

	return result
}

// ConvertPyTorchJobToString 将PyTorchJob转换为字符串表示
func ConvertPyTorchJobToString(job *kubeflowv1.PyTorchJob) (string, error) {
	// 方法1: 转换为JSON
	jsonBytes, err := json.Marshal(job)
	if err != nil {
		return "", fmt.Errorf("convert PyTorchJob to JSON failed: %w", err)
	}

	// 根据需求返回其中一种格式
	return string(jsonBytes), nil
	// 或者 return string(yamlBytes), nil
}

const base62Chars = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

// TransToBase62 转换为base62编码 短URL算法
// 输入: 任意字符串
// 输出: 长度为length的base62编码字符串
// 示例:
// 输入: "/387650ba-a4a6-408e-884c-da33bc7d4611/versions/1/data"
// 输出: "3aB7xY2f"
/*
	1. 计算 SHA256 哈希
	2. 将哈希转为大整数
	3. Base62 编码
*/
func TransToBase62(input string, length int) string {
	// 1. 计算 SHA256 哈希
	hash := sha256.Sum256([]byte(input))
	hexHash := hex.EncodeToString(hash[:])

	// 2. 将哈希转为大整数
	num := new(big.Int)
	num.SetString(hexHash, 16)

	// 3. Base62 编码
	var result []byte
	base := big.NewInt(62)
	zero := big.NewInt(0)

	for num.Cmp(zero) > 0 && len(result) < length {
		remainder := new(big.Int)
		num.DivMod(num, base, remainder)
		result = append(result, base62Chars[remainder.Int64()])
	}

	// 不足长度时进行填充
	for len(result) < length {
		result = append(result, base62Chars[0])
	}

	return string(result)
}

// ParseStorageURI 解析pvc地址协议
func ParseStorageURI(uri string) (protocolName, pvcName, mountPath string, err error) {
	zap.S().Debug("Parsing PVC URI: %s", uri)
	// 先判断协议头
	if strings.HasPrefix(uri, "pvc://") {
		return parsePVCURI(uri)
	} else if strings.HasPrefix(uri, "hostpath://") || strings.HasPrefix(uri, "hostPath://") {
		return parseHostPathURI(uri)
	}
	// 不支持的协议类型
	return "", "", "", fmt.Errorf("unsupported protocol type")
}

// parsePVCURI 解析PVC协议URI
func parsePVCURI(uri string) (protocolName, pvcName, mountPath string, err error) {
	protocolName = types.StorageProtocolPVC
	// 去掉协议前缀
	path := strings.TrimPrefix(uri, "pvc://")
	// 分割PVC名称和路径部分
	parts := strings.SplitN(path, ":", 2)
	if len(parts) == 1 {
		// 只有路径，没有 PVC 名称
		mountPath = parts[0]
	} else if len(parts) == 2 {
		// 既有 PVC 名称也有路径
		pvcName = parts[0]
		mountPath = parts[1]
	}
	return protocolName, pvcName, mountPath, nil
}

// parseHostPathURI 解析HostPath协议URI
func parseHostPathURI(uri string) (protocolName, pvcName, mountPath string, err error) {
	// HostPath协议处理（统一转为小写）
	protocolName = types.StorageProtocolHostPath
	// 只对协议头进行小写转换
	if strings.HasPrefix(uri, "hostPath://") {
		uri = "hostpath://" + strings.TrimPrefix(uri, "hostPath://")
	}
	// 分割PVC名称和路径部分
	path := strings.TrimPrefix(uri, "hostpath://")
	parts := strings.SplitN(path, ":", 2)
	if len(parts) == 1 {
		// 只有路径，没有 PVC 名称
		mountPath = parts[0]
	} else if len(parts) == 2 {
		// 既有 PVC 名称也有路径
		pvcName = parts[0]
		mountPath = parts[1]
	}
	return protocolName, pvcName, mountPath, nil
}

// ConvertStringToPyTorchJob 将字符串转换为PyTorchJob对象
func ConvertStringToPyTorchJob(yamlStr string) (*kubeflowv1.PyTorchJob, error) {
	var job kubeflowv1.PyTorchJob
	err := yaml.Unmarshal([]byte(yamlStr), &job)
	if err != nil {
		return nil, fmt.Errorf("convert YAML to PyTorchJob failed: %w", err)
	}
	return &job, nil
}

// SanitizeK8sName 将字符串转换为符合 Kubernetes 命名要求的格式
// K8s 命名规则：
// - 只能包含小写字母（a-z）、数字（0-9）和连字符（-）
// - 必须以字母或数字开头和结尾
// - 不能包含下划线、点号、大写字母等其他字符
// name: 要转换的字符串
// defaultValue: 当字符串为空或转换后为空时返回的默认值
func SanitizeK8sName(name, defaultValue string) string {
	if name == "" {
		return defaultValue
	}

	// 转换为小写
	name = strings.ToLower(name)

	// 将不符合要求的字符替换为连字符
	var builder strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
		} else {
			// 不符合要求的字符替换为连字符
			builder.WriteRune('-')
		}
	}
	name = builder.String()

	// 合并连续的多个连字符为一个
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}

	// 移除开头和结尾的连字符
	name = strings.Trim(name, "-")

	// 如果结果为空（所有字符都是非法字符），使用默认值
	if name == "" {
		name = defaultValue
	}

	return name
}

// EscapeLikePattern 转义字符串“pattern"中被“Postgres LIKE"设定为通配符的字符
func EscapeLikePattern(pattern string) string {
	if pattern == "" {
		return pattern
	}
	// 转义 PostgresSQL LIKE 的特殊字符'%', '\' 和'_'
	pattern = strings.ReplaceAll(pattern, "\\", "\\\\")
	pattern = strings.ReplaceAll(pattern, "%", "\\%")
	pattern = strings.ReplaceAll(pattern, "_", "\\_")
	return pattern
}
