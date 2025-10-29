// Package check 包含检查工具
package check

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"gitlab.bjuci.io/platform-be/internal/common/types"

	"go.uber.org/zap"
)

// IsInt 检查字符串是否为整数
func IsInt(str string) (int, error) {
	intResult, err := strconv.Atoi(str)
	if err != nil {
		return 0, errors.New("not a valid integer")
	}
	return intResult, nil
}

// IntRange 检查整数是否在指定范围内
func IntRange(num int, minVal, maxVal int) error {
	// 检查整数是否在指定范围内
	if num < minVal || num > maxVal {
		zap.S().Errorf("integer out of range [%d, %d]", minVal, maxVal)
		return errors.New("integer out of range")
	}

	return nil
}

// IsFloat 检查字符串是否为浮点数
func IsFloat(str string) error {
	_, err := strconv.ParseFloat(str, 64)
	if err != nil {
		return errors.New("not a valid float")
	}
	return nil
}

// FloatRange 检查浮点数是否在指定范围内
func FloatRange(str string, minVal, maxVal float64) error {
	// 将字符串转换为浮点数
	num, err := strconv.ParseFloat(str, 64)
	if err != nil {
		return errors.New("not a valid float")
	}
	// 检查浮点数是否在指定范围内
	if num < minVal || num > maxVal {
		zap.S().Errorf("float out of range [%f, %f]", minVal, maxVal)
		return errors.New("float out of range")
	}
	return nil
}

// IsBool 检查字符串是否为布尔值
func IsBool(str string) error {
	_, err := strconv.ParseBool(str)
	if err != nil {
		return errors.New("not a valid boolean")
	}
	return nil
}

// IsString 检查字符串是否为空
func IsString(str string) error {
	if str == "" {
		return errors.New("string is empty")
	}
	return nil
}

// IsStringLength 检查字符串长度是否在指定范围内
func IsStringLength(str string, minVal, maxVal int) error {
	// 检查字符串长度是否在指定范围内
	length := len(str)
	if length < minVal || length > maxVal {
		zap.S().Errorf("string length out of range [%d, %d]", minVal, maxVal)
		return errors.New("string length out of range")
	}
	return nil
}

// IsStringIn 检查字符串是否在指定的字符串列表中
func IsStringIn(str string, strList []string) error {
	// 检查字符串是否在指定的字符串列表中
	for _, s := range strList {
		if str == s {
			return nil
		}
	}
	zap.S().Errorf("string not in list")
	return errors.New("string not in list")
}

// IsStringNotIn 检查字符串是否不在指定的字符串列表中
func IsStringNotIn(str string, strList []string) error {
	// 检查字符串是否不在指定的字符串列表中
	for _, s := range strList {
		if str == s {
			zap.S().Errorf("string in list")
			return errors.New("string in list")
		}
	}
	return nil
}

// IsStringMatch 检查字符串是否匹配指定的正则表达式
func IsStringMatch(str string, regex string) error {
	matched, err := regexp.MatchString(regex, str)
	if err != nil || !matched {
		zap.S().Errorf("string not match regex")
		return errors.New("string not match regex")
	}
	return nil
}

// IsStringNotMatch 检查字符串是否不匹配指定的正则表达式
func IsStringNotMatch(str string, regex string) error {
	matched, err := regexp.MatchString(regex, str)
	if err != nil || matched {
		zap.S().Errorf("string match regex")
		return errors.New("string match regex")
	}
	return nil
}

// IsStringContains 检查字符串是否包含指定的子字符串
func IsStringContains(str string, substr string) error {
	// 检查字符串是否包含指定的子字符串
	if !strings.Contains(str, substr) {
		zap.S().Errorf("string not contains substr")
		return errors.New("string not contains substr")
	}
	return nil
}

// IsStringNotContains 检查字符串是否不包含指定的子字符串
func IsStringNotContains(str string, substr string) error {
	// 检查字符串是否不包含指定的子字符串
	if strings.Contains(str, substr) {
		zap.S().Errorf("string contains substr")
		return errors.New("string contains substr")
	}
	return nil
}

// IsStringStartsWith 检查字符串是否以指定的前缀开头
func IsStringStartsWith(str string, prefix string) error {
	// 检查字符串是否以指定的前缀开头
	if !strings.HasPrefix(str, prefix) {
		zap.S().Errorf("string not start with prefix")
		return errors.New("string not start with prefix")
	}
	return nil
}

// IsStringNotStartsWith 检查字符串是否不以指定的前缀开头
func IsStringNotStartsWith(str string, prefix string) error {
	// 检查字符串是否不以指定的前缀开头
	if strings.HasPrefix(str, prefix) {
		zap.S().Errorf("string start with prefix")
		return errors.New("string start with prefix")
	}
	return nil
}

// IsStringEndsWith 检查字符串是否以指定的后缀结尾
func IsStringEndsWith(str string, suffix string) error {
	// 检查字符串是否以指定的后缀结尾
	if !strings.HasSuffix(str, suffix) {
		zap.S().Errorf("string not end with suffix")
		return errors.New("string not end with suffix")
	}
	return nil
}

// IsStringNotEndsWith 检查字符串是否不以指定的后缀结尾
func IsStringNotEndsWith(str string, suffix string) error {
	// 检查字符串是否不以指定的后缀结尾
	if strings.HasSuffix(str, suffix) {
		zap.S().Errorf("string end with suffix")
		return errors.New("string end with suffix")
	}
	return nil
}

// IsStringEqual 检查字符串是否相等
func IsStringEqual(str1 string, str2 string) error {
	// 检查字符串是否相等
	if str1 != str2 {
		zap.S().Errorf("string not equal")
		return errors.New("string not equal")
	}
	return nil
}

// IsStringNotEqual 检查字符串是否不相等
func IsStringNotEqual(str1 string, str2 string) error {
	// 检查字符串是否不相等
	if str1 == str2 {
		zap.S().Errorf("string equal")
		return errors.New("string equal")
	}
	return nil
}

// IsModuleName 检查命名是否为常规模块命名方式仅包含大小写字母数字和-及下划线
func IsModuleName(name string) bool {
	matched, err := regexp.MatchString("^[a-zA-Z0-9_-]+$", name)
	if err != nil || !matched {
		zap.S().Errorf("IsModuleName : %s not match regex", name)
		return false
	}

	return true
}

// IsTrainName 大小写字母，数字，特殊字符._- ，名称长度<=100（按Unicode字符数计算）
func IsTrainName(name string) error {
	// 使用utf8.RuneCountInString统计Unicode字符数
	if utf8.RuneCountInString(name) > 100 {
		zap.S().Errorf("IsTrainName : %s length exceeds 100 characters", name)
		return errors.New("IsTrainName : " + name + " length exceeds 100 characters")
	}

	matched, err := regexp.MatchString("^[\\p{Han}a-zA-Z0-9._-]+$", name)
	if err != nil || !matched {
		zap.S().Errorf("IsTrainName : %s not match regex", name)
		return errors.New("IsTrainName : " + name + " not match regex")
	}

	return nil
}

// IsFinalState 检查批处理任务状态是否为终态
// 终态包括: Succeeded(7), Failed(8), Canceled(6)
func IsFinalState(status int32) bool {
	return status == int32(types.Succeed) ||
		status == int32(types.Failed) ||
		status == int32(types.Cancelled)
}
