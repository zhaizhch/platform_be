// Package trainutils contains utility functions for various common tasks.
package trainutils

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"strings"

	kubeflowv1 "github.com/kubeflow/training-operator/pkg/apis/kubeflow.org/v1"
	"gopkg.in/yaml.v3"
	"gorm.io/datatypes"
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

// ParsePVCUri 解析pvc地址协议
func ParsePVCUri(uri string) (protocolName, pvcName, mountPath string, err error) {
	if strings.HasPrefix(uri, "pvc://") {
		protocolName = "pvc"
	} else if strings.HasPrefix(uri, "hostPath://") {
		protocolName = "hostPath"
	} else {
		return "", "", "", fmt.Errorf("unsupported protocol type")
	}

	// 去掉各类协议前缀
	path := strings.TrimPrefix(uri, protocolName+"://")

	// 分割PVC名称和路径部分
	parts := strings.SplitN(path, ":", 2)
	if len(parts) != 2 {
		return "", "", "", fmt.Errorf("unsupported PVC format, expected format: <protocol>://<pvc_name>:<mount_path>")
	}

	// 如果仍然有斜杠 只取第一部分
	if strings.Contains(parts[0], "/") {
		pvcName = strings.Split(parts[0], "/")[0]
	} else {
		pvcName = parts[0]
	}
	// 需要处理路径前导斜杠的问题
	if strings.HasPrefix(parts[1], "/") {
		mountPath = strings.TrimPrefix(parts[1], "/")
	} else {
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
